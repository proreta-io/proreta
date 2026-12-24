package checks

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestProbeContent(t *testing.T) {
	const secret = "answer-text-5f1c"
	big := strings.Repeat("a", MaxContentBytes)
	var zipped bytes.Buffer
	zw := gzip.NewWriter(&zipped)
	_, _ = zw.Write([]byte("status ok"))
	_ = zw.Close()
	bodies := map[string]string{
		"/text":      "status ok " + secret,
		"/empty":     "",
		"/exact":     big[:MaxContentBytes-2] + "ok",
		"/late":      big + "ok",
		"/early":     "ok" + big,
		"/binary":    "\xff\xfe" + secret,
		"/nul":       "a\x00b",
		"/json":      " \n{ \"status\" : \"ok\", \"n\": 1.50, \"up\": true, \"none\": null, \"e\": \"a\\u0062c\",\n \"checks\": [ {\"name\": \"db\"}, [7] ], \"secret\": \"" + secret + "\" }\n",
		"/html":      "<html>" + secret + "</html>",
		"/scalar":    `"ok"`,
		"/largejson": `{"status":"ok","pad":"` + big + `"}`,
	}
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/gzip":
			w.Header().Set("Content-Encoding", "gzip")
			_, _ = w.Write(zipped.Bytes())
		case "/moved":
			http.Redirect(w, r, "https://other.test/text", http.StatusFound)
		case "/cut":
			w.Header().Set("Content-Length", "100")
			_, _ = w.Write([]byte("status ok " + secret))
		case "/fail":
			w.WriteHeader(http.StatusBadGateway)
			_, _ = w.Write([]byte("status ok"))
		case "/encoding":
			_, _ = w.Write([]byte(r.Header.Get("Accept-Encoding")))
		default:
			_, _ = w.Write([]byte(bodies[r.URL.Path]))
		}
	})
	s, other := newTLSServer(t, "site.test", time.Now().Add(time.Hour), h), newTLSServer(t, "other.test", time.Now().Add(time.Hour), h)
	p := NewHTTPSProber(routingClient(t, map[string]*tlsServer{"site.test": s, "other.test": other}))

	has := func(v string) Content { return Content{Mode: ContentContains, Value: v} }
	hasNot := func(v string) Content { return Content{Mode: ContentNotContains, Value: v} }
	field := func(f, v string) Content { return Content{Mode: ContentJSONField, Field: f, Value: v} }
	cases := []struct {
		path string
		c    Content
		kind string // empty = the check passes
	}{
		{"/text", has("status ok"), ""},
		{"/text", has("Status OK"), KindUnexpectedContent},
		{"/text", hasNot("error"), ""},
		{"/text", hasNot("status"), KindUnexpectedContent},
		{"/empty", has("ok"), KindUnexpectedContent},
		{"/empty", hasNot("ok"), ""},
		{"/moved", has("status ok"), ""},
		{"/fail", has("status ok"), KindUnexpectedStatus},
		{"/encoding", has("identity"), ""},

		// The limit: a text in the part that was read decides, anything else is not proven.
		{"/exact", has("ok"), ""},
		{"/exact", hasNot("error"), ""},
		{"/early", has("ok"), ""},
		{"/early", hasNot("ok"), KindUnexpectedContent},
		{"/late", has("ok"), KindContentTooLarge},
		{"/late", hasNot("ok"), KindContentTooLarge},
		{"/largejson", field("status", "ok"), KindContentTooLarge},

		// Bytes that are not text never pass a "not contains".
		{"/gzip", has("status ok"), KindUnreadableContent},
		{"/gzip", hasNot("error"), KindUnreadableContent},
		{"/binary", hasNot("error"), KindUnreadableContent},
		{"/nul", hasNot("error"), KindUnreadableContent},
		{"/cut", has("status ok"), KindUnreadableContent},
		{"/cut", hasNot("error"), KindUnreadableContent},

		{"/json", field("status", "ok"), ""},
		{"/json", field("status", "down"), KindUnexpectedContent},
		{"/json", field("n", "1.50"), ""},
		{"/json", field("up", "true"), ""},
		{"/json", field("none", "null"), ""},
		{"/json", field("e", "abc"), ""},
		{"/json", field("checks.0.name", "db"), ""},
		{"/json", field("checks.1.0", "7"), ""},
		{"/json", field("missing", "ok"), KindUnexpectedContent},
		{"/json", field("status.deeper", "ok"), KindUnexpectedContent},
		{"/json", field("checks.2.name", "db"), KindUnexpectedContent},
		{"/json", field("checks.-1", "db"), KindUnexpectedContent},
		{"/json", field("checks", "db"), KindUnexpectedContent},
		{"/scalar", field("status", "ok"), KindUnexpectedContent},
		{"/html", field("status", "ok"), KindUnreadableContent},
		{"/empty", field("status", "ok"), KindUnreadableContent},

		{"/text", Content{Mode: "newer", Value: "status ok"}, KindOther},
	}
	for _, tc := range cases {
		t.Run(fmt.Sprintf("%s %s %s %s", tc.path, tc.c.Mode, tc.c.Field, tc.c.Value), func(t *testing.T) {
			r := p.Probe(context.Background(), Request{URL: "https://site.test" + tc.path, Content: &tc.c})
			if r.OK != (tc.kind == "") || r.ErrorKind != tc.kind || r.StatusCode == 0 {
				t.Errorf("got %+v, want kind %q", r, tc.kind)
			}
			out, err := json.Marshal(r)
			if err != nil {
				t.Fatal(err)
			}
			if s := string(out) + fmt.Sprintf("%+v", r); strings.Contains(s, secret) {
				t.Errorf("the result carries the answer: %s", s)
			}
		})
	}
}

// Headers in time and a body that is late: the check ends at its own timeout and is not a pass.
func TestProbeContentSlowBody(t *testing.T) {
	s := newTLSServer(t, "slow.test", time.Now().Add(time.Hour), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("status "))
		w.(http.Flusher).Flush()
		select {
		case <-time.After(3 * time.Second):
		case <-r.Context().Done():
		}
	}))
	p := NewHTTPSProber(routingClient(t, map[string]*tlsServer{"slow.test": s}))
	start := time.Now()
	r := p.Probe(context.Background(), Request{URL: "https://slow.test/", Timeout: 300 * time.Millisecond, Content: &Content{Mode: ContentNotContains, Value: "error"}})
	if r.OK || r.ErrorKind != KindTimeout || r.Cancelled || time.Since(start) > 2*time.Second {
		t.Fatalf("got %+v after %v", r, time.Since(start))
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type readerFunc func([]byte) (int, error)

func (f readerFunc) Read(b []byte) (int, error) { return f(b) }

// A server that sees the check hang up can still end its answer cleanly, so the cut body reads as a
// complete one. The check timed out all the same.
func TestProbeContentCleanEndAfterTimeout(t *testing.T) {
	p := NewHTTPSProber(&http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		body := readerFunc(func([]byte) (int, error) {
			<-r.Context().Done()
			return 0, io.EOF
		})
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(body), Request: r}, nil
	})})
	r := p.Probe(context.Background(), Request{URL: "https://slow.test/", Timeout: 20 * time.Millisecond, Content: &Content{Mode: ContentNotContains, Value: "error"}})
	if r.OK || r.ErrorKind != KindTimeout {
		t.Fatalf("got %+v", r)
	}
}
