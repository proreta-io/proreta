package turnstile

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestVerify(t *testing.T) {
	for name, c := range map[string]struct {
		status int
		body   string
		ok     bool
		err    bool
	}{
		"accepted":           {200, `{"success":true,"hostname":"Proreta.example.com","error-codes":[]}`, true, false},
		"another host":       {200, `{"success":true,"hostname":"evil.example.net"}`, false, false},
		"no host":            {200, `{"success":true}`, false, false},
		"invalid token":      {200, `{"success":false,"error-codes":["invalid-input-response"]}`, false, false},
		"used token":         {200, `{"success":false,"error-codes":["timeout-or-duplicate"]}`, false, false},
		"wrong secret":       {400, `{"success":false,"error-codes":["invalid-input-secret"]}`, false, true},
		"internal error":     {200, `{"success":false,"error-codes":["internal-error"]}`, false, true},
		"success with a 500": {500, `{"success":true,"hostname":"proreta.example.com"}`, false, true},
		"not JSON":           {502, `<html>bad gateway</html>`, false, true},
		"too large":          {200, `{"pad":"` + strings.Repeat("x", maxBodyBytes) + `","success":true,"hostname":"proreta.example.com"}`, false, true},
	} {
		t.Run(name, func(t *testing.T) {
			var got url.Values
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_ = r.ParseForm()
				got = r.PostForm
				w.WriteHeader(c.status)
				_, _ = io.WriteString(w, c.body)
			}))
			defer srv.Close()
			v := &Verifier{client: srv.Client(), endpoint: srv.URL, secret: "s3cr3t", hostname: "proreta.example.com", log: slog.New(slog.DiscardHandler)}
			ok, err := v.Verify(context.Background(), "tok")
			if ok != c.ok || (err != nil) != c.err {
				t.Fatalf("ok=%v err=%v", ok, err)
			}
			if err != nil && (strings.Contains(err.Error(), "s3cr3t") || strings.Contains(err.Error(), "tok ")) {
				t.Fatalf("error carries a secret: %v", err)
			}
			// Nothing but the secret and the token is sent.
			if want := (url.Values{"secret": {"s3cr3t"}, "response": {"tok"}}); !reflect.DeepEqual(got, want) {
				t.Fatalf("sent %v", got)
			}
		})
	}
}

func TestVerifyUnreachable(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
	defer srv.Close()
	defer close(release)
	client := srv.Client()
	client.Timeout = 50 * time.Millisecond
	v := &Verifier{client: client, endpoint: srv.URL, secret: "s3cr3t", hostname: "h", log: slog.New(slog.DiscardHandler)}
	if ok, err := v.Verify(context.Background(), "tok"); ok || err == nil || strings.Contains(err.Error(), "s3cr3t") {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
}

// The production client is the guarded one: a loopback endpoint is refused before anything is sent.
func TestNewUsesTheGuardedClient(t *testing.T) {
	v := New("s3cr3t", "h", nil, slog.New(slog.DiscardHandler))
	if v.endpoint != siteverifyURL {
		t.Fatal(v.endpoint)
	}
	v.endpoint = "https://127.0.0.1/"
	if ok, err := v.Verify(context.Background(), "tok"); ok || err == nil || !strings.Contains(err.Error(), "not allowed") {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
}
