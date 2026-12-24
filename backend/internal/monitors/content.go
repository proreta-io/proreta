package monitors

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/proreta-io/proreta/backend/internal/checks"
	"github.com/proreta-io/proreta/backend/internal/platform/validation"
)

// Limits of the rules for the answer of an http monitor.
const (
	MaxContentValueChars = 512
	MaxContentFieldChars = 256
	MaxContentFieldParts = 10
	MaxResponseMsLimit   = TimeoutSeconds * 1000

	fieldContent       = "http.content"
	fieldMaxResponseMs = "http.maxResponseMs"
)

// planContent applies the content rule and the response time limit of h to cfg and returns the
// changed field names. method is the method after the change.
func planContent(verr *validation.Error, cfg *httpConfig, h *HTTPSettings, method string) (changed []string) {
	if c := h.Content; c != nil {
		switch msg := checkContent(*c); {
		case c.Value == "":
			changed = appendIf(changed, fieldContent, cfg.Content != nil)
			cfg.Content = nil
		case msg != "":
			verr.Add(fieldContent, msg)
		default:
			changed = appendIf(changed, fieldContent, cfg.Content == nil || *cfg.Content != *c)
			cfg.Content = c
		}
	}
	if cfg.Content != nil && method == "HEAD" {
		verr.Add(fieldContent, "is not allowed with HEAD, whose answer has no body")
	}
	if v := h.MaxResponseMs; v != nil {
		if *v < 0 || *v > MaxResponseMsLimit {
			verr.Add(fieldMaxResponseMs, fmt.Sprintf("must be between 1 and %d milliseconds, or 0 for no limit", MaxResponseMsLimit))
		} else {
			changed = appendIf(changed, fieldMaxResponseMs, *v != cfg.MaxResponseMs)
			cfg.MaxResponseMs = *v
		}
	}
	return changed
}

func checkContent(c checks.Content) string {
	for _, s := range []string{c.Value, c.Field} {
		if !utf8.ValidString(s) || strings.ContainsRune(s, 0) {
			return "must be text"
		}
	}
	if utf8.RuneCountInString(c.Value) > MaxContentValueChars {
		return fmt.Sprintf("value must be at most %d characters", MaxContentValueChars)
	}
	switch c.Mode {
	case checks.ContentContains, checks.ContentNotContains:
		if c.Field != "" {
			return "field is only for the mode json_field"
		}
	case checks.ContentJSONField:
		parts := strings.Split(c.Field, ".")
		switch {
		case c.Field == "":
			return "field is required for the mode json_field"
		case utf8.RuneCountInString(c.Field) > MaxContentFieldChars:
			return fmt.Sprintf("field must be at most %d characters", MaxContentFieldChars)
		case len(parts) > MaxContentFieldParts:
			return fmt.Sprintf("field must have at most %d parts", MaxContentFieldParts)
		case slices.Contains(parts, ""):
			return "field must be names separated by single dots, such as checks.0.status"
		}
	default:
		return "mode must be contains, not_contains or json_field"
	}
	return ""
}
