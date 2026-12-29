package api_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/proreta-io/proreta/backend/internal/api/gen"
	"github.com/proreta-io/proreta/backend/internal/auth"
	"github.com/proreta-io/proreta/backend/internal/authz"
	"github.com/proreta-io/proreta/backend/internal/platform/clock"
	"github.com/proreta-io/proreta/backend/internal/testsupport/pgtest"
)

// membersOpts gives the member tests generous per-IP limits; TestIntegrationInvitationRateLimit
// checks the invitation limit on its own.
func membersOpts() auth.Options {
	fake := clock.System{}
	return auth.Options{
		IPLimiter:     auth.NewLimiter(1000, time.Minute, 1000, fake),
		InviteLimiter: auth.NewLimiter(1000, time.Minute, 1000, fake),
	}
}

// adminSession logs the platform admin (owner of the default tenant) in.
func adminSession(c *client) map[string]string {
	cookie, csrf := c.login()
	return withCSRF(cookie, csrf)
}

// invite creates an invitation and returns its token and id.
func invite(t *testing.T, c *client, hdr map[string]string, role string) (string, string) {
	t.Helper()
	r := c.do(http.MethodPost, "/api/v1/invitations", `{"role":"`+role+`","label":"for a test"}`, hdr)
	if r.code != http.StatusCreated {
		t.Fatalf("invite %s: %d %s", role, r.code, r.raw)
	}
	link, _ := r.body["inviteUrl"].(string)
	_, token, ok := strings.Cut(link, "#")
	if !ok || !strings.HasPrefix(link, heartbeatPublicURL+"/invite#") || len(token) != 43 {
		t.Fatalf("invite link %q", link)
	}
	inv, _ := r.body["invitation"].(map[string]any)
	return token, inv["id"].(string)
}

// joinByRegister registers a new user through an invitation and returns its session headers.
func joinByRegister(t *testing.T, c *client, token, email string) (map[string]string, response) {
	t.Helper()
	b, _ := json.Marshal(map[string]string{"email": email, "password": ownerPassword, "inviteToken": token})
	r := c.do(http.MethodPost, "/api/v1/auth/register", string(b), map[string]string{"X-Forwarded-For": "198.51.100.21"})
	if r.code != http.StatusCreated {
		t.Fatalf("register %s with invitation: %d %s", email, r.code, r.raw)
	}
	cookie, csrf := session(t, r)
	return withCSRF(cookie, csrf), r
}

func meOf(t *testing.T, c *client, hdr map[string]string) response {
	t.Helper()
	return c.do(http.MethodGet, "/api/v1/auth/me", "", hdr)
}

func userIDOf(t *testing.T, c *client, hdr map[string]string) string {
	t.Helper()
	me := meOf(t, c, hdr)
	u, _ := me.body["user"].(map[string]any)
	id, _ := u["id"].(string)
	if id == "" {
		t.Fatalf("me: %d %s", me.code, me.raw)
	}
	return id
}

