package incidents

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/proreta-io/proreta/backend/internal/authz"
	"github.com/proreta-io/proreta/backend/internal/platform/validation"
)

func TestCheckTransition(t *testing.T) {
	cases := []struct {
		source, from, to string
		want             error
	}{
		{SourceManual, StatusOpen, StatusInvestigating, nil},
		{SourceManual, StatusInvestigating, StatusIdentified, nil},
		{SourceManual, StatusMitigated, StatusInvestigating, nil}, // it got worse again
		{SourceSecurity, StatusIdentified, StatusResolved, nil},
		{SourceManual, StatusOpen, StatusResolved, nil},
		{SourceManual, StatusResolved, StatusInvestigating, ErrResolved},
		{SourceManual, StatusResolved, StatusResolved, ErrResolved},
		{SourceManual, StatusIdentified, StatusIdentified, ErrInvalidTransition},
		{SourceManual, StatusOpen, "closed", ErrInvalidTransition},
		{SourceMonitor, StatusOpen, StatusResolved, ErrAutomatic},
		{SourceSpecula, StatusOpen, StatusInvestigating, ErrAutomatic},
	}
	for _, c := range cases {
		err := checkTransition(c.source, c.from, c.to)
		if (c.want == nil) != (err == nil) || (c.want != nil && !errors.Is(err, c.want)) {
			t.Errorf("%s %s -> %s: err = %v, want %v", c.source, c.from, c.to, err, c.want)
		}
	}
}

func TestStatusTimes(t *testing.T) {
	now := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	earlier := now.Add(-time.Hour)
	if ack, mit := statusTimes(StatusOpen, nil, nil, now); ack != nil || mit != nil {
		t.Fatalf("open: %v %v", ack, mit)
	}
	if ack, mit := statusTimes(StatusInvestigating, nil, nil, now); ack == nil || !ack.Equal(now) || mit != nil {
		t.Fatalf("investigating: %v %v", ack, mit)
	}
	if ack, mit := statusTimes(StatusMitigated, &earlier, nil, now); !ack.Equal(earlier) || mit == nil || !mit.Equal(now) {
		t.Fatalf("mitigated keeps the first acknowledge: %v %v", ack, mit)
	}
	if _, mit := statusTimes(StatusResolved, &earlier, &earlier, now); !mit.Equal(earlier) {
		t.Fatalf("resolve keeps the mitigation time: %v", mit)
	}
	if _, mit := statusTimes(StatusResolved, &earlier, nil, now); mit == nil || !mit.Equal(now) {
		t.Fatalf("resolve without a mitigation records one: %v", mit)
	}
}

func TestValidateDetails(t *testing.T) {
	ok := details{Title: "Checkout down", Severity: "sev2", Visibility: VisibilityTenant}
	verr := &validation.Error{}
	validateDetails(verr, ok, true)
	if verr.Err() != nil {
		t.Fatal(verr)
	}
	for name, d := range map[string]details{
		"title":       {Severity: "sev1", Visibility: VisibilityTenant},
		"severity":    {Title: "x", Severity: "sev5", Visibility: VisibilityTenant},
		"visibility":  {Title: "x", Severity: "sev1", Visibility: "public"},
		"summary":     {Title: "x", Severity: "sev1", Visibility: VisibilityTenant, Summary: strings.Repeat("a", MaxSummary+1)},
		"publicTitle": {Title: "x", Severity: "sev1", Visibility: VisibilityTenant, PublicTitle: strings.Repeat("ä", MaxTitle+1)},
	} {
		verr := &validation.Error{}
		validateDetails(verr, d, true)
		if verr.Err() == nil || verr.Fields[0].Field != name {
			t.Errorf("%s: %v", name, verr.Fields)
		}
	}
	// An automatic incident needs neither title nor severity.
	verr = &validation.Error{}
	validateDetails(verr, details{Visibility: VisibilityTenant}, false)
	if verr.Err() != nil {
		t.Fatal(verr)
	}
}

