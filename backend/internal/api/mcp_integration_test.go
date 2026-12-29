package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/proreta-io/proreta/backend/internal/api"
	"github.com/proreta-io/proreta/backend/internal/auth"
	"github.com/proreta-io/proreta/backend/internal/platform/clock"
	"github.com/proreta-io/proreta/backend/internal/statuspages"
	"github.com/proreta-io/proreta/backend/internal/testsupport/pgtest"
)

type bearerTransport struct{ token string }

func (b bearerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+b.token)
	return http.DefaultTransport.RoundTrip(r)
}

func mcpSession(t *testing.T, base, token string) *mcp.ClientSession {
	t.Helper()
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(context.Background(), &mcp.StreamableClientTransport{
		Endpoint:             base + "/mcp",
		HTTPClient:           &http.Client{Transport: bearerTransport{token}},
		DisableStandaloneSSE: true,
		MaxRetries:           -1,
	}, nil)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

func callText(t *testing.T, cs *mcp.ClientSession, name string, args map[string]any) (string, bool) {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: protocol error %v", name, err)
	}
	var sb strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			sb.WriteString(tc.Text)
		}
	}
	return sb.String(), res.IsError
}

func TestIntegrationMCPOffByDefault(t *testing.T) {
	env := pgtest.New(t, pgtest.DBName("mcpoff"))
	c := newRegistrationServer(t, env, auth.Options{}, true, &lockedBuffer{})
	if r := c.do(http.MethodPost, "/mcp", `{}`, map[string]string{"Content-Type": "application/json"}); r.code != http.StatusNotFound {
		t.Fatalf("POST /mcp with the switch off: %d %s", r.code, r.raw)
	}
}

