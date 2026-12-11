# Managing Proreta from an AI agent (MCP)

Proreta can serve a [Model Context Protocol](https://modelcontextprotocol.io) endpoint, `/mcp`, so an agent (Claude Code, Claude Desktop, any MCP client that sends a header) can list monitors, read their checks, create or pause monitors, and work on incidents and security findings. It is off until you turn it on, and it authenticates with an **API token** you create by hand.

## Turn it on
Set `config.mcpEnabled: true` in the Helm values (it sets `PRORETA_MCP_ENABLED=true` on the api and adds an `Exact /mcp` rule for the api Service to the HTTPRoute). If you route traffic yourself, send the path `/mcp` to the api Service, not to the web app. With the switch off, `/mcp` answers 404. API tokens themselves work with the switch off (for scripts calling the REST API).

## Create a token
Open **Profile → API tokens**, name the token, choose its access and expiry and press **Create token**. Copy the secret (`prt_…`) at once: Proreta stores only a hash and cannot show it again.

| Choice | Meaning |
|---|---|
| Read only | The token can call only read operations (the tools below that start with `get` or `list`). |
| Read and write | It can also create, pause and resume monitors and change incidents and security findings. |
| Expiry | 90 days by default, 1 to 365. A token is dead after that; create a new one. |

A token belongs to your account and your current organization. It acts **as you, with your role right now**: if you are demoted or removed, the token loses those rights on its next request. It never does more than you can, and the scope only narrows it. Tokens are created, listed and revoked from a signed-in session only; a token cannot manage tokens. Creating and revoking are written to the audit log (`api_token.created`, `api_token.revoked`). Every change made with a token is audited as you, with `via: api_token` and the token's id in its metadata.

Changing or resetting your password revokes all your tokens (as it ends your sessions), and so does deactivating or deleting your account. Each token is limited to 120 requests a minute (per api replica); beyond that the API and `/mcp` answer `429` with `Retry-After`. A tool call counts once, and JSON-RPC batches are refused (`400`), so one request is one call.

## Connect an agent
The endpoint is `https://<your Proreta host>/mcp` and the token goes in the `Authorization` header. For Claude Code:

```bash
claude mcp add --transport http proreta https://proreta.example.com/mcp \
  --header "Authorization: Bearer prt_REPLACE_ME"
```

Any other client needs the same two things: the URL and a `Bearer` header. Clients that only support signing in through a browser (OAuth) cannot connect yet: Proreta does not publish OAuth metadata, and answers a missing or bad token with a plain `401` and `WWW-Authenticate: Bearer`.

The server is stateless (no session to keep) and speaks the current protocol revision and the two previous ones.

## Tools
Each tool is one REST operation that accepts a token, so it behaves exactly as the API does: the same validation, roles, plan limits and error bodies. An error comes back as a tool error holding the API's problem document. A tool takes the path and query parameters of its operation by name, and a request body as `body`.

| Tool | Access | What it does |
|---|---|---|
| `listMonitors`, `getMonitor` | read | Monitors of the organization and one monitor |
| `getMonitorStats`, `listMonitorChecks`, `listMonitorIncidents` | read | Uptime figures, recent check results and incidents of a monitor |
| `listProjects`, `getProject`, `listProjectMembers` | read | Projects you can see and who is in them |
| `createProject`, `updateProject`, `deleteProject` | write | Create and rename projects; delete an empty one (the API refuses a project with monitors or channels, and the Default project) |
| `listChannels` | read | Notification channels (secrets are never returned) |
| `listStatusPages`, `getStatusPage` | read | Status pages |
| `getPermissions`, `getUsage` | read | What your role allows; plan usage and limits |
| `createMonitor` | write | Create a monitor (the `body` of the REST operation) |
| `updateMonitor` | write | Edit a monitor: only the fields sent change (the `body` of the REST operation) |
| `deleteMonitor` | write | Delete a monitor: it stops being checked and disappears from the API; its history is kept until retention |
| `pauseMonitor`, `resumeMonitor` | write | Pause or resume checks |
| `listIncidents`, `listProjectIncidents`, `getIncident`, `listIncidentEvents`, `listIncidentFollowups`, `listIncidentDeadlines`, `getIncidentStats`, `getPostmortem` | read | Incidents of the organization or a project, one incident with its timeline, follow-ups, reporting deadlines, metrics and postmortem |
| `createIncident`, `createOrganizationIncident` | write | Open a manual or security incident |
| `updateIncident`, `setIncidentStatus`, `acknowledgeIncident`, `setIncidentCommander`, `setIncidentTags` | write | Edit the details, change the status, acknowledge, set the commander and tags |
| `postIncidentEvent`, `linkIncidentMonitor`, `unlinkIncidentMonitor`, `linkIncidentProject`, `unlinkIncidentProject` | write | Post an update or note to the timeline; link monitors, and list projects as affected by an organization incident |
| `createIncidentFollowup`, `updateIncidentFollowup`, `addIncidentDeadline`, `completeIncidentDeadline`, `putPostmortem` | write | Follow-ups, reporting deadlines, and the postmortem text: an agent can draft it, for example from tickets collected in Linear or Jira |
| `listSecurityFindings`, `getSecurityFinding`, `getSecurityFindingStats`, `listFindingFollowups` | read | The security findings register |
| `createSecurityFinding`, `updateSecurityFinding`, `createFindingFollowup`, `updateFindingFollowup` | write | Add and change findings and their follow-ups |

The list is generated from the API contract ([openapi.yaml](../api/openapi.yaml)): an operation is a tool exactly when it accepts `bearerAuth`. A read token sees only the read tools. Deleting anything but a monitor or an empty project, editing channels and everything administrative stay out of reach of a token. So do the steps of an incident that a person must take: requesting and deciding approvals, access lists and organization-wide access, redacting timeline entries, archiving, publishing an incident on a status page, moving a postmortem to review or publication (the agent writes the text, a person moves it on), who is a member of a project, and the templates.

## Safety
- **Monitoring data is untrusted text.** Monitor names, URLs and check errors come from users and from the systems you monitor. The server tells the agent to treat them as data, but the agent is the last line of defence: give it a **read-only** token unless it must change things, and keep a human in the loop for write tools.
- Incidents and findings can hold sensitive detail, and everything a tool returns goes into the agent's context. A token sees only what its user may see: restricted incidents stay hidden from it as from the user, and the security findings need the user's security access. Use a person who has only the access the agent needs. An update posted to an incident's timeline with `audience` `public` appears on a status page once a person has published that incident.
- Treat a token like a password. Name each one after its use, give it the shortest expiry that works, and revoke it when the agent is retired.
- The endpoint rejects browser cross-origin requests; it is meant for agents, not pages.
