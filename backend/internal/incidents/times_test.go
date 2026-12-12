package incidents

import (
	"testing"
	"time"

	"github.com/proreta-io/proreta/backend/internal/platform/validation"
)

func TestCapTime(t *testing.T) {
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	later, earlier := at.Add(time.Hour), at.Add(-time.Hour)
	if got := capTime(&later, at); !got.Equal(at) {
		t.Fatalf("a later milestone is pulled back to the change: %v", got)
	}
	if got := capTime(&earlier, at); !got.Equal(earlier) {
		t.Fatalf("an earlier milestone is kept: %v", got)
	}
	if capTime(nil, at) != nil {
		t.Fatal("no milestone stays none")
	}
}

func TestValidateWhen(t *testing.T) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	started := now.Add(-5 * time.Hour)
	for _, c := range []struct {
		name string
		at   time.Time
		bad  bool
	}{
		{"now", now, false},
		{"within the clock skew", now.Add(30 * time.Second), false},
		{"future", now.Add(2 * time.Minute), true},
		{"at the start", started, false},
		{"before the start", started.Add(-time.Second), true},
	} {
		verr := &validation.Error{}
		validateWhen(verr, "at", c.at, started, now)
		if (verr.Err() != nil) != c.bad {
			t.Errorf("%s: refused = %v, want %v", c.name, verr.Err() != nil, c.bad)
		}
	}
}
