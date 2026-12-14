# Runbook: public status page

A page belongs to a project or to the organization; every project can have its own. Owners and maintainers of the project (or of the organization) configure a project page in the app (**Status page**); it shows only monitors of that project. An organization-level page is configured by organization owners and maintainers only and may show monitors of every project; people who hold only project roles do not see it. Pages created before projects are organization-level. Visitors open `https://<host>/status/<slug>`, served by the `statuspage` process (chart value `statuspage.enabled`).

## Members-only pages
A maintainer can limit a page to people signed in to Proreta (**Status page → Access**). The page then needs no password, and its internal hosts stay out of sight of everyone outside the project:
- A visitor without a session is redirected to `/login?next=/status/<slug>` and comes back after signing in (also after an OAuth sign-in).
- A project page opens for people of that project and for anyone with an organization role (which covers every project). An organization-level page opens for people with an organization role only; people who hold only project roles get a 403, like a signed-in person of another organization.
- The renderer reads the app's session cookie (`__Host-proreta_session`, or `proreta_session` with `config.cookieSecure: false`) and asks the database through `status_page_member_access`, which answers only `ok`, `forbidden` or `login`. The renderer has no session of its own and no table privileges. Access follows role changes and sign-outs within the page's normal timing (the answer is not cached).
- Such a page serves no JSON, RSS, badge or embed script, is sent with `Cache-Control: private, no-store` and `noindex`, and cannot have a password or a custom domain: the session cookie exists only on the installation's host, so a custom host would have no way to know who the visitor is. The API answers `422` on `membersOnly` while a password or a domain is set, and on `password` or the domain `host` while the page is members-only; a custom host never serves such a page whatever its rows say.
- It needs the renderer to be reachable on the same host as the app (the chart's default: one gateway for `/` and `/status/`), because the cookie is host-bound.

## Enabling it together with the db bootstrap (preferred)
On an empty or an existing database, set `database.bootstrap.enabled: true` and `statuspage.enabled: true` in one change: the sync waves run the bootstrap (-3, creates `proreta_statuspage` and adds `statuspage_url`) and the migration (-1, grants `status_page_snapshot`) before the renderer starts (0). The bootstrap does not skip while `proreta-db` lacks the status page keys, so provide the admin login for this change; afterwards it may stay on and delete the admin Secret. The two-step order below is equally valid.

## Enabling it in two steps on an existing installation
The renderer logs in as `proreta_statuspage`, which only `proretactl db bootstrap` creates, and reads its URL from the key `statuspage_url` of the Secret `proreta-db`. An installation bootstrapped before the status page existed has neither, so keep `statuspage.enabled: false` until both exist. The admin API, the settings page and the snapshots work without it; only the public page is missing.

1. Deploy the release as usual (the migrations create the status page tables and functions). Check: `kubectl --context <cluster-context> -n proreta logs job/proreta-migrate`.
2. Set `database.bootstrap.enabled: true` and sync once. The Job creates `proreta_statuspage`, adds `statuspage_password` and `statuspage_url` to `proreta-db` (existing keys are never rewritten; only key names are logged) and grants `EXECUTE` on `status_page_snapshot(text)`, `status_page_domain_lookup(text)` and `status_page_domain_allowed(text)`. The admin Secret must exist for this run (the Job does not skip while the status page keys are missing).
3. Set `statuspage.enabled: true` (and, if you like, `database.bootstrap.enabled: false`) in the same change; sync. With `secrets.statuspage.source: generate` (default) the secrets bootstrap Job creates the Secret `proreta-statuspage` (key `cookie_key`) first; with `externalSecret` create the key `secrets.statuspage.remoteKey` (property `cookie_key`, standard base64 of 32 random bytes) in your secret store before.
4. Verify: `kubectl --context <cluster-context> -n proreta get pods -l app.kubernetes.io/component=statuspage` is Ready; `curl -sI https://proreta.example.com/status/does-not-exist` answers 404 with a `Content-Security-Policy` header; publish a page and open it.

## Checking what the role may do
As a superuser on the database (read-only queries):
```sql
SELECT has_function_privilege('proreta_statuspage', 'status_page_snapshot(text)', 'EXECUTE');      -- true
SELECT has_function_privilege('proreta_statuspage', 'status_page_domain_lookup(text)', 'EXECUTE');  -- true
SELECT has_function_privilege('proreta_statuspage', 'status_page_domain_allowed(text)', 'EXECUTE'); -- true
SELECT count(*) FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace AND n.nspname = 'public'
 WHERE has_table_privilege('proreta_statuspage', c.oid, 'SELECT');                                   -- 0
```

## A page shows old data
- The renderer caches 15 s per replica; jobs rebuilds every 30 s (`proreta_jobs_housekeeping_runs_total{task="rebuild_status_pages"}`, `proreta_jobs_status_page_snapshots_total`). A configuration change is rebuilt by the api at once.
- jobs rebuilds the published pages one after another, one snapshot per page, so the run time grows with the number of published pages (the jobs log shows the duration of each run).
- jobs logs "status page snapshot rebuild failed" with the organization and page id when one page fails; the others continue.
- A suspended or deleted organization's page answers 404 (by design).

## What colours the bars
Each page has a **Colour comes from** setting (`barSource` on `PATCH /api/v1/status-pages/{id}`, `checks` by default; the form is on the page's edit view).
- **Checks.** The bars and the percentage of an HTTP or TCP monitor follow its raw check results, and the state of a component follows the monitor's current state, so one failed check can colour a day or a component before an incident opens. A heartbeat follows its incidents in both modes. This suits an internal page, where a problem should show at once.
- **Incidents.** Every monitor type follows its incidents: a component is down while one of its incidents is open and operational otherwise (paused and no-data states as before), and a day is coloured by the share of it an incident covers (a short incident can leave a day green: 99.9% and more is operational, 99% and more degraded). A monitor with **Open incidents** off or **Show its incidents on status pages** off, and an incident unpublished from this page, colour nothing, so that component stays green. The page is as sensitive as the monitor's failure threshold: a failing monitor shows once its incident opens, after that many failed checks in a row. This suits a public page.
- A manual incident published on the page with an impact colours it in both modes. An incident that was merged stays off the page; to keep its outage on the bars, publish the incident it was merged into with an impact.
- Changing the setting rebuilds the page at once (see [Timing of changes](#timing-of-changes)).

## Timing of changes
The api rebuilds a page's snapshot with every change (and when a monitor on it is paused, resumed or deleted); the renderer caches each page 15 s per replica and answers with `max-age=30`. So publishing, unpublishing, deleting and setting or removing a password apply within about a minute, not at once: a visitor or a cache may still see the previous state until then. To take a page down urgently, unpublish it and expect up to a minute.

## Addresses
A deleted page's address, and the old address after a rename, stay reserved for the organization for 30 days (`status_page_released_slugs`); the organization may reuse them, others get "This address is not available", the same answer as for an address in use. To free one early for someone else (rare, on request of the organization that released it), delete its row as `proreta_owner` with `app.tenant_id` set to that organization.

## A visitor cannot open a protected page
- Wrong passwords and 429s are counted in `proreta_statuspage_unlock_attempts_total` and `proreta_statuspage_rate_limited_total{kind="unlock"}`: 10 attempts per client (IPv4 address or IPv6 /64) and 100 wrong passwords per page per 15 minutes, per replica. When the page budget is used up, each client still has 3 wrong passwords of its own, so a visitor with the right password gets in during an attack.
- The unlock cookie `proreta_status_unlock` is signed with the cookie key (`HttpOnly`, `SameSite=Lax`, `Secure` unless `config.cookieSecure` is `false`, `Path=/status/<slug>`, 12 hours) and unlocks that one page. It has no `__Host-` prefix, because that prefix requires `Path=/`, and the page lives under a path. A sibling subdomain of the installation's host could therefore set a cookie with the same name; it cannot forge a valid one without the cookie key, so the worst it can do is make a visitor's own unlock fail until the cookie expires or is deleted.
- Changing the password signs every visitor out; so does rotating the cookie key (delete the Secret `proreta-statuspage`, sync, restart the `statuspage` Deployment). Losing the Secret has the same effect and nothing else; it can be kept with the encryption key ([back up the secrets](../install.md#back-up-the-secrets)).
- Behind a gateway the client IP comes from `X-Forwarded-For` when `config.trustedProxyHops` is the number of proxies in front (1 for one gateway, the chart default); with 0 the peer address is used, which behind a proxy makes every visitor share one limit.
- Limits trust `X-Forwarded-For` as the api does: requests without it all share one `unknown` bucket, and a pod inside the cluster can reach the `statuspage` Service directly (unless an enforced NetworkPolicy prevents it) and send a forged `X-Forwarded-For` to get a fresh bucket for every request. The limits therefore only hold for traffic through the gateway; treat them as a cost bound, not a protection against in-cluster clients.

## Projects
- A page is created in one project or in the organization and stays there; there is no move yet. The address stays unique across every organization. The plan limit (`max_status_pages`, unlimited on the `internal` plan) counts the pages of one project, and separately the organization-level pages, so every project can have its own page. A project may hold several pages once the limit is raised (plan or per-organization override): nothing else changes. `/usage` reports the fullest scope against that limit.
- Components of a project page must be monitors of that project (`422` on `items.<n>.monitorId` otherwise). When a monitor is moved to another project it is removed from the pages of its old project, and those pages are refreshed at once; organization-level pages keep it. The monitor's audit row records `statusPageComponentsRemoved`.
- A project that still has a status page is not empty: delete the page before the project.
- A page of a project the caller cannot see answers `404`, like other project data.

## Abuse
- A page shows only what its maintainers published: public names, groups, states, daily bars, generated incident titles (unless the monitor has **Show its incidents on status pages** switched off, which keeps its automatic incidents off every page while its state and bars stay, and unless a maintainer unpublished that incident from the page) and the manual or security incidents a maintainer published with their public title, public updates and public postmortem ([incident management](incidents.md#publishing-on-a-status-page)). Ask a maintainer of the organization to rename or remove a component, or unpublish the page. As a last resort the platform admin suspends the organization (its page then answers 404).
- Request floods are limited per client IP and per replica; more replicas multiply the effective limits.

## Custom domains
The renderer can serve a page at the root of a customer's own domain, such as `https://status.example.com/`, once that host is verified. Off by default. Turning it on, TLS for customer hosts, the DNS records and troubleshooting are in [custom status page domains](custom-domains.md); this section describes what the renderer does.

Settings of the `statuspage` process (environment variables):

| Variable | Meaning |
|---|---|
| `PRORETA_STATUS_PAGE_CUSTOM_DOMAINS` | `true` turns host mode on (default `false`). Off, the `Host` header is ignored and everything behaves as described above. |
| `PRORETA_STATUSPAGE_INSTALLATION_HOSTS` | Comma separated host names of the installation itself, in addition to the host of `PRORETA_PUBLIC_URL`. These keep the `/status/<slug>` routes. |
| `PRORETA_ABUSE_URL` | An `https://` URL or `mailto:` address behind the "Report abuse" link in the footer of customer-domain pages. Empty means no link, and the renderer logs a warning at startup. |
| `PRORETA_TRUSTED_PROXY_HOPS` | As before; also decides whether `X-Forwarded-Proto` is believed (for HSTS). |

With host mode on:
- A request is classified by its `Host` (lower case, port and one trailing dot removed). An installation host serves the `/status/<slug>` routes exactly as before. Any other host is looked up with `status_page_domain_lookup(host)`, which returns the slug of a verified or active domain of a published page of an active organization, and nothing else. `X-Forwarded-Host` is never read.
- On a customer host the page is at `/`, with `/status.json`, `/feed.rss`, `/badge`, `/embed.js`, `/robots.txt` and the password form posting to `/unlock`. Every link in the page, the feed, the badge and the embed script uses the request host. `/status/<slug>` is not served there.
- An unknown, unverified, failed, disabled, released or unpublished host, a suspended organization and a malformed `Host` all get the same 404.
- The unlock cookie of a customer host is `__Host-proreta_status_unlock` (`Path=/`, `Secure`, no `Domain`) and is bound to that host: it does not unlock the page on another host.
- The footer reads "Status page by Proreta" with the abuse link, and the password form carries a notice not to enter an account password. They cannot be changed from the page settings.
- `Strict-Transport-Security: max-age=31536000` (no `includeSubDomains`, no `preload`) is sent on successful answers when the request arrived over TLS: the proxy in front must set `X-Forwarded-Proto` and `PRORETA_TRUSTED_PROXY_HOPS` must count it.
- Limits, per replica: visitors are limited per client as in path mode, never together per host. Lookups of hosts not in the cache are limited per client (2 per second, burst 20) and to 50 per second in total; a refused lookup of a host seen before is answered from its last cached answer, of a host never seen with `429`. Answers are cached for 15 seconds per host, so a removed domain stops serving within about 15 seconds plus the 30 second browser cache.
- Metrics: `proreta_statuspage_requests_total{mode="path|host"}` and `proreta_statuspage_host_lookups_total{result="hit|miss|unknown|limited"}`.

Not done yet: `<link rel="canonical">` on `/status/<slug>` pointing at the page's own domain (the renderer role cannot read a page's domain; a customer-domain page already names itself as canonical).

## Not available yet
Maintenance windows, subscriptions other than RSS, translations and custom styling. For custom domains: see the end of [custom status page domains](custom-domains.md).
