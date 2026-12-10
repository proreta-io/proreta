package public

import (
	"context"
	"crypto/sha256"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/proreta-io/proreta/backend/internal/platform/clock"
)

// memberSource answers by token: "member" is let in, "other" is a valid session without access,
// anything else has no valid session.
type memberSource struct {
	*fakeSource
	asked int
}

func (m *memberSource) MemberAccess(_ context.Context, _ string, hash []byte) (string, error) {
	m.asked++
	switch {
	case string(hash) == string(sum("member")):
		return AccessOK, nil
	case string(hash) == string(sum("other")):
		return AccessForbidden, nil
	}
	return AccessLogin, nil
}

func sum(s string) []byte { h := sha256.Sum256([]byte(s)); return h[:] }

func TestMembersOnlyPage(t *testing.T) {
	h := newHarness(t)
	h.src.pages["acme"] = stored{payload: payload(t, nil), members: true}
	ms := &memberSource{fakeSource: h.src}
	handler := NewHandler(Config{PublicURL: publicURL, TrustedProxyHops: 1, CookieSecure: true},
		Deps{Source: h.src, Members: ms, Cookies: NewCookieSigner([]byte("0123456789abcdef0123456789abcdef")), Clock: clock.NewFake(time.Now())})
	h.srv.Config.Handler = handler

	cookie := func(v string) map[string]string { return map[string]string{"Cookie": "__Host-proreta_session=" + v} }

	r := h.get("/status/acme")
	if r.code != http.StatusFound || r.header.Get("Location") != "/login?next=%2Fstatus%2Facme" {
		t.Fatalf("anonymous: %d %q, want a redirect to the sign-in", r.code, r.header.Get("Location"))
	}
	if ms.asked != 0 {
		t.Fatal("a visitor without a cookie must not reach the database")
	}
	if r = h.do(http.MethodGet, "/status/acme", "", cookie("expired")); r.code != http.StatusFound {
		t.Fatalf("no valid session: %d, want a redirect", r.code)
	}
	r = h.do(http.MethodGet, "/status/acme", "", cookie("other"))
	if r.code != http.StatusForbidden || strings.Contains(r.body, "Acme") {
		t.Fatalf("not a member: %d, want 403 without the page", r.code)
	}
	r = h.do(http.MethodGet, "/status/acme", "", cookie("member"))
	if r.code != http.StatusOK || !strings.Contains(r.body, "Database") {
		t.Fatalf("member: %d, want the page", r.code)
	}
	// Those routes answer 404 for it, so the page must not link to them.
	for _, link := range []string{"/feed.rss", ".json"} {
		if strings.Contains(r.body, link) {
			t.Fatalf("a members-only page links to %s", link)
		}
	}
	if cc := r.header.Get("Cache-Control"); cc != "private, no-store" || !strings.Contains(r.header.Get("Vary"), "Cookie") {
		t.Fatalf("member answer must not be shared-cacheable: %q %q", cc, r.header.Get("Vary"))
	}
	// The machine-readable routes never serve it, even to a member.
	for _, path := range []string{"/status/acme.json", "/status/acme/feed.rss", "/status/acme/badge", "/status/acme/embed.js"} {
		if r = h.do(http.MethodGet, path, "", cookie("member")); r.code != http.StatusNotFound {
			t.Fatalf("%s: %d, want 404", path, r.code)
		}
	}
}

func TestMembersOnlyNeedsAMemberSource(t *testing.T) {
	h := newHarness(t)
	h.src.pages["acme"] = stored{payload: payload(t, nil), members: true}
	// fakeSource is not a MemberSource: the page must stay closed rather than open.
	if r := h.get("/status/acme"); r.code != http.StatusNotFound {
		t.Fatalf("no member source: %d, want 404", r.code)
	}
}