func TestIntegrationMCP(t *testing.T) {
	domainsHook = func(cfg *api.Config, _ *statuspages.Options) { cfg.MCPEnabled = true }
	t.Cleanup(func() { domainsHook = nil })
	env := pgtest.New(t, pgtest.DBName("mcpon"))
	c := newRegistrationServer(t, env, auth.Options{}, true, &lockedBuffer{})
	cookie, csrf, _ := c.register("mcp@example.com")
	sess := map[string]string{"Cookie": cookie["Cookie"], "X-CSRF-Token": csrf, "X-Forwarded-For": "198.51.100.51"}
	create := func(scope string) string {
		r := c.do(http.MethodPost, "/api/v1/auth/api-tokens", `{"name":"mcp","scope":"`+scope+`"}`, sess)
		tok, _ := r.body["token"].(string)
		if r.code != http.StatusCreated || tok == "" {
			t.Fatalf("create token: %d %s", r.code, r.raw)
		}
		return tok
	}
	write, read := create("write"), create("read")

	// No credential or a bad one: 401 with a plain Bearer challenge (no OAuth to discover).
	post := func(hdr map[string]string) response {
		h := map[string]string{"Content-Type": "application/json", "Accept": "application/json, text/event-stream"}
		for k, v := range hdr {
			h[k] = v
		}
		return c.do(http.MethodPost, "/mcp", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, h)
	}
	if r := post(nil); r.code != http.StatusUnauthorized || r.header.Get("WWW-Authenticate") != "Bearer" {
		t.Errorf("no token: %d %v", r.code, r.header)
	}
	if r := post(map[string]string{"Authorization": "Bearer prt_" + strings.Repeat("A", 43)}); r.code != http.StatusUnauthorized || !strings.Contains(r.header.Get("WWW-Authenticate"), "invalid_token") {
		t.Errorf("bad token: %d %v", r.code, r.header)
	}
	if r := post(map[string]string{"Cookie": sess["Cookie"]}); r.code != http.StatusUnauthorized {
		t.Errorf("a session cookie alone: %d", r.code)
	}

	if r := c.do(http.MethodPost, "/mcp", strings.Repeat(" ", 1<<20+1), map[string]string{"Authorization": "Bearer " + write, "Content-Type": "application/json", "Accept": "application/json, text/event-stream"}); r.code != http.StatusRequestEntityTooLarge {
		t.Errorf("a body over 1 MiB: %d, want 413", r.code)
	}

	// The tool list is the token's: a write token sees the allowlist, a read token only the reads.
	names := func(cs *mcp.ClientSession) []string {
		res, err := cs.ListTools(context.Background(), nil)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, tl := range res.Tools {
			out = append(out, tl.Name)
		}
		slices.Sort(out)
		return out
	}
	ws, rs := mcpSession(t, c.srv.URL, write), mcpSession(t, c.srv.URL, read)
	wn, rn := names(ws), names(rs)
	if len(wn) != 94 || !slices.Contains(wn, "createMonitor") || !slices.Contains(wn, "pauseMonitor") {
		t.Errorf("write tools = %v", wn)
	}
	if len(rn) != 35 || slices.Contains(rn, "createMonitor") {
		t.Errorf("read tools = %v", rn)
	}
	// Deleting is announced as destructive so a client asks before running it.
	if res, err := ws.ListTools(context.Background(), nil); err == nil {
		for _, tl := range res.Tools {
			destructive := tl.Annotations != nil && tl.Annotations.DestructiveHint != nil && *tl.Annotations.DestructiveHint
			if want := slices.Contains([]string{"deleteProject", "unlinkIncidentProject", "unlinkIncidentMonitor", "putPostmortem", "setIncidentTags", "updateProject"}, tl.Name); want && !destructive {
				t.Errorf("%s is not marked destructive", tl.Name)
			} else if tl.Name == "listMonitors" && destructive {
				t.Errorf("%s is marked destructive", tl.Name)
			}
		}
	}
	if _, err := rs.CallTool(context.Background(), &mcp.CallToolParams{Name: "createMonitor", Arguments: map[string]any{}}); err == nil {
		t.Error("a read token called createMonitor")
	}

	// A write token creates, reads and pauses a monitor through the tools.
	out, isErr := callText(t, ws, "createMonitor", map[string]any{"body": map[string]any{"type": "http", "name": "mcp monitor", "http": map[string]any{"url": "https://example.com/"}}})
	var m struct{ ID string }
	if err := json.Unmarshal([]byte(out), &m); isErr || err != nil || m.ID == "" {
		t.Fatalf("createMonitor: error=%v %v %s", isErr, err, out)
	}
	if out, isErr := callText(t, rs, "listMonitors", nil); isErr || !strings.Contains(out, "mcp monitor") {
		t.Errorf("listMonitors: error=%v %s", isErr, out)
	}
	if out, isErr := callText(t, rs, "getMonitor", map[string]any{"monitorId": m.ID}); isErr || !strings.Contains(out, m.ID) {
		t.Errorf("getMonitor: error=%v %s", isErr, out)
	}
	if out, isErr := callText(t, ws, "pauseMonitor", map[string]any{"monitorId": m.ID}); isErr || !strings.Contains(out, `"paused":true`) {
		t.Errorf("pauseMonitor: error=%v %s", isErr, out)
	}

	// Editing merges: the name changes, the type and URL stay; a read token has no such tool.
	if out, isErr := callText(t, ws, "updateMonitor", map[string]any{"monitorId": m.ID, "body": map[string]any{"name": "renamed by agent"}}); isErr || !strings.Contains(out, "renamed by agent") || !strings.Contains(out, "https://example.com/") {
		t.Errorf("updateMonitor: error=%v %s", isErr, out)
	}
	if slices.Contains(rn, "updateMonitor") || slices.Contains(rn, "deleteMonitor") {
		t.Error("a read token sees a monitor write tool")
	}
	// Deleting is soft: the monitor is gone for the API afterwards.
	out, _ = callText(t, ws, "createMonitor", map[string]any{"body": map[string]any{"type": "http", "name": "to delete", "http": map[string]any{"url": "https://example.org/"}}})
	var del struct{ ID string }
	if err := json.Unmarshal([]byte(out), &del); err != nil || del.ID == "" {
		t.Fatalf("createMonitor for delete: %v %s", err, out)
	}
	if out, isErr := callText(t, ws, "deleteMonitor", map[string]any{"monitorId": del.ID}); isErr {
		t.Errorf("deleteMonitor: %s", out)
	}
	if out, isErr := callText(t, ws, "getMonitor", map[string]any{"monitorId": del.ID}); !isErr || !strings.Contains(out, "404") {
		t.Errorf("getMonitor after delete: error=%v %s", isErr, out)
	}

	// Incidents and security findings: opened, worked and read through the tools; the governance
	// steps are not tools at all.
	var proj struct{ ID string }
	if out, isErr := callText(t, ws, "getMonitor", map[string]any{"monitorId": m.ID}); isErr {
		t.Fatalf("getMonitor: %s", out)
	} else {
		var mon struct {
			ProjectID string `json:"projectId"`
		}
		_ = json.Unmarshal([]byte(out), &mon)
		proj.ID = mon.ProjectID
	}
	out, isErr = callText(t, ws, "createIncident", map[string]any{"projectId": proj.ID, "body": map[string]any{"title": "db latency", "severity": "sev2"}})
	var inc struct {
		ID      string
		Version int
	}
	if err := json.Unmarshal([]byte(out), &inc); isErr || err != nil || inc.ID == "" {
		t.Fatalf("createIncident: error=%v %v %s", isErr, err, out)
	}
	if out, isErr := callText(t, ws, "acknowledgeIncident", map[string]any{"incidentId": inc.ID}); isErr || !strings.Contains(out, `"acknowledgedAt":"`) {
		t.Errorf("acknowledgeIncident: error=%v %s", isErr, out)
	}
	if out, isErr := callText(t, ws, "postIncidentEvent", map[string]any{"incidentId": inc.ID, "body": map[string]any{"body": "rolled back"}}); isErr {
		t.Errorf("postIncidentEvent: %s", out)
	}
	if out, isErr := callText(t, ws, "setIncidentStatus", map[string]any{"incidentId": inc.ID, "body": map[string]any{"status": "mitigated"}}); isErr || !strings.Contains(out, "mitigated") {
		t.Errorf("setIncidentStatus: error=%v %s", isErr, out)
	}
	if out, isErr := callText(t, rs, "listIncidents", nil); isErr || !strings.Contains(out, "db latency") {
		t.Errorf("listIncidents: error=%v %s", isErr, out)
	}
	if out, isErr := callText(t, rs, "listIncidentEvents", map[string]any{"incidentId": inc.ID}); isErr || !strings.Contains(out, "rolled back") {
		t.Errorf("listIncidentEvents: error=%v %s", isErr, out)
	}
	out, isErr = callText(t, ws, "createSecurityFinding", map[string]any{"body": map[string]any{"title": "weak TLS on api", "severity": "high"}})
	var fnd struct{ ID string }
	if err := json.Unmarshal([]byte(out), &fnd); isErr || err != nil || fnd.ID == "" {
		t.Fatalf("createSecurityFinding: error=%v %v %s", isErr, err, out)
	}
	if out, isErr := callText(t, rs, "listSecurityFindings", nil); isErr || !strings.Contains(out, "weak TLS on api") {
		t.Errorf("listSecurityFindings: error=%v %s", isErr, out)
	}
	if out, isErr := callText(t, rs, "getSecurityFinding", map[string]any{"findingId": fnd.ID}); isErr || !strings.Contains(out, fnd.ID) {
		t.Errorf("getSecurityFinding: error=%v %s", isErr, out)
	}
	// Projects: created, renamed and deleted through the tools; who is in them is not a tool.
	out, isErr = callText(t, ws, "createProject", map[string]any{"body": map[string]any{"name": "Platform"}})
	var pr struct{ ID string }
	if err := json.Unmarshal([]byte(out), &pr); isErr || err != nil || pr.ID == "" {
		t.Fatalf("createProject: error=%v %v %s", isErr, err, out)
	}
	if out, isErr := callText(t, ws, "updateProject", map[string]any{"projectId": pr.ID, "body": map[string]any{"name": "Platform team"}}); isErr || !strings.Contains(out, "Platform team") {
		t.Errorf("updateProject: error=%v %s", isErr, out)
	}
	if out, isErr := callText(t, rs, "listProjectMembers", map[string]any{"projectId": pr.ID}); isErr {
		t.Errorf("listProjectMembers: %s", out)
	}
	if out, isErr := callText(t, ws, "deleteProject", map[string]any{"projectId": pr.ID}); isErr {
		t.Errorf("deleteProject: %s", out)
	}
	// What shows or takes a secret, or runs the platform, is no tool at all.
	for _, name := range []string{
		"createChannel", "updateChannel", "deleteChannel", "testChannel", "getChannel",
		"createInvitation", "lookupInvitation", "acceptInvitation", "leaveOrganization", "deleteOrganization",
		"createAuthDomain", "updateAuthDomain", "deleteAuthDomain", "listAuthDomains",
		"setStatusPagePassword", "clearStatusPagePassword", "addStatusPageDomain", "verifyStatusPageDomain", "listStatusPageDomains",
		"createSpecula", "revokeSpecula", "regenerateHeartbeatToken", "pingHeartbeat",
		"createAPIToken", "revokeAPIToken", "changePassword", "getAccountDeletion", "deleteAccount", "adminGetStats",
		"setIncidentTemplate", "setPostmortemTemplate", "setFindingTemplate", "setIncidentReopenWindow",
	} {
		if slices.Contains(wn, name) {
			t.Errorf("%s is a tool: it shows or takes a secret, or changes how the platform works", name)
		}
	}
	// The human steps of incidents and the member operations are tools now (the owner asked for them).
	for _, name := range []string{"requestIncidentApproval", "decideIncidentApproval", "grantIncidentAccess", "redactIncidentEvent", "publishIncident", "archiveIncident", "setPostmortemStatus", "setMemberIncidentAccess", "putProjectMember", "listMembers", "updateStatusPage", "deleteIncident", "moveIncident", "moveSecurityFinding"} {
		if !slices.Contains(wn, name) {
			t.Errorf("%s is not a tool", name)
		}
	}
	if !slices.Contains(rn, "listMembers") || slices.Contains(rn, "removeMember") {
		t.Error("a read token must list members but not remove one")
	}

	// Errors of the REST API come back as tool errors; a path argument cannot leave its segment.
	for name, args := range map[string]map[string]any{
		"getMonitor":    {},                                                   // missing id
		"getMonitor ":   {"monitorId": "../../auth/me"},                       // traversal attempt
		"createMonitor": {"body": map[string]any{"type": "http", "name": ""}}, // validation
	} {
		if _, isErr := callText(t, ws, strings.TrimSpace(name), args); !isErr {
			t.Errorf("%s %v: want a tool error", name, args)
		}
	}
	if _, isErr := callText(t, ws, "getMonitor", map[string]any{"monitorId": m.ID, "extra": 1}); !isErr {
		t.Error("an unknown argument was accepted")
	}
}

