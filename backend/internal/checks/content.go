package checks

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"
)

// MaxContentBytes is how much of an answer's body a content check reads.
const MaxContentBytes = 256 << 10

// Modes of Content.
const (
	ContentContains    = "contains"
	ContentNotContains = "not_contains"
	ContentJSONField   = "json_field"
)

// Content is what the body of an http answer must (or must not) contain. Field is the dotted path
// of ContentJSONField, whose value is compared with Value as text. It is also the stored form of
// the rule (monitors.config and the sealed request).
type Content struct {
	Mode  string `json:"mode"`
	Value string `json:"value"`
	Field string `json:"field,omitempty"`
}

// check reads the body of resp and returns the error kind, empty when the rule is met. A read
// error is returned as it is. Whatever cannot be proven fails: a "not contains" over a part of the
// body, or over bytes that are not text, would be a false pass. No part of the body leaves this
// function.
func (c Content) check(resp *http.Response) (kind string, err error) {
	// The request asked for identity; a compressed body is not opened, so it cannot grow in memory.
	if enc := resp.Header.Get("Content-Encoding"); enc != "" && !strings.EqualFold(enc, "identity") {
		return KindUnreadableContent, nil
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, MaxContentBytes+1))
	if err != nil {
		return "", err
	}
	tooLarge := len(body) > MaxContentBytes
	if tooLarge {
		body = body[:MaxContentBytes]
	}
	switch c.Mode {
	case ContentContains, ContentNotContains:
		found := bytes.Contains(body, []byte(c.Value))
		switch {
		case found && c.Mode == ContentContains:
			return "", nil
		case found:
			return KindUnexpectedContent, nil
		case tooLarge:
			return KindContentTooLarge, nil
		case !utf8.Valid(body) || bytes.IndexByte(body, 0) >= 0:
			return KindUnreadableContent, nil
		case c.Mode == ContentContains:
			return KindUnexpectedContent, nil
		}
		return "", nil
	case ContentJSONField:
		switch {
		case tooLarge:
			return KindContentTooLarge, nil
		case !utf8.Valid(body) || !json.Valid(body):
			return KindUnreadableContent, nil
		}
		if got, ok := jsonField(body, c.Field); !ok || got != c.Value {
			return KindUnexpectedContent, nil
		}
		return "", nil
	}
	return KindOther, nil // a mode this version does not know is never a pass
}

// jsonField returns the scalar at the dotted path of a valid JSON document as text: a string
// without its quotes, anything else as written. ok is false for a missing field, an object or an
// array.
func jsonField(doc []byte, path string) (value string, ok bool) {
	raw := json.RawMessage(bytes.TrimSpace(doc))
	for _, part := range strings.Split(path, ".") {
		switch raw[0] {
		case '{':
			var m map[string]json.RawMessage
			if json.Unmarshal(raw, &m) != nil {
				return "", false
			}
			if raw, ok = m[part]; !ok {
				return "", false
			}
		case '[':
			var a []json.RawMessage
			i, err := strconv.Atoi(part)
			if err != nil || json.Unmarshal(raw, &a) != nil || i < 0 || i >= len(a) {
				return "", false
			}
			raw = a[i]
		default:
			return "", false
		}
	}
	switch raw[0] {
	case '{', '[':
		return "", false
	case '"':
		err := json.Unmarshal(raw, &value)
		return value, err == nil
	}
	return string(raw), true
}
