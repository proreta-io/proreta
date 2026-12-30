# Documentation

Operator and contributor documentation for Proreta.

## Getting started
- [Project overview](../README.md)
- [Installation guide](install.md): prerequisites, install, upgrade, uninstall, troubleshooting
- [Installing on one server with Docker](install-docker.md): Docker Compose with PostgreSQL and TLS included, backup, restore, upgrade
- [Helm chart](../deploy/helm/proreta/README.md) and its [example values](../deploy/helm/proreta/values.example.yaml)
- [Running locally](development.md): throwaway database in Docker, all processes with `go run`, no Kubernetes
- [Contributing](../CONTRIBUTING.md): development setup, conventions, tests, migrations
- [Releasing](releasing.md): cutting a pre-release and a final release, tags, release notes, the baseline pin

## Using Proreta
- [Monitor requests](monitor-requests.md): method, headers and body of an HTTP check, the content check and the response time limit, what is stored and what is never shown
- [TCP monitors](tcp-monitors.md): checking that a host accepts connections on a port, from Proreta's cloud or inside your network
- [On-call schedule](on-call.md): day and night shifts, turns, overrides, who is on call now
- [MCP for AI agents](mcp.md): turning on `/mcp`, creating an API token, connecting an agent, the tools and their limits

## Runbooks
| Runbook | Covers |
|---|---|
| [Database bootstrap](runbooks/database-bootstrap.md) | Creating the database and roles, the bootstrap Job, manual fallback |
| [Database migrations](runbooks/migrations.md) | Writing migrations, what the tests enforce, rollouts and rollbacks |
| [Platform admin panel](runbooks/admin-panel.md) | Plans, suspension, deletion, users, members, projects, registration switch, password resets, audit |
| [Members, roles and invitations](runbooks/invitations.md) | Roles, invitation links, organization switcher, recovery |
| [Sign-in with Google and GitHub](runbooks/oauth.md) | OAuth clients, redirect URIs, Workspace domains, OAuth-only mode |
| [Open registration](runbooks/registration.md) | The registration limit per client address, Cloudflare Turnstile: keys, Content-Security-Policy, what is sent, troubleshooting |
| [Outgoing email](runbooks/email.md) | Optional SMTP, set up in Admin → Email: settings, what is sent, delivery and troubleshooting |
| [Telegram bot](runbooks/telegram-bot.md) | The one bot of the installation: setting it, linked accounts and groups, the Acknowledge button, commands, security, troubleshooting |
| [Telegram alert channels](runbooks/alerts-telegram.md) | Creating the bot, finding the chat ID, what is sent, retries, troubleshooting |
| [Webhook alert channels](runbooks/alerts-webhook.md) | What a webhook channel sends, message templates and placeholders, JSON escaping, SSRF limits, retries |
| [Specula executors](runbooks/specula.md) | Checking services inside your own network: registering, running the executor, sharing with projects, revoking |
| [Public status page](runbooks/status-page.md) | Enabling the renderer, caching, protected pages, abuse |
| [Custom status page domains](runbooks/custom-domains.md) | Status pages on a customer's own host: turning it on, TLS in front, DNS records and states, the TLS permission endpoint, `proretactl status-domains list`, the admin switch, troubleshooting |
| [Incident management](runbooks/incidents.md) | Manual and security incidents, timeline, follow-ups, postmortems, publishing on status pages, notifications, restricted visibility, findings register and reporting deadlines, metrics, limits, troubleshooting |
| [Heartbeats with Alertmanager](runbooks/heartbeat-alertmanager.md) | Watchdog heartbeats for Prometheus Alertmanager |
| [Observability](runbooks/observability.md) | Metrics, logs and suggested alert rules |
| [Self-monitoring](runbooks/self-monitoring.md) | The six shipped alert rules for Prometheus or vmalert, using them from your own alerts repository, the optional chart template, watching Proreta and Alertmanager both ways, canaries for the network of the worker |

## Releases
- [Release notes](release-notes/): what is new, breaking changes and known limitations, one file per release named by its version. The directory holds the template `X.Y.Z.md` until the first final release; until then see the [GitHub releases](https://github.com/proreta-io/proreta/releases)

## API
- [API compatibility](api.md): what is frozen from 1.0, what counts as breaking, alpha operations, deprecation

What each role may do is listed in [Roles and permissions](roles.md), generated from the code.

The API contract is [api/openapi.yaml](../api/openapi.yaml) (OpenAPI 3.0). The Go server and the web client are generated from it.