// A rate-limited token is answered 429 with Retry-After (not 401, which a client reads as a dead
// token), and a tool call counts once: the in-process REST request is not counted again.
func TestIntegrationMCPRateLimit(t *testing.T) {
	domainsHook = func(cfg *api.Config, _ *statuspages.Options) { cfg.MCPEnabled = true }
	t.Cleanup(func() { domainsHook = nil })
	env := pgtest.New(t, pgtest.DBName("mcprate"))
	logs := &lockedBuffer{}
	c := newRegistrationServer(t, env, auth.Options{APITokenLimiter: auth.NewLimiter(5, time.Minute, 100, clock.System{})}, true, logs)
	cookie, csrf, _ := c.register("mcprate@example.com")
	r := c.do(http.MethodPost, "/api/v1/auth/api-tokens", `{"name":"rate","scope":"read"}`,
		map[string]string{"Cookie": cookie["Cookie"], "X-CSRF-Token": csrf, "X-Forwarded-For": "198.51.100.52"})
	tok, _ := r.body["token"].(string)
	if r.code != http.StatusCreated || tok == "" {
		t.Fatalf("create token: %d %s", r.code, r.raw)
	}
	post := func(body string) response {
		return c.do(http.MethodPost, "/mcp", body, map[string]string{
			"Authorization": "Bearer " + tok, "Content-Type": "application/json", "Accept": "application/json, text/event-stream"})
	}
	const call = `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"listMonitors","arguments":{}}}`
	// A batch is refused: it would run many calls under one count.
	if r := post(`[` + call + `,` + call + `]`); r.code != http.StatusBadRequest {
		t.Fatalf("batch: %d %s, want 400", r.code, r.raw)
	}
	// The refused batch and four tool calls fit the limit of 5; were each call counted twice, the third would be refused.
	for i := range 4 {
		if r := post(call); r.code != http.StatusOK || strings.Contains(r.raw, `"isError":true`) {
			t.Fatalf("call %d: %d %s", i+1, r.code, r.raw)
		}
	}
	if r := post(call); r.code != http.StatusTooManyRequests || r.header.Get("Retry-After") == "" {
		t.Fatalf("sixth request: %d %v %s, want 429 with Retry-After", r.code, r.header, r.raw)
	}
	// The outer /mcp request is in the access log with its status.
	if !strings.Contains(logs.String(), `"http request"`) || !strings.Contains(logs.String(), `"status":429`) {
		t.Errorf("no access-log line with status 429 for /mcp")
	}
}
