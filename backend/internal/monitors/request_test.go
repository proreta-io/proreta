package monitors

import (
	"slices"
	"testing"

	"github.com/proreta-io/proreta/backend/internal/platform/validation"
)

func TestTargetMovedProblems(t *testing.T) {
	secret := "s3cret"
	keep, body := HeaderInput{Name: "Authorization"}, "payload"
	sent := HeaderInput{Name: "Authorization", Value: &secret}
	stored := httpConfig{HeaderNames: []string{"Authorization"}, BodySet: true}
	cases := []struct {
		name  string
		from  string
		to    string
		cfg   httpConfig
		h     HTTPSettings
		moved bool
		want  []string
	}{
		{"same host, nothing sent", "https://a.example/x", "https://A.example/y", stored, HTTPSettings{}, false, nil},
		{"other host, nothing sent", "https://a.example", "https://evil.example", stored, HTTPSettings{}, false, []string{fieldHeaders, fieldBody}},
		{"other host, header kept by name", "https://a.example", "https://evil.example", stored,
			HTTPSettings{Headers: &[]HeaderInput{keep}, Body: &body}, false, []string{fieldHeaders + "[0].value"}},
		{"other host, everything sent again", "https://a.example", "https://evil.example", stored,
			HTTPSettings{Headers: &[]HeaderInput{sent}, Body: &body}, false, nil},
		{"other host, values removed", "https://a.example", "https://evil.example", stored,
			HTTPSettings{Headers: &[]HeaderInput{}, Body: new(string)}, false, nil},
		{"other host, nothing stored", "https://a.example", "https://evil.example", httpConfig{}, HTTPSettings{}, false, nil},
		{"https to http", "https://a.example/x", "http://a.example/x", stored, HTTPSettings{}, false, []string{fieldHeaders, fieldBody}},
		{"http to https", "http://a.example/x", "https://a.example/x", stored, HTTPSettings{}, false, nil},
		{"other location, same URL", "https://a.example/x", "https://a.example/x", stored, HTTPSettings{}, true, []string{fieldHeaders, fieldBody}},
		{"other location, header kept by name", "https://a.example/x", "https://a.example/x", stored,
			HTTPSettings{Headers: &[]HeaderInput{keep}, Body: &body}, true, []string{fieldHeaders + "[0].value"}},
		{"other location, nothing stored", "https://a.example/x", "https://a.example/x", httpConfig{}, HTTPSettings{}, true, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			c.cfg.URL = c.to
			var verr validation.Error
			targetMovedProblems(&verr, c.from, c.cfg, &c.h, c.moved)
			var got []string
			for _, f := range verr.Fields {
				got = append(got, f.Field)
			}
			if !slices.Equal(got, c.want) {
				t.Fatalf("fields = %v, want %v", got, c.want)
			}
		})
	}
}
