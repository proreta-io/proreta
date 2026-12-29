package incidents

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/proreta-io/proreta/backend/internal/platform/validation"
)

// Pure rules of incident management, kept free of the database so they are unit tested.

var statusOrder = []string{StatusOpen, StatusInvestigating, StatusIdentified, StatusMitigated, StatusResolved}

func validStatus(s string) bool { return slices.Contains(statusOrder, s) }

// checkTransition allows any move between the unresolved statuses of a manual or security incident
// (an outage can get worse again), and resolving from any of them. A resolved incident is final:
// a recurrence is a new incident. Automatic incidents never change status by hand.
func checkTransition(source, from, to string) error {
	switch {
	case source == SourceMonitor || source == SourceSpecula:
		return ErrAutomatic
	case from == StatusResolved:
		return ErrResolved
	case !validStatus(to):
		return fmt.Errorf("%w: unknown status %q", ErrInvalidTransition, to)
	case from == to:
		return fmt.Errorf("%w: already %s", ErrInvalidTransition, to)
	}
	return nil
}

// statusTimes returns acknowledged_at and mitigated_at after a move to status to: leaving open
// acknowledges, reaching mitigated (or resolving without a mitigation) records the mitigation.
// Times already recorded are kept.
func statusTimes(to string, ack, mitigated *time.Time, now time.Time) (*time.Time, *time.Time) {
	if ack == nil && to != StatusOpen {
		ack = &now
	}
	if mitigated == nil && (to == StatusMitigated || to == StatusResolved) {
		mitigated = &now
	}
	return ack, mitigated
}

// capTime returns t, or at when t is later: a change recorded for a past moment must not leave a
// later milestone behind it.
func capTime(t *time.Time, at time.Time) *time.Time {
	if t != nil && t.After(at) {
		return &at
	}
	return t
}

// clockSkew is how far ahead of the server clock a given time may be.
const clockSkew = time.Minute

// validateWhen checks a time a person gives for something that already happened: not in the
// future and not before the incident started.
func validateWhen(verr *validation.Error, field string, at, started, now time.Time) {
	switch {
	case at.After(now.Add(clockSkew)):
		verr.Add(field, "must not be in the future")
	case at.Before(started):
		verr.Add(field, "must not be before the incident started")
	}
}

// validateMilestones checks acknowledged_at and mitigated_at against the other times of the
// incident: inside [started, resolved or now] and not mitigated before acknowledged.
func validateMilestones(verr *validation.Error, started, now time.Time, resolved, ack, mitigated *time.Time) {
	for _, m := range []struct {
		field string
		t     *time.Time
	}{{"acknowledgedAt", ack}, {"mitigatedAt", mitigated}} {
		if m.t == nil {
			continue
		}
		validateWhen(verr, m.field, *m.t, started, now)
		if resolved != nil && m.t.After(*resolved) {
			verr.Add(m.field, "must not be after the incident was resolved")
		}
	}
	if ack != nil && mitigated != nil && mitigated.Before(*ack) {
		verr.Add("mitigatedAt", "must not be before acknowledgedAt")
	}
}

var severities = []string{"sev1", "sev2", "sev3", "sev4"}

// details are the free fields of an incident.
type details struct {
	Title, PublicTitle, Severity, Summary, Visibility string
}

// validateDetails checks the fields; titled requires a title and a severity (manual and security
// incidents).
func validateDetails(verr *validation.Error, d details, titled bool) {
	title := strings.TrimSpace(d.Title)
	switch {
	case titled && title == "":
		verr.Add("title", "is required")
	case utf8.RuneCountInString(title) > MaxTitle:
		verr.Add("title", fmt.Sprintf("at most %d characters", MaxTitle))
	}
	if utf8.RuneCountInString(d.PublicTitle) > MaxTitle {
		verr.Add("publicTitle", fmt.Sprintf("at most %d characters", MaxTitle))
	}
	switch {
	case titled && d.Severity == "":
		verr.Add("severity", "is required")
	case d.Severity != "" && !slices.Contains(severities, d.Severity):
		verr.Add("severity", "must be sev1, sev2, sev3 or sev4")
	}
	if utf8.RuneCountInString(d.Summary) > MaxSummary {
		verr.Add("summary", fmt.Sprintf("at most %d characters", MaxSummary))
	} else if err := validateMarkdown(d.Summary); err != nil {
		verr.Add("summary", err.Error())
	}
	if d.Visibility != VisibilityTenant && d.Visibility != VisibilityRestricted {
		verr.Add("visibility", "must be tenant or restricted")
	}
}

var tagPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,39}$`)

// normalizeTags lower-cases, trims, deduplicates and sorts tags and checks their form and count.
func normalizeTags(in []string) ([]string, error) {
	out := make([]string, 0, len(in))
	for _, t := range in {
		t = strings.ToLower(strings.TrimSpace(t))
		if !tagPattern.MatchString(t) {
			return nil, fmt.Errorf("tag %q: 1 to 40 lower-case letters, digits and hyphens, starting with a letter or digit", t)
		}
		if !slices.Contains(out, t) {
			out = append(out, t)
		}
	}
	if len(out) > MaxTags {
		return nil, fmt.Errorf("at most %d tags", MaxTags)
	}
	slices.Sort(out)
	return out, nil
}

// validateExternalURL accepts an absolute https URL with a host, at most 2000 characters.
func validateExternalURL(s string) error {
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" || u.Host == "" || len(s) > 2000 || u.User != nil {
		return errors.New("must be an https URL")
	}
	return nil
}

// markdownLink finds link and image destinations and autolinks with a scheme.
var markdownLink = regexp.MustCompile(`(?:\]\(\s*<?|<|^\[[^\]]+\]:\s*<?)([A-Za-z][A-Za-z0-9+.\-]*):`)

// validateMarkdown checks the size of a Markdown body and that every link with a scheme uses
// http, https or mailto. The web and the status page render Markdown without raw HTML; this
// refuses a javascript: or data: link before it is stored.
func validateMarkdown(md string) error {
	if len(md) > MaxPostmortemLen {
		return fmt.Errorf("at most %d bytes", MaxPostmortemLen)
	}
	for _, line := range strings.Split(md, "\n") {
		for _, m := range markdownLink.FindAllStringSubmatch(strings.TrimSpace(line), -1) {
			switch strings.ToLower(m[1]) {
			case "http", "https", "mailto":
			default:
				return fmt.Errorf("link scheme %q is not allowed (http, https, mailto)", m[1])
			}
		}
	}
	return nil
}

// Deadline presets: the recording aid for reporting duties. The product records and reminds; the
// operator decides whether a duty applies and files nothing through it.
const (
	PresetGDPR72h           = "gdpr_72h"
	PresetNIS2Early24h      = "nis2_early_24h"
	PresetNIS2Notification  = "nis2_notification_72h"
	PresetNIS2Final1m       = "nis2_final_1m"
	PresetCRAEarly24h       = "cra_early_24h"
	PresetCRAFinal14d       = "cra_final_14d"
	PresetCustom            = "custom"
	errDeadlineNeedsAware   = "the incident has no awareness time (awareAt)"
	errDeadlineNeedsMitigat = "the final CRA report is due 14 days after the fix: set the incident to mitigated first"
)

// presetLabels are the default labels of the presets.
var presetLabels = map[string]string{
	PresetGDPR72h:          "GDPR notification to the supervisory authority (72 h)",
	PresetNIS2Early24h:     "NIS2 early warning (24 h)",
	PresetNIS2Notification: "NIS2 incident notification (72 h)",
	PresetNIS2Final1m:      "NIS2 final report (1 month)",
	PresetCRAEarly24h:      "CRA early warning (24 h)",
	PresetCRAFinal14d:      "CRA final report (14 days after the fix)",
}

// deadlineDue computes the due time of a preset: from aware_at, except the final CRA report, which
// counts from the fix (mitigated_at). A custom deadline needs its own time.
func deadlineDue(preset string, aware, mitigated, custom *time.Time) (time.Time, error) {
	if preset == PresetCustom {
		if custom == nil {
			return time.Time{}, errors.New("a custom deadline needs dueAt")
		}
		return custom.UTC(), nil
	}
	if preset == PresetCRAFinal14d {
		if mitigated == nil {
			return time.Time{}, errors.New(errDeadlineNeedsMitigat)
		}
		return mitigated.UTC().Add(14 * 24 * time.Hour), nil
	}
	if aware == nil {
		return time.Time{}, errors.New(errDeadlineNeedsAware)
	}
	a := aware.UTC()
	switch preset {
	case PresetGDPR72h, PresetNIS2Notification:
		return a.Add(72 * time.Hour), nil
	case PresetNIS2Early24h, PresetCRAEarly24h:
		return a.Add(24 * time.Hour), nil
	case PresetNIS2Final1m:
		due := a.AddDate(0, 1, 0)
		if due.Day() != a.Day() { // the next month is shorter: its last day, not the overflow into the one after
			due = due.AddDate(0, 0, -due.Day())
		}
		return due, nil
	}
	return time.Time{}, fmt.Errorf("unknown preset %q", preset)
}

// Postmortem statuses.
const (
	PostmortemDraft     = "draft"
	PostmortemInReview  = "in_review"
	PostmortemApproved  = "approved"
	PostmortemPublished = "published"
)

// postmortemMove reports whether a postmortem may move from one status to another and whether the
// move needs postmortem.publish (approve, publish, and taking an approved or published one back).
func postmortemMove(from, to string) (needsPublish bool, err error) {
	type move struct{ from, to string }
	allowed := map[move]bool{
		{PostmortemDraft, PostmortemInReview}:     false,
		{PostmortemInReview, PostmortemDraft}:     false,
		{PostmortemInReview, PostmortemApproved}:  true,
		{PostmortemApproved, PostmortemDraft}:     true,
		{PostmortemApproved, PostmortemPublished}: true,
		{PostmortemPublished, PostmortemDraft}:    true,
	}
	p, ok := allowed[move{from, to}]
	if !ok {
		return false, fmt.Errorf("%w: %s to %s is not allowed", ErrPostmortemRule, from, to)
	}
	return p, nil
}

var cvssVector = regexp.MustCompile(`^CVSS:[34]\.[0-9]/[A-Za-z:/]{1,200}$`)

// validateCVSS checks a CVSS vector's form and a score in 0.0..10.0 with one decimal. Both are
// reference data copied from an advisory; nothing is computed from them.
func validateCVSS(verr *validation.Error, vector string, score *float64) {
	if vector != "" && !cvssVector.MatchString(vector) {
		verr.Add("cvssVector", "must look like CVSS:3.1/AV:N/AC:L/...")
	}
	if score != nil {
		s := strconv.FormatFloat(*score, 'f', -1, 64)
		if *score < 0 || *score > 10 || strings.Contains(s, ".") && len(s)-strings.Index(s, ".")-1 > 1 {
			verr.Add("cvssScore", "must be 0.0 to 10.0 with at most one decimal")
		}
	}
}

func sortStrings(s []string) { slices.Sort(s) }