// roleCalls has the expected minimum role and a well-formed request for every operation that needs a session and is not a
// platform admin operation: the request validator runs before the role check, so a malformed
// request would be answered 400 before the role is looked at. Ids are random, so allowed calls
// end in 404 (or 409/422) without touching the members of the test.
var roleCalls = map[string]struct {
	min                authz.Role
	method, path, body string
}{
	"listOrganizations":  {authz.Viewer, http.MethodGet, "/api/v1/auth/organizations", ""},
	"switchOrganization": {authz.Viewer, http.MethodPost, "/api/v1/auth/switch-organization", `{"organizationId":"0192b9c4-7c5e-7000-8000-0000000000ff"}`},
	"changePassword":     {authz.Viewer, http.MethodPost, "/api/v1/auth/password", `{"currentPassword":"not the password","newPassword":"a role matrix passphrase"}`},
	"getAccountDeletion": {authz.Viewer, http.MethodGet, "/api/v1/auth/account-deletion", ""},
	"deleteAccount":      {authz.Viewer, http.MethodPost, "/api/v1/auth/account-deletion", `{"currentPassword":"not the password","organizationIds":[]}`},
	"getMe":              {authz.Viewer, http.MethodGet, "/api/v1/auth/me", ""},
	"listAPITokens":      {authz.Viewer, http.MethodGet, "/api/v1/auth/api-tokens", ""},
	"createAPIToken":     {authz.Viewer, http.MethodPost, "/api/v1/auth/api-tokens", `{"name":"role matrix","scope":"read","expiresInDays":1}`},
	"revokeAPIToken":     {authz.Viewer, http.MethodDelete, "/api/v1/auth/api-tokens/0192b9c4-7c5e-7000-8000-0000000000ff", ""},
	// Any role; without a bot in this server the codes end in 409.
	"getTelegramAccount":        {authz.Viewer, http.MethodGet, "/api/v1/telegram/account", ""},
	"unlinkTelegramAccount":     {authz.Viewer, http.MethodDelete, "/api/v1/telegram/account", ""},
	"createTelegramAccountCode": {authz.Viewer, http.MethodPost, "/api/v1/telegram/account/codes", ""},
	"createTelegramGroupCode":   {authz.Maintainer, http.MethodPost, "/api/v1/telegram/group-codes", `{}`},
	"getPermissions":            {authz.Viewer, http.MethodGet, "/api/v1/permissions", ""},
	// Any role; without email in this server it ends in 404.
	"resendEmailVerification": {authz.Viewer, http.MethodPost, "/api/v1/auth/resend-verification", ""},
	// Status page: settings readable by everyone, changes for maintainers and owners.
	"listStatusPages":            {authz.Viewer, http.MethodGet, "/api/v1/status-pages", ""},
	"createStatusPage":           {authz.Maintainer, http.MethodPost, "/api/v1/status-pages", `{"slug":"role-matrix","title":"Role matrix"}`},
	"getStatusPage":              {authz.Viewer, http.MethodGet, "/api/v1/status-pages/{id}", ""},
	"updateStatusPage":           {authz.Maintainer, http.MethodPatch, "/api/v1/status-pages/{id}", `{"title":"x"}`},
	"deleteStatusPage":           {authz.Maintainer, http.MethodDelete, "/api/v1/status-pages/{id}", ""},
	"setStatusPagePassword":      {authz.Maintainer, http.MethodPut, "/api/v1/status-pages/{id}/password", `{"password":"twelve chars long"}`},
	"clearStatusPagePassword":    {authz.Maintainer, http.MethodDelete, "/api/v1/status-pages/{id}/password", ""},
	"listStatusPageComponents":   {authz.Maintainer, http.MethodGet, "/api/v1/status-pages/{id}/components", ""},
	"putStatusPageComponents":    {authz.Maintainer, http.MethodPut, "/api/v1/status-pages/{id}/components", `{"items":[]}`},
	"previewStatusPage":          {authz.Maintainer, http.MethodGet, "/api/v1/status-pages/{id}/preview", ""},
	"listStatusPageDomains":      {authz.Viewer, http.MethodGet, "/api/v1/status-pages/{id}/domains", ""},
	"addStatusPageDomain":        {authz.Maintainer, http.MethodPost, "/api/v1/status-pages/{id}/domains", `{"host":"status.example.com"}`},
	"verifyStatusPageDomain":     {authz.Maintainer, http.MethodPost, "/api/v1/status-pages/{id}/domains/{domainId}/verify", ""},
	"setPrimaryStatusPageDomain": {authz.Maintainer, http.MethodPatch, "/api/v1/status-pages/{id}/domains/{domainId}", `{"primary":true}`},
	"removeStatusPageDomain":     {authz.Maintainer, http.MethodDelete, "/api/v1/status-pages/{id}/domains/{domainId}", ""},
	"listMonitors":               {authz.Viewer, http.MethodGet, "/api/v1/monitors", ""},
	"createMonitor":              {authz.Member, http.MethodPost, "/api/v1/monitors", `{"type":"http","name":"role matrix","http":{"url":"https://example.com/role"}}`},
	"getMonitor":                 {authz.Viewer, http.MethodGet, "/api/v1/monitors/{id}", ""},
	"updateMonitor":              {authz.Member, http.MethodPatch, "/api/v1/monitors/{id}", `{"name":"x"}`},
	"deleteMonitor":              {authz.Member, http.MethodDelete, "/api/v1/monitors/{id}", ""},
	"pauseMonitor":               {authz.Member, http.MethodPost, "/api/v1/monitors/{id}/pause", ""},
	"resumeMonitor":              {authz.Member, http.MethodPost, "/api/v1/monitors/{id}/resume", ""},
	"regenerateHeartbeatToken":   {authz.Member, http.MethodPost, "/api/v1/monitors/{id}/heartbeat-token", ""},
	"getMonitorStats":            {authz.Viewer, http.MethodGet, "/api/v1/monitors/{id}/stats", ""},
	"listMonitorChecks":          {authz.Viewer, http.MethodGet, "/api/v1/monitors/{id}/checks", ""},
	"listMonitorGaps":            {authz.Viewer, http.MethodGet, "/api/v1/monitors/{id}/gaps", ""},
	"listMonitorIncidents":       {authz.Viewer, http.MethodGet, "/api/v1/monitors/{id}/incidents", ""},
	"getUsage":                   {authz.Maintainer, http.MethodGet, "/api/v1/usage", ""},
	"listChannels":               {authz.Viewer, http.MethodGet, "/api/v1/channels", ""},
	"createChannel":              {authz.Maintainer, http.MethodPost, "/api/v1/channels", `{"name":"role","webhookUrl":"https://hooks.slack.com/services/T000/B000/xyz"}`},
	"getChannel":                 {authz.Viewer, http.MethodGet, "/api/v1/channels/{id}", ""},
	"updateChannel":              {authz.Maintainer, http.MethodPatch, "/api/v1/channels/{id}", `{"name":"x"}`},
	"deleteChannel":              {authz.Maintainer, http.MethodDelete, "/api/v1/channels/{id}", ""},
	"testChannel":                {authz.Maintainer, http.MethodPost, "/api/v1/channels/{id}/test", ""},
	"previewChannelTemplate":     {authz.Maintainer, http.MethodPost, "/api/v1/channels/preview-template", `{"contentType":"text","bodyTemplate":"{{event}}"}`},
	"listSpecula":                {authz.Viewer, http.MethodGet, "/api/v1/specula", ""},
	"createSpecula":              {authz.Maintainer, http.MethodPost, "/api/v1/specula", `{"name":"role matrix"}`},
	"getSpecula":                 {authz.Viewer, http.MethodGet, "/api/v1/specula/{id}", ""},
	"getSpeculaSlotLosses":       {authz.Viewer, http.MethodGet, "/api/v1/specula/{id}/slot-losses", ""},
	"updateSpecula":              {authz.Maintainer, http.MethodPatch, "/api/v1/specula/{id}", `{"name":"x"}`},
	"revokeSpecula":              {authz.Maintainer, http.MethodDelete, "/api/v1/specula/{id}", ""},
	"listOnCallSchedules":        {authz.Viewer, http.MethodGet, "/api/v1/on-call/schedules", ""},
	"listOnCallContacts":         {authz.Viewer, http.MethodGet, "/api/v1/on-call/contacts", ""},
	"createOnCallSchedule":       {authz.Maintainer, http.MethodPost, "/api/v1/on-call/schedules", `{"name":"role matrix","rotation":{"timeZone":"UTC","shifts":[{"name":"All","start":"09:00","end":"09:00","days":[1],"userIds":["0192b9c4-7c5e-7000-8000-0000000000ad"],"turnDays":7,"firstDay":"2026-01-05"}]}}`},
	"getOnCallSchedule":          {authz.Viewer, http.MethodGet, "/api/v1/on-call/schedules/{id}", ""},
	"updateOnCallSchedule":       {authz.Maintainer, http.MethodPatch, "/api/v1/on-call/schedules/{id}", `{"name":"x"}`},
	"deleteOnCallSchedule":       {authz.Maintainer, http.MethodDelete, "/api/v1/on-call/schedules/{id}", ""},
	"createOnCallOverride":       {authz.Maintainer, http.MethodPost, "/api/v1/on-call/schedules/{id}/overrides", `{"userId":"0192b9c4-7c5e-7000-8000-0000000000ad","startsAt":"2026-01-05T00:00:00Z","endsAt":"2026-01-06T00:00:00Z"}`},
	"deleteOnCallOverride":       {authz.Maintainer, http.MethodDelete, "/api/v1/on-call/schedules/{id}/overrides/{domainId}", ""},
	"getProjectOnCall":           {authz.Viewer, http.MethodGet, "/api/v1/projects/{id}/on-call", ""},
	"setProjectOnCall":           {authz.Maintainer, http.MethodPut, "/api/v1/projects/{id}/on-call", `{"scheduleId":null}`},
	"listMembers":                {authz.Viewer, http.MethodGet, "/api/v1/members", ""},
	"updateMember":               {authz.Maintainer, http.MethodPatch, "/api/v1/members/{id}", `{"role":"viewer"}`},
	"setMemberIncidentAccess":    {authz.Maintainer, http.MethodPut, "/api/v1/members/{id}/incident-access", `{"incidentAccess":"read"}`},
	"setMemberSecurityAccess":    {authz.Maintainer, http.MethodPut, "/api/v1/members/{id}/security-access", `{"securityAccess":"read"}`},
	"removeMember":               {authz.Maintainer, http.MethodDelete, "/api/v1/members/{id}", ""},
	"listInvitations":            {authz.Maintainer, http.MethodGet, "/api/v1/invitations", ""},
	"createInvitation":           {authz.Maintainer, http.MethodPost, "/api/v1/invitations", `{"role":"viewer"}`},
	"revokeInvitation":           {authz.Maintainer, http.MethodPost, "/api/v1/invitations/{id}/revoke", ""},
	"acceptInvitation":           {authz.Viewer, http.MethodPost, "/api/v1/invitations/accept", `{"token":"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"}`},
	"deleteOrganization":         {authz.Owner, http.MethodDelete, "/api/v1/organization", ""},
	"listProjects":               {authz.Viewer, http.MethodGet, "/api/v1/projects", ""},
	"createProject":              {authz.Maintainer, http.MethodPost, "/api/v1/projects", `{"name":"role matrix"}`},
	"getProject":                 {authz.Viewer, http.MethodGet, "/api/v1/projects/{id}", ""},
	"updateProject":              {authz.Maintainer, http.MethodPatch, "/api/v1/projects/{id}", `{"name":"x"}`},
	"deleteProject":              {authz.Owner, http.MethodDelete, "/api/v1/projects/{id}", ""},
	"listProjectMembers":         {authz.Viewer, http.MethodGet, "/api/v1/projects/{id}/members", ""},
	"putProjectMember":           {authz.Maintainer, http.MethodPut, "/api/v1/projects/{id}/members/{id}", `{"role":"viewer"}`},
	"removeProjectMember":        {authz.Maintainer, http.MethodDelete, "/api/v1/projects/{id}/members/{id}", ""},
	// Incident management: the ids do not exist, so allowed roles get 404 or 422.
	"listIncidents":              {authz.Viewer, http.MethodGet, "/api/v1/incidents", ""},
	"listProjectIncidents":       {authz.Viewer, http.MethodGet, "/api/v1/projects/{id}/incidents", ""},
	"createIncident":             {authz.Member, http.MethodPost, "/api/v1/projects/{id}/incidents", `{"title":"x","severity":"sev2"}`},
	"createOrganizationIncident": {authz.Member, http.MethodPost, "/api/v1/incidents", `{"title":"x","severity":"sev2"}`},
	"getIncident":                {authz.Viewer, http.MethodGet, "/api/v1/incidents/{id}", ""},
	"updateIncident":             {authz.Member, http.MethodPatch, "/api/v1/incidents/{id}", `{"version":1}`},
	"listIncidentEvents":         {authz.Viewer, http.MethodGet, "/api/v1/incidents/{id}/events", ""},
	"postIncidentEvent":          {authz.Member, http.MethodPost, "/api/v1/incidents/{id}/events", `{"body":"x"}`},
	"redactIncidentEvent":        {authz.Maintainer, http.MethodPost, "/api/v1/incidents/{id}/events/{domainId}/redact", `{"reason":"x"}`},
	"setIncidentStatus":          {authz.Member, http.MethodPost, "/api/v1/incidents/{id}/status", `{"status":"identified"}`},
	"acknowledgeIncident":        {authz.Member, http.MethodPost, "/api/v1/incidents/{id}/acknowledge", ""},
	"setIncidentCommander":       {authz.Member, http.MethodPut, "/api/v1/incidents/{id}/commander", `{"userId":null}`},
	"archiveIncident":            {authz.Member, http.MethodPut, "/api/v1/incidents/{id}/archive", ``},
	"unarchiveIncident":          {authz.Member, http.MethodDelete, "/api/v1/incidents/{id}/archive", ``},
	"archiveResolvedIncidents":   {authz.Member, http.MethodPost, "/api/v1/incident-archive", `{}`},
	"deleteIncident":             {authz.Maintainer, http.MethodDelete, "/api/v1/incidents/{id}", ``},
	"deleteArchivedIncidents":    {authz.Maintainer, http.MethodPost, "/api/v1/incident-archive/purge", `{}`},
	"linkIncidentMonitor":        {authz.Member, http.MethodPut, "/api/v1/incidents/{id}/monitors/{domainId}", ""},
	"unlinkIncidentMonitor":      {authz.Member, http.MethodDelete, "/api/v1/incidents/{id}/monitors/{domainId}", ""},
	"requestIncidentApproval":    {authz.Member, http.MethodPost, "/api/v1/incidents/{id}/approvals", `{"kind":"incident"}`},
	"moveIncident":               {authz.Maintainer, http.MethodPost, "/api/v1/incidents/{id}/move", `{"projectId":"01920000-0000-7000-8000-0000000000ff","version":1}`},
	"mergeIncident":              {authz.Maintainer, http.MethodPost, "/api/v1/incidents/{id}/merge", `{"intoId":"01920000-0000-7000-8000-0000000000ff"}`},
	"decideIncidentApproval":     {authz.Maintainer, http.MethodPost, "/api/v1/incidents/{id}/approvals/{domainId}/decision", `{"decision":"approved"}`},
	"getIncidentTemplate":        {authz.Viewer, http.MethodGet, "/api/v1/incident-template", ""},
	"getIncidentReopenWindow":    {authz.Viewer, http.MethodGet, "/api/v1/incident-reopen-window", ""},
	"setIncidentReopenWindow":    {authz.Maintainer, http.MethodPut, "/api/v1/incident-reopen-window", `{"minutes":15}`},
	"getFindingTemplate":         {authz.Maintainer, http.MethodGet, "/api/v1/finding-template", ""},
	"setFindingTemplate":         {authz.Maintainer, http.MethodPut, "/api/v1/finding-template", `{"bodyMd":"# Mine"}`},
	"setIncidentTemplate":        {authz.Maintainer, http.MethodPut, "/api/v1/incident-template", `{"bodyMd":"# Mine"}`},
	"setPostmortemTemplate":      {authz.Maintainer, http.MethodPut, "/api/v1/postmortem-template", `{"bodyMd":"# Mine"}`},
	"linkIncidentProject":        {authz.Member, http.MethodPut, "/api/v1/incidents/{id}/projects/{domainId}", ""},
	"unlinkIncidentProject":      {authz.Member, http.MethodDelete, "/api/v1/incidents/{id}/projects/{domainId}", ""},
	"publishIncident":            {authz.Maintainer, http.MethodPut, "/api/v1/incidents/{id}/status-pages/{domainId}", ""},
	"unpublishIncident":          {authz.Maintainer, http.MethodDelete, "/api/v1/incidents/{id}/status-pages/{domainId}", ""},
	"setIncidentTags":            {authz.Member, http.MethodPut, "/api/v1/incidents/{id}/tags", `{"tags":[]}`},
	"listIncidentFollowups":      {authz.Viewer, http.MethodGet, "/api/v1/incidents/{id}/followups", ""},
	"createIncidentFollowup":     {authz.Member, http.MethodPost, "/api/v1/incidents/{id}/followups", `{"title":"x"}`},
	"updateIncidentFollowup":     {authz.Member, http.MethodPatch, "/api/v1/incidents/{id}/followups/{domainId}", `{"title":"x"}`},
	"deleteIncidentFollowup":     {authz.Member, http.MethodDelete, "/api/v1/incidents/{id}/followups/{domainId}", ``},
	"getPostmortem":              {authz.Viewer, http.MethodGet, "/api/v1/incidents/{id}/postmortem", ""},
	"putPostmortem":              {authz.Member, http.MethodPut, "/api/v1/incidents/{id}/postmortem", `{"bodyMd":"x"}`},
	"setPostmortemStatus":        {authz.Member, http.MethodPost, "/api/v1/incidents/{id}/postmortem/status", `{"status":"in_review","version":1}`},
	"getPostmortemTemplate":      {authz.Viewer, http.MethodGet, "/api/v1/postmortem-template", ""},
	"listIncidentDeadlines":      {authz.Viewer, http.MethodGet, "/api/v1/incidents/{id}/deadlines", ""},
	"addIncidentDeadline":        {authz.Member, http.MethodPost, "/api/v1/incidents/{id}/deadlines", `{"preset":"gdpr_72h"}`},
	"completeIncidentDeadline":   {authz.Member, http.MethodPost, "/api/v1/incidents/{id}/deadlines/{domainId}/complete", ""},
	"listIncidentAccess":         {authz.Maintainer, http.MethodGet, "/api/v1/incidents/{id}/access", ""},
	"grantIncidentAccess":        {authz.Maintainer, http.MethodPut, "/api/v1/incidents/{id}/access/{domainId}", ""},
	"revokeIncidentAccess":       {authz.Maintainer, http.MethodDelete, "/api/v1/incidents/{id}/access/{domainId}", ""},
	"listIncidentPeople":         {authz.Viewer, http.MethodGet, "/api/v1/incident-people", ""},
	"getIncidentStats":           {authz.Viewer, http.MethodGet, "/api/v1/incident-stats?from=2026-11-01T00:00:00Z&to=2026-12-01T00:00:00Z", ""},
	"listSecurityFindings":       {authz.Viewer, http.MethodGet, "/api/v1/security-findings", ""},
	"getSecurityFindingStats":    {authz.Viewer, http.MethodGet, "/api/v1/security-finding-stats", ""},
	"createSecurityFinding":      {authz.Maintainer, http.MethodPost, "/api/v1/security-findings", `{"projectId":"0192b9c4-7c5e-7000-8000-0000000000aa","title":"x","severity":"low"}`},
	"getSecurityFinding":         {authz.Viewer, http.MethodGet, "/api/v1/security-findings/{id}", ""},
	"updateSecurityFinding":      {authz.Maintainer, http.MethodPatch, "/api/v1/security-findings/{id}", `{"version":1}`},
	"moveSecurityFinding":        {authz.Maintainer, http.MethodPost, "/api/v1/security-findings/{id}/move", `{"organization":true,"version":1}`},
	"listFindingFollowups":       {authz.Viewer, http.MethodGet, "/api/v1/security-findings/{id}/followups", ""},
	"createFindingFollowup":      {authz.Maintainer, http.MethodPost, "/api/v1/security-findings/{id}/followups", `{"title":"x"}`},
	"updateFindingFollowup":      {authz.Maintainer, http.MethodPatch, "/api/v1/security-findings/{id}/followups/{domainId}", `{"title":"x"}`},
	"deleteFindingFollowup":      {authz.Maintainer, http.MethodDelete, "/api/v1/security-findings/{id}/followups/{domainId}", ``},
	// Sign-in methods and domains. The owner's domain claim ends in 403
	// domain-not-verified (no Google identity), which is not a role refusal.
	"listIdentities":   {authz.Viewer, http.MethodGet, "/api/v1/auth/identities", ""},
	"unlinkIdentity":   {authz.Viewer, http.MethodDelete, "/api/v1/auth/identities/github", ""},
	"listAuthDomains":  {authz.Owner, http.MethodGet, "/api/v1/organization/auth-domains", ""},
	"createAuthDomain": {authz.Owner, http.MethodPost, "/api/v1/organization/auth-domains", `{"domain":"example.com"}`},
	"updateAuthDomain": {authz.Owner, http.MethodPatch, "/api/v1/organization/auth-domains/{id}", `{"enabled":false}`},
	"deleteAuthDomain": {authz.Owner, http.MethodDelete, "/api/v1/organization/auth-domains/{id}", ""},
	// Allowed calls of these two end the session; they are checked in the lifecycle tests.
	"logout":            {authz.Viewer, http.MethodPost, "/api/v1/auth/logout", ""},
	"leaveOrganization": {authz.Viewer, http.MethodPost, "/api/v1/organization/leave", ""},
}

