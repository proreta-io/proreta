package notify

import (
	"context"
	"encoding/json"
	"errors"
	"html"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/google/uuid"
)

const goodToken = "123456:TESTsecretTESTsecret"

func TestValidateTelegram(t *testing.T) {
	for v, ok := range map[string]bool{
		goodToken: true, "": false, "123456": false, "123456:short": false, "abc:TESTsecretTESTsecret": false,
		goodToken + "/../x": false, goodToken + "?a=b": false, goodToken + "\n": false, " " + goodToken: false,
		"bot" + goodToken: false, "1:" + strings.Repeat("a", 101): false,
	} {
		msg := ValidateBotToken(v)
		if (msg == "") != ok || strings.Contains(msg, "TESTsecret") {
			t.Errorf("token %q: %q, want ok=%v", v, msg, ok)
		}
	}
	for v, ok := range map[string]bool{
		"42": true, "-1001234567890": true, "@ops_alerts": true, "": false, "0": false, "-": false, "007": false,
		"12345678901234567": false, "@abc": false, "@1abcd": false, "ops": false, "@ops alerts": false, "@" + strings.Repeat("a", 33): false,
	} {
		if msg := ValidateChatID(v); (msg == "") != ok {
			t.Errorf("chat id %q: %q, want ok=%v", v, msg, ok)
		}
	}
}

func TestTelegramSendSuccess(t *testing.T) {
	d := newRewrite(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, `{"ok":true,"result":{}}`) }, time.Second)
	if err := NewTelegramNotifier(d).Send(context.Background(), goodToken, "-1001234567890", "<b>x</b>"); err != nil {
		t.Fatal(err)
	}
	if len(d.urls) != 1 || d.urls[0] != "https://api.telegram.org/bot"+goodToken+"/sendMessage" {
		t.Fatalf("urls = %v", d.urls)
	}
	var body map[string]any
	if err := json.Unmarshal([]byte(d.bodies[0]), &body); err != nil {
		t.Fatal(err)
	}
	preview, _ := body["link_preview_options"].(map[string]any)
	if body["chat_id"] != "-1001234567890" || body["text"] != "<b>x</b>" || body["parse_mode"] != "HTML" || preview["is_disabled"] != true {
		t.Fatalf("body = %v", body)
	}
}

func TestTelegramSendErrors(t *testing.T) {
	cases := []struct {
		name      string
		status    int
		body      string
		kind      string
		permanent bool
		after     time.Duration
	}{
		{"revoked token", 401, `{"ok":false,"error_code":401,"description":"Unauthorized"}`, KindBadToken, true, 0},
		{"unknown token", 404, `{"ok":false,"error_code":404,"description":"Not Found"}`, KindBadToken, true, 0},
		{"chat not found", 400, `{"ok":false,"error_code":400,"description":"Bad Request: chat not found"}`, KindChatNotFound, true, 0},
		{"other 400", 400, `{"ok":false,"error_code":400,"description":"Bad Request: message is too long"}`, KindHTTPStatus, false, 0},
		{"blocked", 403, `{"ok":false,"error_code":403,"description":"Forbidden: bot was blocked by the user"}`, KindBotBlocked, true, 0},
		{"429", 429, `{"ok":false,"error_code":429,"description":"Too Many Requests","parameters":{"retry_after":17}}`, KindRateLimited, false, 17 * time.Second},
		{"429 without delay", 429, `{"ok":false,"error_code":429}`, KindRateLimited, false, 0},
		{"429 huge delay", 429, `{"ok":false,"error_code":429,"parameters":{"retry_after":999999}}`, KindRateLimited, false, time.Hour},
		{"500", 500, `{"ok":false,"error_code":500}`, KindHTTPStatus, false, 0},
		{"not ok in a 200", 200, `{"ok":false,"error_code":403,"description":"Forbidden"}`, KindBotBlocked, true, 0},
		// A page of something in between says nothing about the token or the chat.
		{"429 page", 429, `<html>slow down</html>`, KindRateLimited, false, 3 * time.Second},
		{"404 page", 404, `<html>not found</html>`, KindHTTPStatus, false, 0},
		{"403 page", 403, `<html>forbidden</html>`, KindHTTPStatus, false, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d := newRewrite(t, func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Retry-After", "3") // used only when the body is not an answer of the Bot API
				w.WriteHeader(c.status)
				_, _ = io.WriteString(w, c.body)
			}, time.Second)
			err := NewTelegramNotifier(d).Send(context.Background(), goodToken, "42", "x")
			var se *SendError
			if !errors.As(err, &se) {
				t.Fatalf("err = %v, want *SendError", err)
			}
			if se.Kind != c.kind || se.Permanent != c.permanent || se.RetryAfter != c.after || !se.Telegram || len(d.urls) != 1 {
				t.Fatalf("got %+v after %d calls", se, len(d.urls))
			}
			if s := err.Error(); strings.Contains(s, "secret") || strings.Contains(s, "Forbidden") || strings.Contains(s, "telegram.org") {
				t.Fatalf("error leaks: %v", err)
			}
		})
	}
}

