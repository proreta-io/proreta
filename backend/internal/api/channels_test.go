package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/proreta-io/proreta/backend/internal/notify"
)

func TestWriteErrorChannels(t *testing.T) {
	cases := []struct {
		err        error
		status     int
		typ        string
		retryAfter string
		detail     string
	}{
		{notify.ErrChannelNotFound, 404, problemNotFound, "", ""},
		{&notify.SendError{Kind: notify.KindRateLimited, Status: 429, RetryAfter: 2500 * time.Millisecond}, 429, problemRateLimited, "3", ""},
		{&notify.SendError{Kind: notify.KindRateLimited, Status: 429}, 429, problemRateLimited, "1", ""},
		{&notify.SendError{Kind: notify.KindNotFound, Status: 404, Permanent: true}, 502, problemChannelFailed, "", "removed or revoked"},
		{&notify.SendError{Kind: notify.KindHTTPStatus, Status: 500}, 502, problemChannelFailed, "", "HTTP 500"},
		{&notify.SendError{Kind: notify.KindTimeout}, 502, problemChannelFailed, "", "in time"},
		{&notify.SendError{Kind: notify.KindDNS}, 502, problemChannelFailed, "", "(dns)"},
		{&notify.SendError{Kind: notify.KindRateLimited, Status: 429, RetryAfter: 17 * time.Second, Telegram: true}, 429, problemRateLimited, "17", ""},
		{&notify.SendError{Kind: notify.KindBadToken, Status: 401, Permanent: true, Telegram: true}, 502, problemChannelFailed, "", "bot token"},
		{&notify.SendError{Kind: notify.KindChatNotFound, Status: 400, Permanent: true, Telegram: true}, 502, problemChannelFailed, "", "chat id"},
		{&notify.SendError{Kind: notify.KindBotBlocked, Status: 403, Permanent: true, Telegram: true}, 502, problemChannelFailed, "", "may not write"},
		{&notify.SendError{Kind: notify.KindHTTPStatus, Status: 500, Telegram: true}, 502, problemChannelFailed, "", "Telegram answered with error 500"},
		{&notify.SendError{Kind: notify.KindTimeout, Telegram: true}, 502, problemChannelFailed, "", "Telegram did not answer"},
		{&notify.SendError{Kind: notify.KindDNS, Telegram: true}, 502, problemChannelFailed, "", "Telegram could not be reached (dns)"},
	}
	for _, c := range cases {
		rec := httptest.NewRecorder()
		writeError(rec, httptest.NewRequest(http.MethodPost, "/api/v1/channels/x/test", nil), discard(), c.err)
		var p problem
		if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
			t.Fatal(err)
		}
		if rec.Code != c.status || p.Type != c.typ || rec.Header().Get("Retry-After") != c.retryAfter || !strings.Contains(p.Detail, c.detail) {
			t.Errorf("%v: code=%d retry=%q problem=%+v", c.err, rec.Code, rec.Header().Get("Retry-After"), p)
		}
	}
}

// The channel resource never has a webhook field, and empty lists are [] rather than null.
func TestToChannelShape(t *testing.T) {
	b, _ := json.Marshal(toChannel(notify.Channel{ID: uuid.Nil, Name: "ops", Type: notify.TypeSlack, Events: []string{"down"},
		Mention: []string{}, Status: notify.StatusActive}))
	got := string(b)
	for _, want := range []string{`"events":["down"]`, `"mention":[]`, `"reminderMinutes":0`, `"status":"active"`, `"type":"slack_webhook"`} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in %s", want, got)
		}
	}
	if strings.Contains(got, "webhookUrl") || strings.Contains(got, "hooks.slack.com") {
		t.Fatalf("webhook in %s", got)
	}
}