// TestIntegrationRoleMatrix calls every operation of the contract that needs a session as an
// owner, maintainer, member and viewer of the same organization: a role below the operation's minimum
// gets 403 forbidden, any other role is not refused by role.
func TestIntegrationRoleMatrix(t *testing.T) {
	env := pgtest.New(t, pgtest.DBName("rolematrix"))
	c := newRegistrationServer(t, env, membersOpts(), true, &lockedBuffer{})
	owner := adminSession(c)
	sessions := map[authz.Role]map[string]string{authz.Owner: owner}
	for _, role := range []authz.Role{authz.Maintainer, authz.Member, authz.Viewer} {
		token, _ := invite(t, c, owner, string(role))
		sessions[role], _ = joinByRegister(t, c, token, string(role)+"@example.com")
	}
	// People without an organization role who hold one direct role in a project.
	pr := c.do(http.MethodPost, "/api/v1/projects", `{"name":"Matrix"}`, owner)
	if pr.code != http.StatusCreated {
		t.Fatalf("project: %d %s", pr.code, pr.raw)
	}
	projectOnly := map[authz.Role]map[string]string{}
	for _, role := range []authz.Role{authz.Viewer, authz.Member, authz.Maintainer, authz.Owner} {
		token, _ := invite(t, c, owner, "viewer")
		hdr, _ := joinByRegister(t, c, token, "only-"+string(role)+"@example.com")
		id := userIDOf(t, c, hdr)
		if r := c.do(http.MethodPatch, "/api/v1/members/"+id, `{"role":null}`, owner); r.code != http.StatusOK {
			t.Fatalf("project-only %s: %d %s", role, r.code, r.raw)
		}
		if r := c.do(http.MethodPut, "/api/v1/projects/"+pr.body["id"].(string)+"/members/"+id, `{"role":"`+string(role)+`"}`, owner); r.code != http.StatusOK {
			t.Fatalf("project role %s: %d %s", role, r.code, r.raw)
		}
		projectOnly[role] = hdr
	}
	// Organization-scope operations, written down by hand: a direct project role never reaches them.
	// createInvitation is here because the request of the matrix is an organization invitation; a
	// project invitation follows the project role (see TestIntegrationProjectInvitationPermissions).
	orgScoped := map[string]bool{}
	for _, op := range []string{"updateMember", "setMemberIncidentAccess", "setMemberSecurityAccess", "setPostmortemTemplate", "setIncidentTemplate", "setIncidentReopenWindow", "setFindingTemplate", "deleteIncident", "deleteArchivedIncidents", "createOrganizationIncident", "removeMember", "createInvitation",
		"getUsage", "createProject", "deleteOrganization", "createSpecula", "updateSpecula", "revokeSpecula", "listAuthDomains", "listOnCallSchedules", "listOnCallContacts", "getOnCallSchedule", "createOnCallSchedule", "updateOnCallSchedule", "deleteOnCallSchedule", "createOnCallOverride", "deleteOnCallOverride", "createAuthDomain", "updateAuthDomain", "deleteAuthDomain",
		// The request of the matrix names no project, which makes the page organization-level.
		"createStatusPage"} {
		orgScoped[strings.ToLower(op)] = true
	}

	_, ops := specOpsForTest(t)
	checked := 0
	for _, op := range ops {
		min, ok := authz.MinRole(op.id)
		if !ok {
			t.Errorf("%s not in the authorization table", op.id)
			continue
		}
		if min == authz.Public || strings.HasPrefix(op.path, "/api/v1/admin/") {
			continue
		}
		call, ok := roleCalls[lowerFirst(op.id)]
		if !ok {
			t.Errorf("%s: no request in roleCalls; add one", op.id)
			continue
		}
		// The expected minimum role is written down here independently of the table, so a change of
		// the table without a change of this test fails.
		if call.min != min {
			t.Errorf("%s: minimum role in the table %s, expected %s", op.id, min, call.min)
		}
		path := strings.NewReplacer("{id}", "0192b9c4-7c5e-7000-8000-0000000000aa", "{domainId}", "0192b9c4-7c5e-7000-8000-0000000000ab").Replace(call.path)
		for _, role := range []authz.Role{authz.Viewer, authz.Member, authz.Maintainer, authz.Owner} {
			allowed := role.AtLeast(min)
			if allowed && (op.id == "Logout" || op.id == "LeaveOrganization" || strings.EqualFold(op.id, "logout") || strings.EqualFold(op.id, "leaveOrganization")) {
				continue
			}
			r := c.do(call.method, path, call.body, sessions[role])
			forbidden := r.code == http.StatusForbidden && r.body["type"] == "urn:proreta:problem:forbidden"
			if forbidden == allowed {
				t.Errorf("%s as %s: %d %s (min role %s)", op.id, role, r.code, r.raw, min)
			}
			if r.code == http.StatusBadRequest || r.code == http.StatusUnauthorized || r.code >= 500 {
				t.Errorf("%s as %s: unexpected %d %s", op.id, role, r.code, r.raw)
			}
		}
		// A person without an organization role: organization-scope operations are refused whatever
		// the project role; account operations are open; the others follow the project role.
		for _, role := range []authz.Role{authz.Viewer, authz.Member, authz.Maintainer, authz.Owner} {
			allowed := !orgScoped[strings.ToLower(op.id)] && role.AtLeast(min)
			if allowed && (strings.EqualFold(op.id, "logout") || strings.EqualFold(op.id, "leaveOrganization")) {
				continue
			}
			r := c.do(call.method, path, call.body, projectOnly[role])
			forbidden := r.code == http.StatusForbidden && r.body["type"] == "urn:proreta:problem:forbidden"
			if forbidden == allowed {
				t.Errorf("%s as a project-only %s: %d %s (min role %s)", op.id, role, r.code, r.raw, min)
			}
			if r.code == http.StatusBadRequest || r.code == http.StatusUnauthorized || r.code >= 500 {
				t.Errorf("%s as a project-only %s: unexpected %d %s", op.id, role, r.code, r.raw)
			}
		}
		checked++
	}
	if checked < 30 {
		t.Fatalf("only %d operations checked", checked)
	}
	// Every session survived the matrix.
	for role, hdr := range sessions {
		if r := meOf(t, c, hdr); r.code != http.StatusOK || r.body["role"] != string(role) {
			t.Fatalf("%s after the matrix: %d %s", role, r.code, r.raw)
		}
	}
	for role, hdr := range projectOnly {
		if r := meOf(t, c, hdr); r.code != http.StatusOK || r.body["role"] != nil {
			t.Fatalf("project-only %s after the matrix: %d %s", role, r.code, r.raw)
		}
	}
}