// A group that became a supergroup answers with its new id; the message goes there at once.
func TestTelegramSendFollowsMigration(t *testing.T) {
	second := `{"ok":true}`
	d := newRewrite(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if strings.Contains(string(b), `"chat_id":"-42"`) {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"ok":false,"error_code":400,"description":"Bad Request: group chat was upgraded","parameters":{"migrate_to_chat_id":-1001234567890}}`)
			return
		}
		_, _ = io.WriteString(w, second)
	}, time.Second)
	n := NewTelegramNotifier(d)
	if err := n.Send(context.Background(), goodToken, "-42", "x"); err != nil {
		t.Fatal(err)
	}
	if len(d.bodies) != 2 || !strings.Contains(d.bodies[1], `"chat_id":"-1001234567890"`) {
		t.Fatalf("bodies = %v", d.bodies)
	}
	// An answer that names yet another chat is not followed again.
	second = `{"ok":false,"error_code":400,"parameters":{"migrate_to_chat_id":-1009}}`
	var se *SendError
	if err := n.Send(context.Background(), goodToken, "-42", "x"); !errors.As(err, &se) || se.Permanent || len(d.bodies) != 4 {
		t.Fatalf("err = %v after %d calls", err, len(d.bodies))
	}
}

// The transport error names the URL, and so the token; the SendError must not.
func TestTelegramNetworkErrorHidesToken(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	u, _ := url.Parse(srv.URL)
	srv.Close()
	err := NewTelegramNotifier(&rewriteDoer{target: u, client: &http.Client{Timeout: time.Second}}).Send(context.Background(), goodToken, "42", "x")
	var se *SendError
	if !errors.As(err, &se) || se.Permanent || !se.Telegram || strings.Contains(err.Error(), "secret") || errors.Unwrap(err) != nil {
		t.Fatalf("err = %v", err)
	}
}

func TestTelegramSendRevalidates(t *testing.T) {
	d := newRewrite(t, func(http.ResponseWriter, *http.Request) { t.Error("request sent") }, time.Second)
	for _, c := range [][3]string{{"x/../y", "42", KindBadToken}, {goodToken, "", KindChatNotFound}} {
		var se *SendError
		if err := NewTelegramNotifier(d).Send(context.Background(), c[0], c[1], "x"); !errors.As(err, &se) || se.Kind != c[2] || !se.Permanent {
			t.Fatalf("%v: %v", c, err)
		}
	}
}

func TestTelegramMessage(t *testing.T) {
	started := time.Date(2026, 10, 20, 9, 5, 7, 0, time.UTC)
	id := uuid.MustParse("01920000-0000-7000-8000-0000000000bb")
	link := func(path string) string { return "\n<a href=\"" + publicURL + path + "\">Open in Proreta</a>" }
	evil := `</b><a href="https://evil">x</a> & *y*`
	safe := `&lt;/b&gt;&lt;a href="https://evil"&gt;x&lt;/a&gt; &amp; *y*`
	for _, c := range []struct {
		kind    string
		payload map[string]any
		want    string
	}{
		{DeliveryOpened, map[string]any{"monitorId": monitorID, "monitorName": evil, "url": "https://a.example/a&b?token=s3cr3t", "reason": "a<b", "startedAt": started},
			"🔴 <b>" + safe + "</b> is down\nhttps://a.example/a&amp;b\nReason: a&lt;b\nSince: 2026-10-20 09:05:07 UTC" + link("/monitors/"+monitorID.String())},
		{DeliveryReminder, map[string]any{"monitorName": evil, "durationSeconds": 600}, "🔔 <b>" + safe + "</b> is still down (10m)"},
		{DeliveryResolved, map[string]any{"monitorName": evil, "durationSeconds": 60}, "🟢 <b>" + safe + "</b> is back up after 1m"},
		{DeliveryTLSExpiring, map[string]any{"monitorName": evil, "tlsNotAfter": started, "daysLeft": 1}, "⚠️ TLS certificate for <b>" + safe + "</b> expires in 1 day (2026-10-20)"},
		{DeliveryAgentOffline, map[string]any{"speculaId": id, "speculaName": evil}, "🔴 Specula <b>" + safe + "</b> is offline" + link("/specula")},
		{DeliveryAgentOnline, map[string]any{"speculaId": id, "speculaName": evil, "durationSeconds": 60}, "🟢 Specula <b>" + safe + "</b> is back online after 1m" + link("/specula")},
		{DeliveryIncidentOpened, map[string]any{"incidentId": id, "incidentNumber": 12, "title": evil, "severity": "sev2", "status": "investigating"},
			"🚨 Incident <b>#12 " + safe + "</b> opened\nSeverity: sev2 · Status: investigating" + link("/incidents/"+id.String())},
		{DeliveryIncidentUpdated, map[string]any{"incidentId": id, "incidentNumber": 12, "title": "T", "body": evil}, "📝 Incident <b>#12 T</b> updated\n" + safe + link("/incidents/"+id.String())},
		{DeliveryIncidentResolved, map[string]any{"incidentId": id, "incidentNumber": 12, "title": "T"}, "🟢 Incident <b>#12 T</b> resolved" + link("/incidents/"+id.String())},
	} {
		got, err := TelegramMessage(c.kind, mustJSON(t, c.payload), publicURL)
		if err != nil || got != c.want {
			t.Errorf("%s: %v\ngot  %q\nwant %q", c.kind, err, got, c.want)
		}
	}
	if got := telegramMarkup.test(publicURL); got != `✅ Test message from Proreta: alerts will be posted here. <a href="`+publicURL+`">Open Proreta</a>` {
		t.Errorf("test message = %q", got)
	}
	if _, err := TelegramMessage("nope", []byte(`{}`), publicURL); !errors.Is(err, ErrBadPayload) {
		t.Errorf("unknown kind: %v", err)
	}
}

// The longest values the app accepts stay under Telegram's 4096 characters once the entities are
// parsed, counted in UTF-16 units, and no cut splits an entity.
func TestTelegramMessageFitsLimit(t *testing.T) {
	tag := regexp.MustCompile(`<[^>]*>`)
	for kind, p := range map[string]map[string]any{
		DeliveryOpened:          {"monitorId": monitorID, "monitorName": strings.Repeat("😀", 80), "url": "https://a.example/" + strings.Repeat("%E2%82%AC", 600), "reason": "timeout", "startedAt": time.Now()},
		DeliveryIncidentUpdated: {"incidentId": uuid.New(), "incidentNumber": 123456, "title": strings.Repeat("😀", 200), "body": strings.Repeat("😀<&", 1000), "severity": "sev1", "status": "investigating"},
	} {
		got, err := TelegramMessage(kind, mustJSON(t, p), publicURL)
		if err != nil {
			t.Fatal(err)
		}
		plain := html.UnescapeString(tag.ReplaceAllString(got, ""))
		if n := len(utf16.Encode([]rune(plain))); n > 4096 || n < 1000 {
			t.Errorf("%s: %d UTF-16 units", kind, n)
		}
		if !strings.Contains(plain, "…") || !strings.HasSuffix(plain, "\nOpen in Proreta") {
			t.Errorf("%s: not cut or link lost: %q", kind, plain[len(plain)-60:])
		}
	}
	for in, want := range map[string]string{"": "", "abc": "abc", "abcd": "ab…", "a😀b": "a…", "😀😀": "😀…"} {
		if got := cutUTF16(in, 3); got != want {
			t.Errorf("cutUTF16(%q) = %q, want %q", in, got, want)
		}
	}
}
