package auth

import (
	"net/http"
	"strings"
	"testing"
)

func TestNewAPITokenFormat(t *testing.T) {
	a, err := newAPIToken()
	if err != nil {
		t.Fatal(err)
	}
	b, _ := newAPIToken()
	if a == b {
		t.Fatal("two tokens are equal")
	}
	if !strings.HasPrefix(a, apiTokenPrefix) || !validAPITokenFormat(a) {
		t.Fatalf("token %q has the wrong shape", a)
	}
}

func TestValidAPITokenFormat(t *testing.T) {
	good, _ := newAPIToken()
	for in, want := range map[string]bool{
		good:                             true,
		strings.TrimPrefix(good, "prt_"): false, // no prefix: a session or Specula token
		"spc_" + strings.TrimPrefix(good, "prt_"): false,
		"prt_":                           false,
		"prt_short":                      false,
		"prt_" + strings.Repeat("!", 43): false,
		"":                               false,
	} {
		if got := validAPITokenFormat(in); got != want {
			t.Errorf("validAPITokenFormat(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestScopeAllowsMethod(t *testing.T) {
	for _, tc := range []struct {
		scope, method string
		want          bool
	}{
		{ScopeRead, http.MethodGet, true},
		{ScopeRead, http.MethodHead, true},
		{ScopeRead, http.MethodPost, false},
		{ScopeRead, http.MethodDelete, false},
		{ScopeWrite, http.MethodGet, true},
		{ScopeWrite, http.MethodPost, true},
		{ScopeWrite, http.MethodPatch, true},
		{"admin", http.MethodGet, false},
		{"", http.MethodGet, false},
	} {
		if got := ScopeAllowsMethod(tc.scope, tc.method); got != tc.want {
			t.Errorf("ScopeAllowsMethod(%q, %s) = %v, want %v", tc.scope, tc.method, got, tc.want)
		}
	}
}

func TestCleanAPITokenName(t *testing.T) {
	long := strings.Repeat("a", 101)
	for in, ok := range map[string]bool{"ci": true, "  my agent  ": true, "": false, "   ": false, long: false, strings.Repeat("a", 100): true} {
		if _, err := cleanAPITokenName(in); (err == nil) != ok {
			t.Errorf("cleanAPITokenName(%q) error = %v, want ok=%v", in, err, ok)
		}
	}
}