func lowerFirst(s string) string { return strings.ToLower(s[:1]) + s[1:] }

type opForTest struct{ id, method, path string }

func specOpsForTest(t *testing.T) (int, []opForTest) {
	t.Helper()
	spec, err := gen.GetSpec()
	if err != nil {
		t.Fatal(err)
	}
	var out []opForTest
	for _, path := range spec.Paths.InMatchingOrder() {
		for method, op := range spec.Paths.Value(path).Operations() {
			out = append(out, opForTest{id: op.OperationID, method: method, path: path})
		}
	}
	return len(out), out
}

// TestIntegrationInvitationLifecycle: the link is shown once and only its hash stored; a new
// person registers through it with registration turned off and joins without a tenant of its
// own; it cannot be used twice; revoked and expired links are refused with the same answer;
// a logged-in user of another organization accepts one and the session switches.
func TestIntegrationInvitationLifecycle(t *testing.T) {
	env := pgtest.New(t, pgtest.DBName("invitelife"))
	logs := &lockedBuffer{}
	c := newRegistrationServer(t, env, membersOpts(), false, logs)
	owner := adminSession(c)
	ctx := context.Background()
	admin := env.AdminConn(t)

	token, invID := invite(t, c, owner, "member")
	if n := countRows(t, env, `SELECT count(*) FROM invitations WHERE id = $1 AND token_hash = sha256(convert_to($2, 'UTF8'))`, invID, token); n != 1 {
		t.Fatal("the stored hash is not the SHA-256 of the token")
	}
	if n := countRows(t, env, `SELECT count(*) FROM audit_log WHERE metadata::text LIKE '%' || $1 || '%'`, token); n != 0 {
		t.Fatal("token in the audit log")
	}
	if strings.Contains(logs.String(), token) {
		t.Fatal("token in the logs")
	}
	list := c.do(http.MethodGet, "/api/v1/invitations", "", owner)
	if list.code != http.StatusOK || strings.Contains(list.raw, token) || !strings.Contains(list.raw, `"status":"open"`) {
		t.Fatalf("list: %d %s", list.code, list.raw)
	}

	// The public lookup.
	lookup := func(tok string) response {
		return c.do(http.MethodPost, "/api/v1/invitations/lookup", `{"token":"`+tok+`"}`, nil)
	}
	if r := lookup(token); r.code != http.StatusOK || r.body["organizationName"] != "Default" || r.body["role"] != "member" {
		t.Fatalf("lookup: %d %s", r.code, r.raw)
	}

	// Register through it although registration is turned off; no tenant of its own.
	tenantsBefore := countRows(t, env, `SELECT count(*) FROM tenants`)
	if r := c.do(http.MethodPost, "/api/v1/auth/register", registerBody("plain@example.com", ownerPassword), nil); r.code != http.StatusForbidden {
		t.Fatalf("plain registration with registration off: %d", r.code)
	}
	joined, r := joinByRegister(t, c, token, "new@example.com")
	if tenant, _ := r.body["organization"].(map[string]any); tenant["slug"] != "default" || r.body["role"] != "member" {
		t.Fatalf("joined: %s", r.raw)
	}
	if n := countRows(t, env, `SELECT count(*) FROM tenants`); n != tenantsBefore {
		t.Fatalf("registration through an invitation created a tenant (%d -> %d)", tenantsBefore, n)
	}
	if r := meOf(t, c, joined); r.code != http.StatusOK || r.body["role"] != "member" {
		t.Fatalf("me of the new member: %d %s", r.code, r.raw)
	}
	if n := countRows(t, env, `SELECT count(*) FROM audit_log WHERE action = 'member.joined'`); n != 1 {
		t.Fatalf("member.joined rows: %d", n)
	}

	// Used once: lookup, a second registration and an accept all get the same 404.
	b, _ := json.Marshal(map[string]string{"email": "second@example.com", "password": ownerPassword, "inviteToken": token})
	for name, r := range map[string]response{
		"lookup":   lookup(token),
		"register": c.do(http.MethodPost, "/api/v1/auth/register", string(b), nil),
		"accept":   c.do(http.MethodPost, "/api/v1/invitations/accept", `{"token":"`+token+`"}`, owner),
		"garbage":  lookup("not-a-token"),
	} {
		if r.code != http.StatusNotFound || r.body["type"] != "urn:proreta:problem:invitation-invalid" {
			t.Errorf("used token %s: %d %s", name, r.code, r.raw)
		}
	}
	if list := c.do(http.MethodGet, "/api/v1/invitations", "", owner); !strings.Contains(list.raw, `"status":"accepted"`) || !strings.Contains(list.raw, `"acceptedBy":"new@example.com"`) {
		t.Fatalf("list after accept: %s", list.raw)
	}
	if r := c.do(http.MethodPost, "/api/v1/invitations/"+invID+"/revoke", "", owner); r.code != http.StatusConflict || r.body["type"] != "urn:proreta:problem:invitation-accepted" {
		t.Fatalf("revoke accepted: %d %s", r.code, r.raw)
	}

	// Revoked and expired.
	revoked, revokedID := invite(t, c, owner, "viewer")
	if r := c.do(http.MethodPost, "/api/v1/invitations/"+revokedID+"/revoke", "", owner); r.code != http.StatusNoContent {
		t.Fatalf("revoke: %d %s", r.code, r.raw)
	}
	if r := c.do(http.MethodPost, "/api/v1/invitations/"+revokedID+"/revoke", "", owner); r.code != http.StatusNoContent {
		t.Fatalf("revoke twice: %d %s", r.code, r.raw)
	}
	expired, expiredID := invite(t, c, owner, "viewer")
	pgtest.MustExec(t, admin, `UPDATE invitations SET created_at = now() - interval '8 days', expires_at = now() - interval '1 day' WHERE id = '`+expiredID+`'`)
	for name, tok := range map[string]string{"revoked": revoked, "expired": expired} {
		if r := lookup(tok); r.code != http.StatusNotFound || r.body["type"] != "urn:proreta:problem:invitation-invalid" {
			t.Errorf("%s lookup: %d %s", name, r.code, r.raw)
		}
	}
	if n := countRows(t, env, `SELECT count(*) FROM audit_log WHERE action = 'invitation.revoked'`); n != 1 {
		t.Fatalf("invitation.revoked rows: %d", n)
	}

	// A logged-in user of another organization accepts; the session moves there.
	otherCookie, otherCSRF := otherTenantSession(t, env)
	other := withCSRF(otherCookie, otherCSRF)
	tok, _ := invite(t, c, owner, "viewer")
	acc := c.do(http.MethodPost, "/api/v1/invitations/accept", `{"token":"`+tok+`"}`, other)
	if acc.code != http.StatusOK || acc.body["role"] != "viewer" {
		t.Fatalf("accept: %d %s", acc.code, acc.raw)
	}
	if r := meOf(t, c, other); r.code != http.StatusUnauthorized {
		t.Fatalf("old session after accept: %d", r.code)
	}
	newCookie, newCSRF := session(t, acc)
	moved := withCSRF(newCookie, newCSRF)
	if r := meOf(t, c, moved); r.code != http.StatusOK || r.body["organization"].(map[string]any)["slug"] != "default" {
		t.Fatalf("new session: %d %s", r.code, r.raw)
	}
	// Already a member.
	again, _ := invite(t, c, owner, "viewer")
	if r := c.do(http.MethodPost, "/api/v1/invitations/accept", `{"token":"`+again+`"}`, moved); r.code != http.StatusConflict || r.body["type"] != "urn:proreta:problem:already-member" {
		t.Fatalf("accept as member: %d %s", r.code, r.raw)
	}
	// The invitation stays open after the refusal.
	if r := lookup(again); r.code != http.StatusOK {
		t.Fatalf("invitation used up by a refused accept: %d", r.code)
	}
	var orgs int
	if err := admin.QueryRow(ctx, `SELECT count(*) FROM memberships m JOIN users u ON u.id = m.user_id WHERE u.email = 'other@example.com'`).Scan(&orgs); err != nil || orgs != 2 {
		t.Fatalf("memberships of the accepting user: %d %v", orgs, err)
	}
}

