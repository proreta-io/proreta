package api_test

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/proreta-io/proreta/backend/internal/notify"
	"github.com/proreta-io/proreta/backend/internal/platform/clock"
	"github.com/proreta-io/proreta/backend/internal/testsupport/pgtest"
)

// telegramStub stands in for api.telegram.org behind the real notifier.
type telegramStub struct {
	status int
	body   string
	paths  []string
	bodies []string
}

func (s *telegramStub) Do(req *http.Request) (*http.Response, error) {
	b, _ := io.ReadAll(req.Body)
	s.paths, s.bodies = append(s.paths, req.URL.Path), append(s.bodies, string(b))
	if s.status == 0 {
		// What net/http returns: an error that names the URL, and so the token.
		return nil, &url.Error{Op: "Post", URL: req.URL.String(), Err: io.ErrUnexpectedEOF}
	}
	return &http.Response{StatusCode: s.status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(s.body)), Request: req}, nil
}

func TestIntegrationTelegramChannelAPI(t *testing.T) {
	env := pgtest.New(t, pgtest.DBName("apitelegram"))
	logs := &lockedBuffer{}
	stub := &telegramStub{status: 200, body: `{"ok":true}`}
	clk := clock.NewFake(time.Date(2026, 10, 20, 12, 0, 0, 0, time.UTC))
	c := newChannelServer(t, env, &fakeSlack{}, nil, logs, clk, func(s *notify.Service) { s.WithTelegram(notify.NewTelegramNotifier(stub)) })
	cookie, csrf := c.login()
	unsafe := withCSRF(cookie, csrf)
	admin := env.AdminConn(t)
	pgtest.MustExec(t, admin, `UPDATE tenants SET limits = '{"max_channels": 20}' WHERE slug = 'default'`)
	var bodies []string
	do := func(method, path, body string) response {
		r := c.do(method, path, body, unsafe)
		bodies = append(bodies, r.raw)
		clk.Advance(5 * time.Second)
		return r
	}
	const channels = "/api/v1/channels"
	const token, token2 = "123456:FIRSTsecretFIRSTsecret", "123456:SECONDsecretSECONDsecret"

	for body, field := range map[string]string{
		`{"type":"telegram","name":"t","chatId":"42"}`:                                                                              "botToken",
		`{"type":"telegram","name":"t","botToken":"BADsecret/../x","chatId":"42"}`:                                                  "botToken",
		`{"type":"telegram","name":"t","botToken":"` + token + `"}`:                                                                 "chatId",
		`{"type":"telegram","name":"t","botToken":"` + token + `","chatId":"ops"}`:                                                  "chatId",
		`{"type":"telegram","name":"t","botToken":"` + token + `","chatId":"42","mention":["@here"]}`:                               "mention",
		`{"type":"telegram","name":"t","botToken":"` + token + `","chatId":"42","contentType":"text"}`:                              "contentType",
		`{"type":"telegram","name":"t","botToken":"` + token + `","chatId":"42","webhookUrl":"https://hooks.example.com/WHsecret"}`: "webhookUrl",
		`{"name":"s","webhookUrl":"` + slackURL + `","botToken":"` + token + `"}`:                                                   "botToken",
		`{"name":"s","webhookUrl":"` + slackURL + `","chatId":"42"}`:                                                                "chatId",
		`{"name":"s"}`:                  "webhookUrl",
		`{"type":"webhook","name":"w"}`: "webhookUrl",
	} {
		r := do(http.MethodPost, channels, body)
		if fe := fieldErrorsOf(r); r.code != http.StatusUnprocessableEntity || len(fe) != 1 || fe[field] == "" {
			t.Errorf("%s: %d %s", body, r.code, r.raw)
		}
	}

	r := do(http.MethodPost, channels, `{"type":"telegram","name":"tg","botToken":"`+token+`","chatId":"-1001234567890","events":["down"],"reminderMinutes":15}`)
	if r.code != http.StatusCreated || r.body["type"] != "telegram" || r.body["chatId"] != "-1001234567890" || r.body["reminderMinutes"] != float64(15) {
		t.Fatalf("create: %d %s", r.code, r.raw)
	}
	if _, ok := r.body["botToken"]; ok {
		t.Fatal("botToken returned")
	}
	id := r.body["id"].(string)
	path := channels + "/" + id
	slack := createChannel(t, c, unsafe, `{"name":"slack","webhookUrl":"`+slackURL+`"}`)
	status := func() any { t.Helper(); return do(http.MethodGet, path, "").body["status"] }

	if r := do(http.MethodPost, path+"/test", ""); r.code != http.StatusNoContent {
		t.Fatalf("test: %d %s", r.code, r.raw)
	}
	if stub.paths[0] != "/bot"+token+"/sendMessage" || !strings.Contains(stub.bodies[0], "Test message from Proreta") || !strings.Contains(stub.bodies[0], `"-1001234567890"`) {
		t.Fatalf("sent %v %v", stub.paths, stub.bodies)
	}

	// The update path: the token is kept unless a new one is sent; the chat changes on its own.
	if r := do(http.MethodPatch, path, `{"name":"tg2","chatId":"@ops_alerts"}`); r.code != 200 || r.body["chatId"] != "@ops_alerts" || r.body["name"] != "tg2" {
		t.Fatalf("patch chat: %d %s", r.code, r.raw)
	}
	if r := do(http.MethodPatch, path, `{"reminderMinutes":0}`); r.code != 200 || r.body["chatId"] != "@ops_alerts" {
		t.Fatalf("an unrelated change touched the chat: %d %s", r.code, r.raw)
	}
	do(http.MethodPost, path+"/test", "")
	if n := len(stub.paths); stub.paths[n-1] != "/bot"+token+"/sendMessage" || !strings.Contains(stub.bodies[n-1], `"@ops_alerts"`) {
		t.Fatalf("after the chat change: %v", stub.bodies)
	}
	for body, field := range map[string]string{
		`{"botToken":"BADsecret"}`: "botToken", `{"chatId":"ops"}`: "chatId", `{"mention":["@here"]}`: "mention",
		`{"webhookUrl":"` + slackURL + `"}`: "webhookUrl", `{"bodyTemplate":"x"}`: "bodyTemplate",
	} {
		if r := do(http.MethodPatch, path, body); r.code != http.StatusUnprocessableEntity || fieldErrorsOf(r)[field] == "" {
			t.Errorf("patch %s: %d %s", body, r.code, r.raw)
		}
	}
	if r := do(http.MethodPatch, channels+"/"+slack, `{"botToken":"`+token+`","chatId":"42"}`); r.code != http.StatusUnprocessableEntity || len(fieldErrorsOf(r)) != 2 {
		t.Errorf("Telegram fields on a Slack channel: %d %s", r.code, r.raw)
	}

	// Failures name their kind only. A permanent one fails the channel, a new token repairs it.
	stub.status, stub.body = 429, `{"ok":false,"error_code":429,"parameters":{"retry_after":9}}`
	if r := do(http.MethodPost, path+"/test", ""); r.code != http.StatusTooManyRequests || r.header.Get("Retry-After") != "9" {
		t.Fatalf("429: %d %q %s", r.code, r.header.Get("Retry-After"), r.raw)
	}
	stub.status, stub.body = 400, `{"ok":false,"error_code":400,"description":"Bad Request: not enough rights to send text messages to the chat"}`
	if r := do(http.MethodPost, path+"/test", ""); r.code != http.StatusBadGateway || !strings.Contains(r.raw, "may post in this chat") || status() != "active" {
		t.Fatalf("400: %d %s", r.code, r.raw)
	}
	stub.status = 0
	if r := do(http.MethodPost, path+"/test", ""); r.code != http.StatusBadGateway || !strings.Contains(r.raw, "Telegram") || status() != "active" {
		t.Fatalf("transport error: %d %s", r.code, r.raw)
	}
	stub.status, stub.body = 401, `{"ok":false,"error_code":401,"description":"Unauthorized"}`
	if r := do(http.MethodPost, path+"/test", ""); r.code != http.StatusBadGateway || !strings.Contains(r.raw, "bot token") || status() != "failed" {
		t.Fatalf("401: %d %s", r.code, r.raw)
	}
	if r := do(http.MethodPatch, path, `{"name":"tg3"}`); r.body["status"] != "failed" {
		t.Fatalf("a rename reactivated the channel: %s", r.raw)
	}
	if r := do(http.MethodPatch, path, `{"botToken":"`+token2+`"}`); r.code != 200 || r.body["status"] != "active" || r.body["chatId"] != "@ops_alerts" {
		t.Fatalf("new token: %d %s", r.code, r.raw)
	}
	stub.status, stub.body = 200, `{"ok":true}`
	do(http.MethodPost, path+"/test", "")
	if n := len(stub.paths); stub.paths[n-1] != "/bot"+token2+"/sendMessage" {
		t.Fatal("the new token was not used")
	}
	if r := do(http.MethodPatch, path, `{"botToken":"`+token+`","chatId":"77"}`); r.code != 200 || r.body["chatId"] != "77" {
		t.Fatalf("token and chat together: %d %s", r.code, r.raw)
	}
	do(http.MethodPost, path+"/test", "")
	if n := len(stub.paths); stub.paths[n-1] != "/bot"+token+"/sendMessage" || !strings.Contains(stub.bodies[n-1], `"77"`) {
		t.Fatal("the new token and chat were not used together")
	}
	do(http.MethodGet, channels, "")

	var audits, fields string
	if err := admin.QueryRow(context.Background(), `SELECT string_agg(metadata::text, ' '), string_agg(metadata ->> 'fields', ' ' ORDER BY created_at, id) FROM audit_log WHERE entity_id = $1`, id).Scan(&audits, &fields); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(fields, `"chatId"`) || !strings.Contains(fields, `"botToken"`) || !strings.Contains(audits, "bad_token") {
		t.Errorf("audit = %s", audits)
	}
	all := strings.Join(bodies, "\n") + logs.String() + audits
	for _, secret := range []string{"FIRSTsecret", "SECONDsecret", "BADsecret", "WHsecret", "api.telegram.org"} {
		if strings.Contains(all, secret) {
			t.Errorf("%s leaked in responses, logs or audit rows", secret)
		}
	}
	var plain int
	if err := admin.QueryRow(context.Background(), `SELECT count(*) FROM notification_channels WHERE position(convert_to('secret', 'UTF8') in config_encrypted) > 0`).Scan(&plain); err != nil || plain != 0 {
		t.Errorf("plain token in the database: %d %v", plain, err)
	}
}