func TestNormalizeTags(t *testing.T) {
	got, err := normalizeTags([]string{" DNS ", "dns", "db-primary", "a1"})
	if err != nil || strings.Join(got, ",") != "a1,db-primary,dns" {
		t.Fatalf("got %v %v", got, err)
	}
	for _, bad := range []string{"", "-x", "with space", strings.Repeat("a", 41), "ünï"} {
		if _, err := normalizeTags([]string{bad}); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	many := make([]string, MaxTags+1)
	for i := range many {
		many[i] = "t" + strings.Repeat("x", i)
	}
	if _, err := normalizeTags(many); err == nil {
		t.Error("more than MaxTags accepted")
	}
}

func TestValidateExternalURL(t *testing.T) {
	for _, ok := range []string{"https://tracker.example.com/T-1", "https://example.com"} {
		if err := validateExternalURL(ok); err != nil {
			t.Errorf("%s: %v", ok, err)
		}
	}
	for _, bad := range []string{"http://example.com", "javascript:alert(1)", "https://", "ftp://x", "https://user:pw@example.com/", "/relative"} {
		if err := validateExternalURL(bad); err == nil {
			t.Errorf("%s accepted", bad)
		}
	}
}

func TestValidateMarkdown(t *testing.T) {
	ok := "# Title\n[a](https://example.com) [b](http://x) [mail](mailto:ops@example.com) ![img](https://x/y.png) [rel](/path) <https://auto>\n[ref]: https://example.com"
	if err := validateMarkdown(ok); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"[x](javascript:alert(1))", "[x]( JAVASCRIPT:alert(1))", "![x](data:image/png;base64,AA)", "<javascript:alert(1)>",
		"[ref]: vbscript:msgbox", "[x](<javascript:alert(1)>)"} {
		if err := validateMarkdown(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	if err := validateMarkdown(strings.Repeat("a", MaxPostmortemLen+1)); err == nil {
		t.Error("oversized body accepted")
	}
	if err := validateMarkdown(PostmortemTemplate); err != nil {
		t.Errorf("template: %v", err)
	}
}

func TestDeadlineDue(t *testing.T) {
	aware := time.Date(2026, 1, 31, 9, 30, 0, 0, time.FixedZone("CET", 3600))
	fix := time.Date(2026, 2, 10, 12, 0, 0, 0, time.UTC)
	custom := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	a := aware.UTC()
	cases := map[string]time.Time{
		PresetGDPR72h:          a.Add(72 * time.Hour),
		PresetNIS2Notification: a.Add(72 * time.Hour),
		PresetNIS2Early24h:     a.Add(24 * time.Hour),
		PresetCRAEarly24h:      a.Add(24 * time.Hour),
		PresetNIS2Final1m:      time.Date(2026, 3, 3, 8, 30, 0, 0, time.UTC), // Go's AddDate normalises 31 February
		PresetCRAFinal14d:      fix.Add(14 * 24 * time.Hour),
		PresetCustom:           custom,
	}
	for preset, want := range cases {
		got, err := deadlineDue(preset, &aware, &fix, &custom)
		if err != nil || !got.Equal(want) || got.Location() != time.UTC {
			t.Errorf("%s: %v %v, want %v", preset, got, err, want)
		}
	}
	if _, err := deadlineDue(PresetGDPR72h, nil, nil, nil); err == nil {
		t.Error("no awareness time accepted")
	}
	if _, err := deadlineDue(PresetCRAFinal14d, &aware, nil, nil); err == nil {
		t.Error("final CRA report without a fix accepted")
	}
	if _, err := deadlineDue(PresetCustom, &aware, nil, nil); err == nil {
		t.Error("custom without dueAt accepted")
	}
	if _, err := deadlineDue("dora_4h", &aware, nil, nil); err == nil {
		t.Error("unknown preset accepted")
	}
}

func TestPostmortemMove(t *testing.T) {
	cases := []struct {
		from, to string
		publish  bool
		ok       bool
	}{
		{PostmortemDraft, PostmortemInReview, false, true},
		{PostmortemInReview, PostmortemDraft, false, true},
		{PostmortemInReview, PostmortemApproved, true, true},
		{PostmortemApproved, PostmortemPublished, true, true},
		{PostmortemApproved, PostmortemDraft, true, true},
		{PostmortemPublished, PostmortemDraft, true, true},
		{PostmortemDraft, PostmortemApproved, false, false},
		{PostmortemDraft, PostmortemPublished, false, false},
		{PostmortemInReview, PostmortemPublished, false, false},
		{PostmortemPublished, PostmortemApproved, false, false},
		{PostmortemDraft, PostmortemDraft, false, false},
	}
	for _, c := range cases {
		publish, err := postmortemMove(c.from, c.to)
		if (err == nil) != c.ok || (c.ok && publish != c.publish) || (!c.ok && !errors.Is(err, ErrPostmortemRule)) {
			t.Errorf("%s -> %s: publish=%v err=%v", c.from, c.to, publish, err)
		}
	}
}

func TestValidateCVSS(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	verr := &validation.Error{}
	validateCVSS(verr, "CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:H/A:H", f(9.8))
	validateCVSS(verr, "CVSS:4.0/AV:N/AC:L/AT:N/PR:N/UI:N/VC:H/VI:H/VA:H/SC:N/SI:N/SA:N", f(10))
	validateCVSS(verr, "", f(0))
	if verr.Err() != nil {
		t.Fatal(verr)
	}
	for _, c := range []struct {
		v string
		s *float64
	}{{"CVSS:2.0/AV:N", nil}, {"AV:N/AC:L", nil}, {"", f(10.1)}, {"", f(-0.1)}, {"", f(7.25)}} {
		verr := &validation.Error{}
		validateCVSS(verr, c.v, c.s)
		if verr.Err() == nil {
			t.Errorf("%q %v accepted", c.v, c.s)
		}
	}
}

func TestVisible(t *testing.T) {
	project, other := uuid.New(), uuid.New()
	creator, commander, listed, someone := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	restricted := Incident{ProjectID: &project, Visibility: VisibilityRestricted, CreatedBy: &creator, CommanderUserID: &commander}
	in := func(user uuid.UUID, org authz.Role, proj authz.Role) Actor {
		a := Actor{UserID: user, Access: authz.Actor{UserID: user, Role: org, Projects: map[uuid.UUID]authz.Role{}}}
		if proj != "" {
			a.Access.Projects[project] = proj
		}
		return a
	}
	cases := []struct {
		name   string
		a      Actor
		access bool
		want   bool
	}{
		{"creator", in(creator, "", authz.Member), false, true},
		{"commander", in(commander, "", authz.Viewer), false, true},
		{"access list", in(listed, "", authz.Viewer), true, true},
		{"organization owner", in(someone, authz.Owner, ""), false, true},
		{"organization maintainer", in(someone, authz.Maintainer, ""), false, false},
		{"project owner", in(someone, "", authz.Owner), false, false},
		{"other member", in(someone, authz.Member, ""), false, false},
		{"creator without the project", Actor{UserID: creator, Access: authz.Actor{UserID: creator, Projects: map[uuid.UUID]authz.Role{other: authz.Owner}}}, false, false},
	}
	for _, c := range cases {
		if got := visible(c.a, restricted, c.access); got != c.want {
			t.Errorf("%s: visible = %v", c.name, got)
		}
	}
	open := restricted
	open.Visibility = VisibilityTenant
	if !visible(in(someone, "", authz.Viewer), open, false) {
		t.Error("a viewer of the project does not see a tenant-visible incident")
	}
	specula := Incident{Visibility: VisibilityTenant}
	if visible(in(someone, "", authz.Owner), specula, false) || !visible(in(someone, authz.Viewer, ""), specula, false) {
		t.Error("an incident without a project needs an organization role")
	}
}