// The platform admin cannot join another organization: BootstrapAdmin refuses to start when it
// belongs to one.
func TestIntegrationPlatformAdminCannotJoin(t *testing.T) {
	env := pgtest.New(t, pgtest.DBName("invitepadmin"))
	c := newRegistrationServer(t, env, membersOpts(), true, &lockedBuffer{})
	ownerCookie, ownerCSRF, _ := c.register("owner@example.com")
	tok, _ := invite(t, c, withCSRF(ownerCookie, ownerCSRF), "maintainer")
	r := c.do(http.MethodPost, "/api/v1/invitations/accept", `{"token":"`+tok+`"}`, adminSession(c))
	if r.code != http.StatusConflict || r.body["type"] != "urn:proreta:problem:already-member" {
		t.Fatalf("platform admin accept: %d %s", r.code, r.raw)
	}
}

// TestIntegrationMemberManagement: role changes, removals and their guard rails.
func TestIntegrationMemberManagement(t *testing.T) {
	env := pgtest.New(t, pgtest.DBName("members"))
	c := newRegistrationServer(t, env, membersOpts(), true, &lockedBuffer{})
	oCookie, oCSRF, _ := c.register("owner@example.com")
	owner := withCSRF(oCookie, oCSRF)
	ownerID := userIDOf(t, c, owner)

	// The only owner can neither step down nor leave.
	if r := c.do(http.MethodPatch, "/api/v1/members/"+ownerID, `{"role":"maintainer"}`, owner); r.code != http.StatusConflict || r.body["type"] != "urn:proreta:problem:last-owner" {
		t.Fatalf("demote last owner: %d %s", r.code, r.raw)
	}
	if r := c.do(http.MethodPost, "/api/v1/organization/leave", "", owner); r.code != http.StatusConflict || r.body["type"] != "urn:proreta:problem:last-owner" {
		t.Fatalf("last owner leaves: %d %s", r.code, r.raw)
	}

	tok, _ := invite(t, c, owner, "maintainer")
	adm, _ := joinByRegister(t, c, tok, "admin@example.com")
	admID := userIDOf(t, c, adm)
	tok, _ = invite(t, c, owner, "member")
	mem, _ := joinByRegister(t, c, tok, "member@example.com")
	memID := userIDOf(t, c, mem)

	// Admins: no owner grants, no touching owners, but other roles yes.
	for name, call := range map[string][3]string{
		"grant owner":  {http.MethodPatch, "/api/v1/members/" + memID, `{"role":"owner"}`},
		"demote owner": {http.MethodPatch, "/api/v1/members/" + ownerID, `{"role":"viewer"}`},
		"remove owner": {http.MethodDelete, "/api/v1/members/" + ownerID, ""},
	} {
		if r := c.do(call[0], call[1], call[2], adm); r.code != http.StatusForbidden || r.body["type"] != "urn:proreta:problem:forbidden" {
			t.Errorf("admin %s: %d %s", name, r.code, r.raw)
		}
	}
	if r := c.do(http.MethodPost, "/api/v1/invitations", `{"role":"owner"}`, adm); r.code != http.StatusBadRequest {
		t.Errorf("owner invitation: %d %s", r.code, r.raw)
	}
	if r := c.do(http.MethodPatch, "/api/v1/members/"+memID, `{"role":"viewer"}`, adm); r.code != http.StatusOK || r.body["role"] != "viewer" {
		t.Fatalf("admin demotes member: %d %s", r.code, r.raw)
	}
	// The new role applies on the next request.
	if r := c.do(http.MethodPost, "/api/v1/monitors", `{"type":"http","name":"x","http":{"url":"https://example.com"}}`, mem); r.code != http.StatusForbidden {
		t.Fatalf("viewer creates a monitor: %d %s", r.code, r.raw)
	}
	if r := meOf(t, c, mem); r.body["role"] != "viewer" {
		t.Fatalf("me after demotion: %s", r.raw)
	}

	// Ownership transfer: grant owner, then step down.
	if r := c.do(http.MethodPatch, "/api/v1/members/"+admID, `{"role":"owner"}`, owner); r.code != http.StatusOK {
		t.Fatalf("grant owner: %d %s", r.code, r.raw)
	}
	if r := c.do(http.MethodPatch, "/api/v1/members/"+ownerID, `{"role":"maintainer"}`, owner); r.code != http.StatusOK {
		t.Fatalf("step down: %d %s", r.code, r.raw)
	}
	if r := c.do(http.MethodPatch, "/api/v1/members/"+admID, `{"role":"maintainer"}`, adm); r.code != http.StatusConflict {
		t.Fatalf("new last owner steps down: %d %s", r.code, r.raw)
	}

	// Removing a member ends its sessions at once.
	if r := c.do(http.MethodDelete, "/api/v1/members/"+memID, "", owner); r.code != http.StatusNoContent {
		t.Fatalf("remove: %d %s", r.code, r.raw)
	}
	if r := meOf(t, c, mem); r.code != http.StatusUnauthorized {
		t.Fatalf("removed member's session: %d", r.code)
	}
	if r := c.do(http.MethodDelete, "/api/v1/members/"+memID, "", owner); r.code != http.StatusNotFound {
		t.Fatalf("remove twice: %d", r.code)
	}

	// The old owner (now admin) leaves.
	if r := c.do(http.MethodPost, "/api/v1/organization/leave", "", owner); r.code != http.StatusNoContent {
		t.Fatalf("leave: %d %s", r.code, r.raw)
	}
	if r := meOf(t, c, owner); r.code != http.StatusUnauthorized {
		t.Fatalf("session after leaving: %d", r.code)
	}
	list := c.do(http.MethodGet, "/api/v1/members", "", adm)
	if items, _ := list.body["items"].([]any); len(items) != 1 {
		t.Fatalf("members: %s", list.raw)
	}
	want := "member.joined,member.joined,member.role_changed,member.role_changed,member.role_changed,member.removed,member.removed"
	var got []string
	rows, err := env.AdminConn(t).Query(context.Background(), `SELECT action FROM audit_log WHERE action LIKE 'member.%' AND action <> 'member.invited' ORDER BY created_at, id`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var a string
		_ = rows.Scan(&a)
		got = append(got, a)
	}
	if strings.Join(got, ",") != want {
		t.Fatalf("audit = %v\nwant %s", got, want)
	}

	// The platform admin of the default tenant cannot be demoted or removed.
	padmin := adminSession(c)
	padminID := userIDOf(t, c, padmin)
	tok, _ = invite(t, c, padmin, "maintainer")
	_, _ = joinByRegister(t, c, tok, "second-owner@example.com")
	for _, call := range [][3]string{
		{http.MethodPatch, "/api/v1/members/" + padminID, `{"role":"maintainer"}`},
		{http.MethodDelete, "/api/v1/members/" + padminID, ""},
		{http.MethodPost, "/api/v1/organization/leave", ""},
	} {
		if r := c.do(call[0], call[1], call[2], padmin); r.code != http.StatusConflict || r.body["type"] != "urn:proreta:problem:system-admin" {
			t.Errorf("%s %s on the platform admin: %d %s", call[0], call[1], r.code, r.raw)
		}
	}
}

