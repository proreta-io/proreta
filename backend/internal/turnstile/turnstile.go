// Package turnstile checks the token of a Cloudflare Turnstile widget with Cloudflare's siteverify
// API. It sends the secret key and the token and nothing else: the address of the visitor is
// optional in that API and stays here.
package turnstile

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"github.com/proreta-io/proreta/backend/internal/safehttp"
)

const (
	siteverifyURL = "https://challenges.cloudflare.com/turnstile/v0/siteverify"
	timeout       = 5 * time.Second
	maxBodyBytes  = 16 << 10
)

// Verifier checks tokens for one widget.
type Verifier struct {
	client   *http.Client
	endpoint string
	secret   string
	hostname string
	log      *slog.Logger
}

// New returns a Verifier that calls Cloudflare through the SSRF-guarded client, without redirects.
// hostname is the host of the page with the widget; a token solved on another host is refused.
func New(secret, hostname string, blocked []netip.Prefix, log *slog.Logger) *Verifier {
	return &Verifier{
		client:   safehttp.NewClient(safehttp.Options{Timeout: timeout, BlockedPrefixes: blocked}),
		endpoint: siteverifyURL, secret: secret, hostname: hostname, log: log,
	}
}

// Verify reports whether Cloudflare accepts the token. An error means that Cloudflare gave no usable
// answer (unreachable, or it refused our secret key); it never contains the secret or the token.
func (v *Verifier) Verify(ctx context.Context, token string) (bool, error) {
	form := url.Values{"secret": {v.secret}, "response": {token}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, v.endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return false, fmt.Errorf("turnstile: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := v.client.Do(req)
	if err != nil {
		return false, fmt.Errorf("turnstile: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	var answer struct {
		Success    bool     `json:"success"`
		Hostname   string   `json:"hostname"`
		ErrorCodes []string `json:"error-codes"`
	}
	// A refusal can come with status 400 and the same JSON body, so the body decides.
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBodyBytes)).Decode(&answer); err != nil {
		return false, fmt.Errorf("turnstile: HTTP %d without a readable answer", resp.StatusCode)
	}
	if answer.Success && resp.StatusCode == http.StatusOK {
		if !strings.EqualFold(answer.Hostname, v.hostname) {
			v.log.WarnContext(ctx, "turnstile token refused: solved on another host", "hostname", answer.Hostname, "want", v.hostname)
			return false, nil
		}
		return true, nil
	}
	for _, code := range answer.ErrorCodes {
		switch code {
		case "missing-input-response", "invalid-input-response", "timeout-or-duplicate":
			return false, nil
		}
	}
	return false, fmt.Errorf("turnstile: HTTP %d, error codes %q", resp.StatusCode, answer.ErrorCodes)
}