// Two owners demoting each other at the same time: the tenant row lock serialises them, so the
// organization keeps one owner.
func TestIntegrationConcurrentOwnerDemotion(t *testing.T) {
	env := pgtest.New(t, pgtest.DBName("apiownerrace"))
	c := newRegistrationServer(t, env, membersOpts(), true, &lockedBuffer{})
	oCookie, oCSRF, _ := c.register("a@example.com")
	a := withCSRF(oCookie, oCSRF)
	tok, _ := invite(t, c, a, "maintainer")
	b, _ := joinByRegister(t, c, tok, "b@example.com")
	aID, bID := userIDOf(t, c, a), userIDOf(t, c, b)
	if r := c.do(http.MethodPatch, "/api/v1/members/"+bID, `{"role":"owner"}`, a); r.code != http.StatusOK {
		t.Fatalf("grant: %d %s", r.code, r.raw)
	}
	for range 5 {
		var wg sync.WaitGroup
		codes := make([]int, 2)
		wg.Add(2)
		go func() {
			defer wg.Done()
			codes[0] = c.do(http.MethodPatch, "/api/v1/members/"+bID, `{"role":"maintainer"}`, a).code
		}()
		go func() {
			defer wg.Done()
			codes[1] = c.do(http.MethodPatch, "/api/v1/members/"+aID, `{"role":"maintainer"}`, b).code
		}()
		wg.Wait()
		if n := countRows(t, env, `SELECT count(*) FROM memberships WHERE role = 'owner' AND user_id IN ($1, $2)`, aID, bID); n != 1 {
			t.Fatalf("owners after concurrent demotion: %d (codes %v)", n, codes)
		}
		// Restore two owners: whoever is still owner promotes the other.
		pgtest.MustExec(t, env.AdminConn(t), `UPDATE memberships SET role = 'owner' WHERE user_id IN ('`+aID+`', '`+bID+`')`)
	}
}

// TestIntegrationMemberQuota: members plus open invitations are limited by max_members (capped: 3);
// concurrent invitations never pass the limit, and concurrent registrations through one token
// make one member.
func TestIntegrationMemberQuota(t *testing.T) {
	env := pgtest.New(t, pgtest.DBName("memberquota"))
	c := newRegistrationServer(t, env, membersOpts(), true, &lockedBuffer{})
	oCookie, oCSRF, _ := c.register("owner@example.com")
	useCappedPlan(t, env)
	owner := withCSRF(oCookie, oCSRF)

	t1, _ := invite(t, c, owner, "member")
	_, id2 := invite(t, c, owner, "viewer")
	r := c.do(http.MethodPost, "/api/v1/invitations", `{"role":"viewer"}`, owner)
	if r.code != http.StatusConflict || r.body["type"] != "urn:proreta:problem:plan-limit-reached" || r.body["limit"] != "members" || r.body["max"] != float64(3) {
		t.Fatalf("over the limit: %d %s", r.code, r.raw)
	}
	if u := c.do(http.MethodGet, "/api/v1/usage", "", owner); !strings.Contains(u.raw, `"members":3`) {
		t.Fatalf("usage: %s", u.raw)
	}
	// Revoking frees a place; concurrent invitations take it once.
	if r := c.do(http.MethodPost, "/api/v1/invitations/"+id2+"/revoke", "", owner); r.code != http.StatusNoContent {
		t.Fatalf("revoke: %d", r.code)
	}
	var wg sync.WaitGroup
	codes := make(chan int, 6)
	for range 6 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes <- c.do(http.MethodPost, "/api/v1/invitations", `{"role":"viewer"}`, owner).code
		}()
	}
	wg.Wait()
	close(codes)
	created := 0
	for code := range codes {
		if code == http.StatusCreated {
			created++
		} else if code != http.StatusConflict {
			t.Errorf("concurrent invite: %d", code)
		}
	}
	if created != 1 {
		t.Fatalf("%d invitations created for one free place", created)
	}

	// One token, several registrations at once: exactly one member.
	var wg2 sync.WaitGroup
	results := make(chan int, 4)
	for i := range 4 {
		wg2.Add(1)
		go func() {
			defer wg2.Done()
			b, _ := json.Marshal(map[string]string{"email": fmt.Sprintf("racer%d@example.com", i), "password": ownerPassword, "inviteToken": t1})
			results <- c.do(http.MethodPost, "/api/v1/auth/register", string(b), nil).code
		}()
	}
	wg2.Wait()
	close(results)
	ok := 0
	for code := range results {
		if code == http.StatusCreated {
			ok++
		} else if code != http.StatusNotFound {
			t.Errorf("racing registration: %d", code)
		}
	}
	if ok != 1 {
		t.Fatalf("%d registrations through one token", ok)
	}
	if n := countRows(t, env, `SELECT count(*) FROM users WHERE email LIKE 'racer%'`); n != 1 {
		t.Fatalf("%d racer users kept (the losers must roll back)", n)
	}
	if u := c.do(http.MethodGet, "/api/v1/usage", "", owner); !strings.Contains(u.raw, `"members":3`) {
		t.Fatalf("usage after joins: %s", u.raw)
	}
}

// TestIntegrationInvitationIsolation: invitations and members of one organization are invisible
// and untouchable from another.
func TestIntegrationInvitationIsolation(t *testing.T) {
	env := pgtest.New(t, pgtest.DBName("inviteiso"))
	c := newRegistrationServer(t, env, membersOpts(), true, &lockedBuffer{})
	aCookie, aCSRF, _ := c.register("a@example.com")
	a := withCSRF(aCookie, aCSRF)
	bCookie, bCSRF, _ := c.register("b@example.com")
	b := withCSRF(bCookie, bCSRF)
	_, invID := invite(t, c, a, "viewer")
	aID := userIDOf(t, c, a)

	if r := c.do(http.MethodGet, "/api/v1/invitations", "", b); r.code != http.StatusOK || strings.Contains(r.raw, invID) {
		t.Fatalf("b lists a's invitation: %s", r.raw)
	}
	if r := c.do(http.MethodPost, "/api/v1/invitations/"+invID+"/revoke", "", b); r.code != http.StatusNotFound {
		t.Fatalf("b revokes a's invitation: %d", r.code)
	}
	if r := c.do(http.MethodGet, "/api/v1/members", "", b); strings.Contains(r.raw, aID) {
		t.Fatalf("b lists a: %s", r.raw)
	}
	for _, call := range [][3]string{
		{http.MethodPatch, "/api/v1/members/" + aID, `{"role":"viewer"}`},
		{http.MethodDelete, "/api/v1/members/" + aID, ""},
	} {
		if r := c.do(call[0], call[1], call[2], b); r.code != http.StatusNotFound {
			t.Errorf("b %s a: %d %s", call[0], r.code, r.raw)
		}
	}
	if n := countRows(t, env, `SELECT count(*) FROM invitations WHERE revoked_at IS NULL`); n != 1 {
		t.Fatalf("open invitations: %d", n)
	}
}

// TestIntegrationSwitchOrganization: the switcher lists the user's organizations, switching
// replaces the session, a suspended organization and a foreign one are refused.
func TestIntegrationSwitchOrganization(t *testing.T) {
	env := pgtest.New(t, pgtest.DBName("switchorg"))
	c := newRegistrationServer(t, env, membersOpts(), true, &lockedBuffer{})
	aCookie, aCSRF, aReg := c.register("a@example.com")
	a := withCSRF(aCookie, aCSRF)
	bCookie, bCSRF, bReg := c.register("b@example.com")
	b := withCSRF(bCookie, bCSRF)
	tenantA := aReg.body["organization"].(map[string]any)["id"].(string)
	tenantB := bReg.body["organization"].(map[string]any)["id"].(string)
	tok, _ := invite(t, c, a, "viewer")
	acc := c.do(http.MethodPost, "/api/v1/invitations/accept", `{"token":"`+tok+`"}`, b)
	if acc.code != http.StatusOK {
		t.Fatalf("accept: %d %s", acc.code, acc.raw)
	}
	cookie, csrf := session(t, acc)
	b = withCSRF(cookie, csrf)

	orgs := c.do(http.MethodGet, "/api/v1/auth/organizations", "", b)
	items, _ := orgs.body["items"].([]any)
	if orgs.code != http.StatusOK || len(items) != 2 {
		t.Fatalf("organizations: %d %s", orgs.code, orgs.raw)
	}
	for _, it := range items {
		o := it.(map[string]any)
		if (o["id"] == tenantA) != (o["current"] == true) {
			t.Fatalf("current flag: %s", orgs.raw)
		}
	}

	sw := c.do(http.MethodPost, "/api/v1/auth/switch-organization", `{"organizationId":"`+tenantB+`"}`, b)
	if sw.code != http.StatusOK || sw.body["role"] != "owner" || sw.body["organization"].(map[string]any)["id"] != tenantB {
		t.Fatalf("switch: %d %s", sw.code, sw.raw)
	}
	if r := meOf(t, c, b); r.code != http.StatusUnauthorized {
		t.Fatalf("old session after switch: %d", r.code)
	}
	cookie, csrf = session(t, sw)
	b = withCSRF(cookie, csrf)
	if r := meOf(t, c, b); r.code != http.StatusOK || r.body["organization"].(map[string]any)["id"] != tenantB {
		t.Fatalf("me after switch: %s", r.raw)
	}
	if n := countRows(t, env, `SELECT count(*) FROM audit_log WHERE action = 'organization.switched' AND tenant_id = $1`, tenantB); n != 1 {
		t.Fatalf("organization.switched rows: %d", n)
	}

	// A foreign organization and an unknown id are 404; a suspended one is refused.
	_, _, cReg := c.register("c@example.com")
	tenantC := cReg.body["organization"].(map[string]any)["id"].(string)
	for _, id := range []string{tenantC, "0192b9c4-7c5e-7000-8000-0000000000ff"} {
		if r := c.do(http.MethodPost, "/api/v1/auth/switch-organization", `{"organizationId":"`+id+`"}`, b); r.code != http.StatusNotFound {
			t.Fatalf("switch to %s: %d %s", id, r.code, r.raw)
		}
	}
	pgtest.MustExec(t, env.AdminConn(t), `UPDATE tenants SET status = 'suspended' WHERE id = '`+tenantA+`'`)
	if r := c.do(http.MethodPost, "/api/v1/auth/switch-organization", `{"organizationId":"`+tenantA+`"}`, b); r.code != http.StatusForbidden || r.body["type"] != "urn:proreta:problem:account-suspended" {
		t.Fatalf("switch to suspended: %d %s", r.code, r.raw)
	}
	if r := meOf(t, c, b); r.code != http.StatusOK {
		t.Fatalf("session after a refused switch: %d", r.code)
	}
	orgs = c.do(http.MethodGet, "/api/v1/auth/organizations", "", b)
	if !strings.Contains(orgs.raw, `"status":"suspended"`) {
		t.Fatalf("suspended organization not listed as such: %s", orgs.raw)
	}

	// The owner deletes its organization: sessions there end, other memberships stay.
	if r := c.do(http.MethodDelete, "/api/v1/organization", "", b); r.code != http.StatusNoContent {
		t.Fatalf("delete organization: %d %s", r.code, r.raw)
	}
	if r := meOf(t, c, b); r.code != http.StatusUnauthorized {
		t.Fatalf("session in a deleted organization: %d", r.code)
	}
	if r := c.do(http.MethodDelete, "/api/v1/organization", "", adminSession(c)); r.code != http.StatusConflict || r.body["type"] != "urn:proreta:problem:protected-organization" {
		t.Fatalf("delete default organization: %d %s", r.code, r.raw)
	}
}

// Failed invitation attempts are limited per client IP; a success does not count.
func TestIntegrationInvitationRateLimit(t *testing.T) {
	env := pgtest.New(t, pgtest.DBName("inviterate"))
	fake := clock.NewFake(time.Now())
	c := newRegistrationServer(t, env, auth.Options{Clock: fake, InviteLimiter: auth.NewLimiter(3, time.Minute, 100, fake)}, true, &lockedBuffer{})
	ip := map[string]string{"X-Forwarded-For": "203.0.113.50"}
	bad := `{"token":"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"}`
	for i := range 3 {
		if r := c.do(http.MethodPost, "/api/v1/invitations/lookup", bad, ip); r.code != http.StatusNotFound {
			t.Fatalf("attempt %d: %d", i, r.code)
		}
	}
	r := c.do(http.MethodPost, "/api/v1/invitations/lookup", bad, ip)
	if r.code != http.StatusTooManyRequests || r.header.Get("Retry-After") == "" {
		t.Fatalf("limited: %d %s", r.code, r.raw)
	}
	// Another client is not affected; after the window the first one may try again.
	if r := c.do(http.MethodPost, "/api/v1/invitations/lookup", bad, map[string]string{"X-Forwarded-For": "203.0.113.51"}); r.code != http.StatusNotFound {
		t.Fatalf("other client: %d", r.code)
	}
	fake.Advance(time.Minute)
	if r := c.do(http.MethodPost, "/api/v1/invitations/lookup", bad, ip); r.code != http.StatusNotFound {
		t.Fatalf("after the window: %d", r.code)
	}
}

func registerWithInvite(c *client, email, password, token, ip string) response {
	b, _ := json.Marshal(map[string]string{"email": email, "password": password, "inviteToken": token})
	return c.do(http.MethodPost, "/api/v1/auth/register", string(b), map[string]string{"X-Forwarded-For": ip})
}

// A user removed from its only organization cannot log in (the generic failure), and
// gets back in through a new invitation by registering with the same email and its password. A
// wrong password is the login's generic answer and leaves the invitation open.
func TestIntegrationInviteExistingAccount(t *testing.T) {
	env := pgtest.New(t, pgtest.DBName("inviteexisting"))
	c := newRegistrationServer(t, env, membersOpts(), false, &lockedBuffer{})
	owner := adminSession(c)

	tok, _ := invite(t, c, owner, "member")
	carol, _ := joinByRegister(t, c, tok, "carol@example.com")
	carolID := userIDOf(t, c, carol)
	if r := c.do(http.MethodDelete, "/api/v1/members/"+carolID, "", owner); r.code != http.StatusNoContent {
		t.Fatalf("remove: %d %s", r.code, r.raw)
	}
	loginBody := `{"login":"carol@example.com","password":"` + ownerPassword + `"}`
	if r := c.do(http.MethodPost, "/api/v1/auth/login", loginBody, nil); r.code != http.StatusUnauthorized || r.body["type"] != "urn:proreta:problem:invalid-credentials" {
		t.Fatalf("login without memberships: %d %s", r.code, r.raw)
	}

	tok, _ = invite(t, c, owner, "viewer")
	r := registerWithInvite(c, "carol@example.com", "a wrong passphrase", tok, "198.51.100.30")
	if r.code != http.StatusUnauthorized || r.body["type"] != "urn:proreta:problem:invalid-credentials" {
		t.Fatalf("wrong password: %d %s", r.code, r.raw)
	}
	if l := c.do(http.MethodPost, "/api/v1/invitations/lookup", `{"token":"`+tok+`"}`, nil); l.code != http.StatusOK {
		t.Fatalf("invitation consumed by a wrong password: %d", l.code)
	}
	if n := countRows(t, env, `SELECT count(*) FROM users WHERE email = 'carol@example.com'`); n != 1 {
		t.Fatalf("users: %d", n)
	}

	r = registerWithInvite(c, "Carol@Example.com", ownerPassword, tok, "198.51.100.30")
	if r.code != http.StatusCreated || r.body["role"] != "viewer" || r.body["organization"].(map[string]any)["slug"] != "default" {
		t.Fatalf("existing account joins: %d %s", r.code, r.raw)
	}
	if u := r.body["user"].(map[string]any); u["id"] != carolID {
		t.Fatalf("joined as another user: %v", u)
	}
	if r := c.do(http.MethodPost, "/api/v1/auth/login", loginBody, nil); r.code != http.StatusOK {
		t.Fatalf("login after rejoining: %d %s", r.code, r.raw)
	}
	if n := countRows(t, env, `SELECT count(*) FROM audit_log WHERE action = 'auth.login_failed' AND metadata->>'reason' = 'invitation_invalid_credentials'`); n != 1 {
		t.Fatalf("failed attempt audit rows: %d", n)
	}
	// Used now.
	if r := registerWithInvite(c, "carol@example.com", ownerPassword, tok, "198.51.100.30"); r.code != http.StatusNotFound {
		t.Fatalf("reuse: %d %s", r.code, r.raw)
	}
}

// Wrong passwords for an existing account are limited per invitation, whatever the
// client address.
func TestIntegrationInviteExistingAccountLimit(t *testing.T) {
	env := pgtest.New(t, pgtest.DBName("inviteexistlimit"))
	fake := clock.NewFake(time.Now())
	c := newRegistrationServer(t, env, auth.Options{Clock: fake, IPLimiter: auth.NewLimiter(1000, time.Minute, 1000, fake),
		InviteLimiter: auth.NewLimiter(3, time.Minute, 1000, fake)}, true, &lockedBuffer{})
	c.register("dave@example.com")
	owner := adminSession(c)
	tok, _ := invite(t, c, owner, "viewer")
	for i := range 3 {
		if r := registerWithInvite(c, "dave@example.com", "a wrong passphrase", tok, fmt.Sprintf("203.0.113.%d", 60+i)); r.code != http.StatusUnauthorized {
			t.Fatalf("attempt %d: %d %s", i, r.code, r.raw)
		}
	}
	if r := registerWithInvite(c, "dave@example.com", ownerPassword, tok, "203.0.113.99"); r.code != http.StatusTooManyRequests {
		t.Fatalf("fourth attempt on the invitation from a new address: %d %s", r.code, r.raw)
	}
}
