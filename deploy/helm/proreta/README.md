# proreta Helm chart

Deploys Proreta (multi-tenant uptime monitoring): `api`, `worker`, `jobs` and `statuspage` (all from the single
`proreta-backend` image, one binary each), the `web` frontend, a database bootstrap Job, a secrets bootstrap Job, a
migration Job and a Gateway API `HTTPRoute`. Optionally ExternalSecrets, a NetworkPolicy, a PodDisruptionBudget and
ServiceMonitors. Gateway API only: no Ingress objects are created (Ingress is not supported).

**Installing:** follow [docs/install.md](../../../docs/install.md) (prerequisites, step-by-step commands, upgrade,
uninstall, troubleshooting). This page is the reference for the chart's values and behaviour.

## Prerequisites
- Kubernetes 1.29 or newer (`kubeVersion`), `amd64` or `arm64` nodes, Helm 3.
- Gateway API CRDs v1.2 or newer (standard channel), a Gateway controller, and a Gateway with an HTTPS listener that
  admits routes from the release namespace. TLS is terminated by the Gateway.
- An external PostgreSQL 16 (the version CI tests), and for the first install a login with `CREATEROLE` and `CREATEDB` (see
  [database bootstrap](../../../docs/runbooks/database-bootstrap.md)). Only the trusted extension `citext` is used.
  One PostgreSQL server hosts one Proreta installation (the role names are fixed).
- No External Secrets Operator, cert-manager, metrics-server or StorageClass is needed (no PersistentVolumeClaims).

## Install
From a git checkout; the image tag is required there:
```sh
helm upgrade --install proreta deploy/helm/proreta -n proreta -f my-values.yaml --set image.tag=<tag> --wait --timeout 10m
```
From the OCI registry. Write a minimal `my-values.yaml` (the keys of step 3 in
[docs/install.md](../../../docs/install.md#installing-from-the-oci-registry): `config.publicUrl`,
`database.host` with the bootstrap and its admin Secret, `httpRoute.parentRef`) and leave `image.tag` unset: the
packaged chart's `appVersion` is the release and is used as the image tag (a tag in your values file would override
it). Do not dump every default into your file with `helm show values`: it renders only after you fill the required
keys, and it would freeze today's defaults. Use `helm show values oci://ghcr.io/proreta-io/charts/proreta --version X.Y.Z`
as a reference only:
```sh
helm upgrade --install proreta oci://ghcr.io/proreta-io/charts/proreta --version X.Y.Z -n proreta -f my-values.yaml --wait --timeout 10m
```
`templates/NOTES.txt` prints the next steps after every install and upgrade.

## Files
- `values.yaml` generic defaults, every key commented.
- `values.example.yaml` the keys an installation usually sets (image tag, URL, Gateway, database host), each one to
  change marked `CHANGE`. Copy it and pass it with `-f`. CI renders the chart with it.
- `values.schema.json` strict validation with a title and description per key: Helm rejects a values file with an
  unknown key (for example a typo such as `database.hots`) or a malformed value and names the key.
- Images: `ghcr.io/proreta-io/proreta-backend` and `ghcr.io/proreta-io/proreta-web` (the Specula executor has its own chart and image, `proreta-specula`), tagged `X.Y.Z` for releases and
  `sha-<7 hex>` for manual test builds (`.github/workflows/release.yml`).

## Values reference

Every key is validated by `values.schema.json`; unknown keys fail the install. Free-form maps are only the
Kubernetes pass-through fields (`podAnnotations`, `podLabels`, `nodeSelector`, `tolerations`, `affinity`,
`podSecurityContext`, `securityContext`, `serviceAccount.annotations`, `serviceMonitor.labels`) and the
`*.env` lists of EnvVar objects. `<fullname>` is the release name, or `<release>-proreta` when the release name does
not contain `proreta` (`fullnameOverride` replaces it).

| Key | Default | Description |
|---|---|---|
| `nameOverride`, `fullnameOverride` | `""` | Replace the chart name / the full base name of every resource. |
| `image.repository` | `ghcr.io/proreta-io/proreta-backend` | Backend image. |
| `image.tag` | `""` | `X.Y.Z` (no `v`) or `sha-<7 hex>`. Empty: the chart's `appVersion` (packaged chart only; required from a git checkout). |
| `image.digest`, `web.image.digest` | `""` | Optional content digest, `sha256:<64 hex>`, of the backend / web image. When set it replaces the tag in the image reference (`repository@digest`). The two images have different digests, so set both. |
| `image.pullPolicy` | `IfNotPresent` | Pull policy of every container. |
| `imagePullSecrets` | `[]` | Pull secrets for a private registry, `[{name: ...}]`. |
| `config.publicUrl` | `""` | **Required.** The https URL users open, no trailing slash. `http://` is accepted only for `localhost`, `127.0.0.1` and `[::1]` (local trial) and then needs `config.cookieSecure: false`. Its host is the default of `httpRoute.hostnames`. |
| `config.logLevel` | `info` | `PRORETA_LOG_LEVEL`. |
| `config.adminPort` | `9090` | Health and metrics port of the backend pods. |
| `config.sessionTTL`, `config.cookieSecure` | `24h`, `true` | Session lifetime; `Secure` cookies (keep `true`; `false` only with an `http://localhost` `config.publicUrl`, the api and statuspage refuse to start otherwise). |
| `config.trustedProxyHops` | `1` | Trusted proxies in front of the api: `1` for the Gateway of `httpRoute`, `0` only when nothing is in front. |
| `config.registrationEnabled` | `false` | Self-service creation of organizations (addresses are verified by email only when the platform admin turns that on in Admin, Email, and nothing requires it unless the platform admin also turns on "Require a verified email"). The platform admin can override it under Admin, Registration without a redeploy; this is then only the initial value and the fallback. |
| `config.turnstileSiteKey` | `""` | Site key of a Cloudflare Turnstile widget. Set: a registration by password without an invitation needs a Turnstile token. Needs `secrets.turnstile` and a changed Content-Security-Policy in your proxy: [docs/runbooks/registration.md](../../../docs/runbooks/registration.md). |
| `config.passwordLoginEnabled` | `true` | `false`: password form for the platform admin only; needs an OAuth provider. |
| `config.mcpEnabled` | `false` | `true`: serves the MCP endpoint `/mcp` (agents use an API token) and adds an `Exact /mcp` rule to the HTTPRoute. API tokens work with it off. |
| `config.blockedCIDRs` | `[]` | Extra ranges the SSRF guard refuses (cluster and VPC CIDRs). |
| `database.secretName` | `""` | Secret with the connection URLs. Empty: `<fullname>-db`. |
| `database.host` | `""` | PostgreSQL host; required when `database.bootstrap.enabled`. |
| `database.port`, `database.name`, `database.sslmode` | `5432`, `proreta`, `require` | Server port, database name, libpq `sslmode` (`verify-full` for a verified connection). |
| `database.tlsCA.existingSecret`, `.key` | empty, `ca.crt` | Secret with the PEM CA bundle of the database server (RDS, Cloud SQL, a private CA). Mounted in every pod and Job that connects and passed as `PGSSLROOTCERT`; needed for `verify-ca` / `verify-full` when the CA is not in the system store. |
| `database.bootstrap.enabled` | `false` | Run the database bootstrap hook Job. It skips itself once the database is set up, so it may stay on. |
| `database.bootstrap.force` | `false` | Run the full bootstrap even if the database looks ready (password rotation, a new role). Needs the admin Secret. |
| `database.bootstrap.adminSecret.existingSecret` | `""` | Secret in the namespace with the server admin login. |
| `database.bootstrap.adminSecret.remoteKey` | `proreta/db-admin` | With External Secrets and no `existingSecret`: the remote secret. |
| `database.bootstrap.adminSecret.usernameKey`, `.passwordKey` | `username`, `password` | Keys of the login in that Secret (properties of the remote secret). |
| `database.bootstrap.backoffLimit`, `.activeDeadlineSeconds`, `.ttlSecondsAfterFinished`, `.resources` | `2`, `300`, `600`, 50m/64Mi | Job settings. |
| `secrets.admin.source`, `.login`, `.remoteKey` | `generate`, `admin`, `proreta/admin` | Platform admin Secret `<fullname>-admin`. |
| `secrets.crypto.source`, `.keyId`, `.remoteKey` | `generate`, `k1`, `proreta/crypto` | Encryption key Secret `<fullname>-crypto`. |
| `speculagw.enabled`, `.replicas`, `.httpPort`, `.lateAlertAfter`, `.resources` | `false`, `2`, `8080`, `10m` | The [Specula](../../../docs/runbooks/specula.md) gateway: executors in customer networks call it at `httpRoute.speculaPathPrefix` (`/specula/v1`). It uses the worker database role and `secrets.request`. The executor itself is the separate chart [proreta-specula](../proreta-specula/README.md). |
| `secrets.request.source`, `.keyId`, `.remoteKey` | `generate`, `r1`, `proreta/request` | Request key Secret `<fullname>-request`: seals the header values and bodies of monitor requests. |
| `secrets.statuspage.source`, `.remoteKey` | `generate`, `proreta/statuspage` | Status page cookie key Secret `<fullname>-statuspage`. |
| `secrets.oauth.existingSecret`, `.remoteKey` | `""`, `proreta/oauth` | OAuth client credentials. |
| `secrets.turnstile.existingSecret`, `.remoteKey` | `""`, `proreta/turnstile` | Secret key of the Turnstile widget, key `secret_key`. Your own Secret, or with `externalSecrets.enabled` the ExternalSecret `<fullname>-turnstile`. |
| `secrets.bootstrap.backoffLimit`, `.activeDeadlineSeconds`, `.ttlSecondsAfterFinished`, `.resources` | `2`, `300`, `600`, 50m/96Mi | Secrets bootstrap Job settings. |
| `oauth.google.enabled`, `oauth.github.enabled` | `false` | Sign-in providers. |
| `oauth.allowedDomains` | `[]` | Google Workspace domains organizations may claim. |
| `externalSecrets.enabled` | `false` | Render ExternalSecrets (needs the operator). |
| `externalSecrets.secretStoreRef.kind`, `.name` | `ClusterSecretStore`, `""` | The store; the name is required when enabled. |
| `externalSecrets.apiVersion`, `.refreshInterval`, `.creationPolicy` | `external-secrets.io/v1`, `"0"`, `Owner` | ExternalSecret settings. |
| `podAnnotations`, `podLabels`, `nodeSelector`, `tolerations`, `affinity` | empty | Applied to every pod. |
| `podSecurityContext`, `securityContext` | restricted profile | Pod and container security contexts. Free-form maps: overriding them can break the restricted Pod Security profile. |
| `strategy.rollingUpdate` | `maxSurge: 1`, `maxUnavailable: 0` | Rollout of every Deployment. |
| `revisionHistoryLimit`, `terminationGracePeriodSeconds` | `3`, `35` | Deployment defaults. |
| `serviceAccount.annotations` | `{}` | Annotations of the workload ServiceAccounts (not the bootstrap ones). |
| `serviceAccount.bootstrapAnnotations` | `{}` | Annotations of the two bootstrap ServiceAccounts, which do not inherit `serviceAccount.annotations`. |
| `api.replicas`, `.httpPort`, `.resources`, `.env`, `.service.port` | `2`, `8080`, 50m/96Mi, `[]`, `8080` | API Deployment. |
| `api.terminationGracePeriodSeconds` | unset | Overrides the top-level value. |
| `worker.replicas`, `.resources`, `.env`, `.terminationGracePeriodSeconds` | `2`, 50m/96Mi, `[]`, `45` | Worker Deployment. |
| `worker.claimBatch`, `.concurrency`, `.tenantConcurrency`, `.hostConcurrency` | `100`, `50`, `5`, `2` | Check scheduling limits. |
| `worker.location` | `default` | Probe location whose checks the worker runs (the database is seeded with `default`). |
| `worker.canaryUrls` | `[]` | https URLs of at least 2 different hosts. The worker drops network failures of checks while none of them answers: [docs/runbooks/self-monitoring.md](../../../docs/runbooks/self-monitoring.md#5-optional-canaries-for-the-network-of-the-worker). |
| `jobs.replicas`, `.resources`, `.env`, `.terminationGracePeriodSeconds` | `1` (0 or 1), 25m/64Mi, `[]`, `45` | Alert and email delivery and housekeeping. |
| `statuspage.enabled`, `.replicas`, `.httpPort`, `.resources`, `.env`, `.service.port` | `true`, `1`, `8080`, 10m/48Mi, `[]`, `8080` | Public status page renderer at `/status`. |
| `statuspage.customDomains.enabled` | `false` | Status pages on a customer's own domain. Off: nothing below is rendered and the chart is unchanged. Needs `statuspage.enabled` and `cnameTarget`. |
| `statuspage.customDomains.cnameTarget` | `""` | **Required when enabled.** The host customers point their CNAME at (lowercase, no trailing dot). |
| `statuspage.customDomains.installationHosts` | `[]` | Host names that keep `/status/<slug>` (empty: `httpRoute.hostnames` without wildcards, then the host of `config.publicUrl`). |
| `statuspage.customDomains.abuseUrl` | `""` | https URL or `mailto:` of the "Report abuse" link on customer domains. Optional; empty prints a warning at install. |
| `statuspage.customDomains.dns.resolver`, `.timeout` | `""`, `3s` | Resolver (`ip` or `ip:port`) and per-lookup timeout (500ms to 10s) of the verification job. |
| `statuspage.customDomains.tlsAsk.enabled`, `.port` | `false`, `9091` | Internal endpoint a TLS proxy asks before it requests a certificate: its own listener, container and Service port `tls-ask` of the statuspage pods, never in an HTTPRoute. Needs `secrets.tlsAsk`. |
| `statuspage.customDomains.tlsAsk.proxy.namespace`, `.podSelector` | `""`, `{}` | With `networkPolicy.enabled`: the only sources admitted to the ask port (a second NetworkPolicy, `<fullname>-tls-ask`, selecting the statuspage pods). Required when both are enabled. |
| `statuspage.customDomains.httpRoute.enabled`, `.hostnames`, `.parentRef.*` | `false`, `[]`, `name` required | A second HTTPRoute `<fullname>-customer-hosts` for customer hosts your own Gateway terminates: every path of those hosts goes to the statuspage Service. Hostnames must not include an installation host. |
| `secrets.tlsAsk.existingSecret`, `.remoteKey` | `""`, `proreta/statuspage-ask` | Token of the ask endpoint, key `token` (at least 32 characters of letters, digits and `. _ ~ -`). Your own Secret, or with `externalSecrets.enabled` the ExternalSecret `<fullname>-statuspage-ask`. Not generated by the chart. |
| `web.enabled`, `.replicas`, `.httpPort`, `.resources`, `.env`, `.service.port` | `true`, `2`, `8080`, 10m/32Mi, `[]`, `8080` | Web app at `/`. `httpPort` must be the port nginx listens on (8080). |
| `web.image.repository`, `.tag` | `ghcr.io/proreta-io/proreta-web`, `""` | Web image; the tag defaults to the backend tag. |
| `migration.hookPhase` | `Sync` | ArgoCD hook phase of the migrate Job (`PreSync` only without the database bootstrap). |
| `migration.backoffLimit`, `.activeDeadlineSeconds`, `.ttlSecondsAfterFinished`, `.resources` | `2`, `600`, `3600`, 25m/64Mi | Migrate Job settings. |
| `httpRoute.enabled` | `true` | Render the HTTPRoute. |
| `httpRoute.hostnames` | `[]` | Host names; empty: the host of `config.publicUrl`. |
| `httpRoute.parentRef.name` | `""` | **Required when `httpRoute.enabled`.** Your Gateway. |
| `httpRoute.parentRef.namespace`, `.sectionName` | `""`, `""` | Gateway namespace (empty: the release namespace); listener (empty: every listener that admits the route). |
| `httpRoute.apiPathPrefix`, `.apiRequestTimeout`, `.statusPathPrefix` | `/api`, `60s`, `/status` | Routing rules (`statusPathPrefix` is fixed). The status page route times out after 15 s, the Specula route (`httpRoute.speculaPathPrefix`, fixed `/specula/v1`, only with `speculagw.enabled`) after 30 s, the web route after 15 s. |
| `networkPolicy.enabled` | `false` | Ingress NetworkPolicy. |
| `networkPolicy.gatewayNamespace` | `""` | Namespace of the Gateway's proxy pods; empty: `httpRoute.parentRef.namespace`, else the release namespace. Only this namespace is admitted to the HTTP ports (api, web, statuspage, Specula gateway). A TLS proxy in another namespace (`tlsAsk.proxy.namespace`) is admitted to the ask port only, so it cannot forward customer traffic to the status page while `networkPolicy.enabled` is on; until a separate value exists, set `gatewayNamespace` to the proxy's namespace (it then also reaches the api and web ports) or leave the policy off. |
| `networkPolicy.monitoringNamespace` | `monitoring` | Namespace allowed to scrape the admin port. |
| `serviceMonitor.enabled`, `.interval`, `.path`, `.labels` | `false`, `30s`, `/metrics`, `{}` | Prometheus Operator ServiceMonitor. |
| `prometheusRule.enabled`, `.labels`, `.interval`, `.jobSelector` | `false`, `{}`, `""`, `""` | Prometheus Operator PrometheusRule with the six base alert rules of `alerts/proreta-rules.yaml`; `jobSelector` is the job label regex for `ProretaTargetDown`, empty: the metrics Services of the release. See [self-monitoring](../../../docs/runbooks/self-monitoring.md). |
| `pdb.enabled`, `.maxUnavailable` | `true`, `1` | One PodDisruptionBudget per component (api, worker, web, statuspage, speculagw) that runs more than one replica; none for a single replica, where it would block every node drain. |
| `topologySpread.enabled`, `.topologyKey`, `.maxSkew`, `.whenUnsatisfiable` | `true`, `kubernetes.io/hostname`, `1`, `ScheduleAnyway` | Spread the replicas of each component over nodes; `ScheduleAnyway` only prefers it, so a single-node cluster still works. |

Fixed by the chart, not values: the container commands (`/app/api`, `/app/worker`, `/app/jobs`,
`/app/statuspage`, `/app/migrate`, `/app/proretactl db bootstrap`, `/app/proretactl secrets bootstrap`), the keys of the
database Secret each workload reads (below) and the database role names.

## Image tag
`image.tag` defaults to the chart's `appVersion`. A chart packaged by the release workflow carries the release
version there (`helm package --app-version X.Y.Z`); the chart in a git checkout has the placeholder `0.0.0`, so there
`image.tag` is required and rendering fails without it. Pick
- a release version, for example `1.2.3` (the Git tag is `v1.2.3`, the image tag has no `v`), or
- a manual test build of one commit (release workflow run by hand): `sha-` plus the first 7 hex digits of the commit, for example `sha-1a2b3c4`. To test a build of the whole release path, push a pre-release tag `vX.Y.Z-rc.N`.

To pin the images by content instead of by tag, set `image.digest` and `web.image.digest` (`docker buildx imagetools inspect ghcr.io/proreta-io/proreta-backend:X.Y.Z` prints the `Digest:`). The digest takes precedence over the tag in the pod image reference; the tag is still used for labels. Verify the digest against the release attestation first (`docs/install.md`).

`web.image.tag` defaults to the backend tag. When you publish the images from a fork, GitHub creates the ghcr
packages as private on the first push: set each package's visibility to public (package settings on GitHub) after
the first release, or set `imagePullSecrets`.

## Render / lint

```sh
bash scripts/validate-chart.sh   # every value combination, helm lint --strict, invariants, kubeconform
helm lint --strict deploy/helm/proreta -f deploy/helm/proreta/values.example.yaml --set image.tag=sha-0000000
helm template proreta deploy/helm/proreta -n proreta -f deploy/helm/proreta/values.example.yaml --set image.tag=sha-0000000
```

`values.schema.json` rejects, among others, unknown keys, a `config.publicUrl` that is not https (except `http://` on localhost, which needs `config.cookieSecure: false`) or ends with a slash,
a `config.registrationEnabled` that is not a boolean, an admin login outside 3-254 of `[a-z0-9._@+-]`,
`externalSecrets.enabled` without a store and a workload without `resources.requests` and `resources.limits`. The
templates additionally fail with a message for a missing image tag, a missing `config.publicUrl`, a missing
`httpRoute.parentRef.name`, a database bootstrap without `database.host` or without an admin login source, OAuth
without a credentials source, External Secrets without a store name and an `externalSecret` source while
`externalSecrets.enabled` is false. `scripts/check-rendered-chart.py` asserts the invariants listed under
"Environment per workload" and "Hardening" on every render, including the Pod Security Standard "restricted"
profile and the hook order.

## Environment per workload

Source of truth: `backend/internal/platform/config/config.go`. Secret names below are for the release `proreta`.

| Variable | api | worker | jobs | migrate | db-bootstrap |
|---|---|---|---|---|---|
| `PRORETA_LOG_LEVEL` | x | x | x | x | x |
| `PRORETA_ADMIN_ADDR`, `PRORETA_DATABASE_URL` (`api_url` / `worker_url`) | x | x | x | | |
| `PRORETA_ENCRYPTION_KEYS`, `PRORETA_ENCRYPTION_ACTIVE_KEY_ID` (`proreta-crypto`) | x | **never** | x | | |
| `PRORETA_REQUEST_KEYS`, `PRORETA_REQUEST_ACTIVE_KEY_ID` (`proreta-request`) | x | x | | | |
| `PRORETA_ADMIN_LOGIN`, `PRORETA_ADMIN_PASSWORD_HASH` (`proreta-admin`) | x | **never** | **never** | | |
| `PRORETA_HTTP_ADDR`, `PRORETA_SESSION_TTL`, `PRORETA_COOKIE_SECURE`, `PRORETA_TRUSTED_PROXY_HOPS` (`config.trustedProxyHops`: number of trusted proxies in front of the api, default `1` for the gateway; `0` only with nothing in front) | x | | | | |
| `PRORETA_REGISTRATION_ENABLED` (`config.registrationEnabled`, default `false` in the chart and in the binary; self-service creation of new organizations) | x | | | | |
| `PRORETA_TURNSTILE_SITE_KEY` (`config.turnstileSiteKey`), `PRORETA_TURNSTILE_SECRET_KEY` (`secrets.turnstile.existingSecret` or `proreta-turnstile`), only with a site key | x | **never** | **never** | | |
| `PRORETA_PASSWORD_LOGIN_ENABLED` (`config.passwordLoginEnabled`, default `true`, `false` keeps the password form for the platform admin only and needs an OAuth provider) | x | | | | |
| `PRORETA_MCP_ENABLED` (`config.mcpEnabled`, default `false`; serves `/mcp`) | x | | | | |
| `PRORETA_OAUTH_ALLOWED_DOMAINS` (`oauth.allowedDomains`, only rendered when non-empty; the Workspace domains organizations may claim) | x | | | | |
| `PRORETA_OAUTH_GOOGLE_CLIENT_ID`/`_SECRET`, `PRORETA_OAUTH_GITHUB_CLIENT_ID`/`_SECRET` (`secrets.oauth.existingSecret` or `proreta-oauth`, only for providers enabled in `oauth.*.enabled`) | x | **never** | **never** | | |
| `PRORETA_PUBLIC_URL` (`config.publicUrl`, required; also set on the statuspage Deployment, see below) | x | | x | | |
| `PRORETA_BLOCKED_CIDRS` (`config.blockedCIDRs`, only rendered when non-empty) | x | x | x | | |
| `PRORETA_WORKER_CLAIM_BATCH`, `_CONCURRENCY`, `_TENANT_CONCURRENCY`, `_HOST_CONCURRENCY` | | x | | | |
| `PRORETA_WORKER_LOCATION` (`worker.location`, default `default`) | | x | | | |
| `PRORETA_WORKER_CANARY_URLS` (`worker.canaryUrls`, only rendered when non-empty) | | x | | | |
| `PRORETA_MIGRATE_DATABASE_URL` (`owner_url`) | | | | x | |
| `PRORETA_BOOTSTRAP_*` (`database.*` and the admin login) | | | | | x |

The `statuspage` Deployment (`statuspage.enabled`) gets exactly `PRORETA_LOG_LEVEL`,
`PRORETA_ADMIN_ADDR`, `PRORETA_DATABASE_URL` (key `statuspage_url`, role `proreta_statuspage`), `PRORETA_PUBLIC_URL`,
`PRORETA_HTTP_ADDR`, `PRORETA_COOKIE_SECURE`, `PRORETA_TRUSTED_PROXY_HOPS` and `PRORETA_STATUSPAGE_COOKIE_KEY`
(Secret `proreta-statuspage`, key `cookie_key`; generated by the secrets bootstrap Job or read from
`secrets.statuspage.remoteKey`): never encryption keys, admin credentials or SSRF settings. The HTTPRoute sends
`/status` to it; `/api` and `/` are unchanged. `scripts/check-rendered-chart.py` asserts all of this.

With `statuspage.customDomains.enabled` each process gets only the variables it reads (all of them need `PRORETA_STATUS_PAGE_CUSTOM_DOMAINS=true`):

| Variable | Value | api | jobs | statuspage |
|---|---|---|---|---|
| `PRORETA_STATUS_PAGE_CUSTOM_DOMAINS` | `true` | x | x | x |
| `PRORETA_STATUSPAGE_CNAME_TARGET` | `cnameTarget` | x | x | |
| `PRORETA_STATUSPAGE_INSTALLATION_HOSTS` | `installationHosts` or the default | x | | x |
| `PRORETA_DNS_RESOLVER` (only when set), `PRORETA_DNS_TIMEOUT` | `dns.*` | | x | |
| `PRORETA_ABUSE_URL` | `abuseUrl`, only when set | | | x |
| `PRORETA_STATUSPAGE_TLS_ASK_ADDR`, `PRORETA_STATUSPAGE_TLS_ASK_TOKEN` | `:<tlsAsk.port>`, Secret `secrets.tlsAsk` key `token`; only with `tlsAsk.enabled` | | | x |

`config.trustedProxyHops` applies to the statuspage as before: set it to the number of proxies in front of the Service that carries customer traffic (`1` for one proxy or Gateway).

The secrets bootstrap Job gets only `PRORETA_LOG_LEVEL` and `PRORETA_SECRETS_*` (modes, admin login,
Secret names, key id): no database URL and no database admin login.

Only the migrate Job reads `owner_url`.

## Hardening and resources

- Every pod meets the Pod Security Standard **restricted** profile (the namespace can enforce it): non-root (UID
  65532), read-only root filesystem, `allowPrivilegeEscalation: false`, drop ALL capabilities, seccomp
  `RuntimeDefault`, only `emptyDir` volumes; no `hostNetwork`, `hostPort` or privileged containers.
- ServiceAccount tokens: only the two bootstrap Jobs mount one (they create Secrets); every other ServiceAccount and
  pod sets `automountServiceAccountToken: false`.
- Graceful shutdown: `terminationGracePeriodSeconds` 45 for worker and jobs (in-flight checks and sends finish), 35
  for the others. On Kubernetes 1.30 or newer the pods that serve requests (api, statuspage, speculagw, web) wait 5
  seconds before they stop, so that no request reaches a closed port; rolling updates use `maxSurge: 1`, `maxUnavailable: 0`.
- Probes: api, worker, jobs and statuspage use `/healthz` (liveness) and `/readyz` (readiness) on the admin port; web
  uses `/healthz` on its `http` port (served by nginx itself). Web mounts only `/tmp` (emptyDir) because
  `web/nginx.conf` keeps the pid and temp files there.
- Requests (cpu/memory): api 50m/96Mi, worker 50m/96Mi, jobs 25m/64Mi, web 10m/32Mi, statuspage 10m/48Mi (limit
  192Mi: one 64 MiB argon2id password check at a time); memory limits are 3-4x. With the default replicas the memory
  requests stay around 0.5Gi. Sizing and scaling per component: [docs/install.md](../../../docs/install.md#sizing).
  `jobs.replicas` may only be 0 or 1.
- No Service is of type `LoadBalancer` or `NodePort`: traffic enters through your Gateway only.
- Optional and off: `serviceMonitor` and `prometheusRule` (need the Prometheus Operator CRDs), `networkPolicy`. On by default: `pdb` (components with more than one replica) and `topologySpread` (`ScheduleAnyway`).
- Routing: `/api` goes to the api (60 s request timeout), `/status` to the statuspage (15 s), `/specula/v1` to the Specula gateway when `speculagw.enabled` (30 s), `/` to the web when `web.enabled` (15 s).
- Database connections: the pools (`PRORETA_DATABASE_MAX_CONNS`: api 6, worker 5, jobs 10, statuspage 5, Specula gateway 10, per replica) must fit the role limits the bootstrap sets (`proreta_api` 20, `proreta_worker` 20 shared by worker, jobs and the gateway, `proreta_statuspage` 10, `proreta_owner` 3) and the server's `max_connections`. Details: [docs/install.md](../../../docs/install.md#sizing).

## Secrets

The default install needs no External Secrets Operator: everything is generated in the cluster or comes from a
Secret you create. `externalSecrets.enabled` is `false` by default; set it to `true` (with
`externalSecrets.secretStoreRef.name`) to read any of the Secrets below from your secret store instead.

Workloads always read `<fullname>-admin` (`login`, `password_hash`), `<fullname>-crypto` and `<fullname>-request` (`keys`,
`active_key_id`). `secrets.admin.source`, `secrets.crypto.source` and `secrets.request.source` choose, per Secret, who creates them:

- `generate` (default): the secrets bootstrap hook Job (`/app/proretactl secrets bootstrap`) creates the Secret
  in the cluster when it is absent and never overwrites it (an incomplete existing Secret fails the Job).
  - admin: login `secrets.admin.login` (default `admin`, stored under the key `login`), a random password whose
    argon2id hash goes to `<fullname>-admin`; the plaintext goes ONCE to `<fullname>-admin-initial`
    (`login`, `password`). Read it and log in: the first sign-in asks for a new password. Then delete
    `<fullname>-admin-initial` (always safe, nothing reads it; its password no longer works). It is never recreated.
  - crypto: one random 32-byte key with id `secrets.crypto.keyId` (default `k1`). It lives only in the cluster;
    deleting the namespace loses it (it encrypts the Slack webhook URLs, the Telegram bot tokens and the SMTP password, which can be re-entered, and the queued emails, which are lost with it). Export it first: [docs/install.md](../../../docs/install.md#back-up-the-secrets).
  - request: one random 32-byte key with id `secrets.request.keyId` (default `r1`) in `<fullname>-request`. The api
    seals the header values and bodies of monitor requests with it and the worker opens them; the worker holds no
    other key. Losing it loses those stored values (they can be entered again).
- `externalSecret`: an ExternalSecret (`externalSecrets.secretStoreRef`, wave -2) materialises it. Needs
  `externalSecrets.enabled: true`; rendering fails otherwise.

OAuth client credentials (only when a provider in `oauth` is enabled), keys `google_client_id`,
`google_client_secret`, `github_client_id`, `github_client_secret` (only those of enabled providers), from either
- a Secret you create in the namespace, named in `secrets.oauth.existingSecret` (no External Secrets needed), or
- the ExternalSecret `<fullname>-oauth` read from `secrets.oauth.remoteKey` (needs `externalSecrets.enabled`).
Rendering fails when neither is configured. See [docs/runbooks/oauth.md](../../../docs/runbooks/oauth.md).

| Remote key (External Secrets only) | Properties | K8s Secret |
|---|---|---|
| `secrets.admin.remoteKey` (`proreta/admin`) | `login`, `password_hash` | `<fullname>-admin` |
| `secrets.crypto.remoteKey` (`proreta/crypto`) | `keys` (JSON string), `active_key_id` | `<fullname>-crypto` |
| `secrets.request.remoteKey` (`proreta/request`) | `keys` (JSON string), `active_key_id` | `<fullname>-request` |
| `secrets.statuspage.remoteKey` (`proreta/statuspage`) | `cookie_key` | `<fullname>-statuspage` |
| `secrets.oauth.remoteKey` (`proreta/oauth`, when `secrets.oauth.existingSecret` is empty) | `google_client_id`, `google_client_secret`, `github_client_id`, `github_client_secret` (only those of enabled providers) | `<fullname>-oauth` |
| `secrets.turnstile.remoteKey` (`proreta/turnstile`, when `config.turnstileSiteKey` is set and `secrets.turnstile.existingSecret` is empty) | `secret_key` | `<fullname>-turnstile` |
| `database.bootstrap.adminSecret.remoteKey` (`proreta/db-admin`, when `database.bootstrap.adminSecret.existingSecret` is empty) | `usernameKey`, `passwordKey` (default `username`, `password`) | `<database Secret>-admin` (hook, deleted after success) |

The secrets Job (`<fullname>-secrets-bootstrap`, rendered when any source is `generate`) has its own ServiceAccount
with an API token and a Role limited to `create` on secrets and `get,update,patch` on exactly `<fullname>-admin`,
`<fullname>-admin-initial`, `<fullname>-crypto`, `<fullname>-request` (and `<fullname>-statuspage`). It has no database credentials, so
unlike the database bootstrap it stays enabled. Admin password reset: delete `<fullname>-admin` (and
`<fullname>-admin-initial` if still there), run the upgrade again and restart the api. The api applies the hash of
`<fullname>-admin` only when the admin never changed its password in the app, or when the hash is a new one; a restart
with the same hash keeps a password chosen in the app.

### The database Secret

All backend pods read their connection URL from one Secret, `database.secretName` (default `<fullname>-db`, so two
releases in one namespace never share it). It is NOT an ExternalSecret and NOT managed by Helm/ArgoCD: the
database bootstrap Job creates it at runtime. Its keys are fixed, not values:

| Key | Read by |
|---|---|
| `api_url` | api (`PRORETA_DATABASE_URL`) |
| `worker_url` | worker and jobs (`PRORETA_DATABASE_URL`; jobs claims through `SECURITY DEFINER` functions) |
| `statuspage_url` | statuspage (`PRORETA_DATABASE_URL`) |
| `owner_url` | the migrate Job only (`PRORETA_MIGRATE_DATABASE_URL`) |
| `owner_password`, `api_password`, `worker_password`, `statuspage_password` | nobody (kept for rotation) |

With `database.bootstrap.enabled=false` the chart still renders and the migrate Job and workloads assume the
Secret already exists: either from an earlier bootstrap, or one you created yourself with those keys (set
`database.secretName` to its name). `helm uninstall` leaves it and the generated Secrets in place.

## Database bootstrap hook (`database.bootstrap`)

When `database.bootstrap.enabled=true` (on in `values.example.yaml` for the first install), a hook Job runs
`/app/proretactl db bootstrap` before the migration: it connects to `database.host`:`database.port` (`sslmode`
`database.sslmode`), creates the database `database.name` and the roles (`proreta_owner`, `proreta_api`,
`proreta_worker`, `proreta_statuspage`) and the database Secret. It reads the database server admin login (keys
`database.bootstrap.adminSecret.usernameKey` and `.passwordKey`, default `username` and `password`) from either
- a plain Secret you create in the namespace, named in `database.bootstrap.adminSecret.existingSecret` (the default
  way, no External Secrets Operator needed; you may delete it after the first install), or
- with `externalSecrets.enabled`, a short-lived ExternalSecret `<database Secret>-admin`
  (`database.bootstrap.adminSecret.remoteKey`, default `proreta/db-admin`, deleted after success).
Rendering fails when neither is configured. The Job references the admin Secret as optional, so a pod starts
without it; it fails with a clear message only when it needs the login (see below).

It uses a dedicated ServiceAccount `<fullname>-db-bootstrap` (one of the two in the chart with an API token
mounted), limited by a Role (`create` on secrets; `get,update,patch` only on the database Secret).

The role names are fixed, so one PostgreSQL server hosts one Proreta installation: a second installation on the
same server would reset the role passwords of the first.

The Job skips itself, exits 0 and does not read the admin login when all of these hold: the database Secret exists
with every password and current URLs, `proreta_owner` connects to the database with the password from it, and the
table `goose_db_version` exists (bootstrap is only needed before the first migration). A Secret left over from an
earlier database therefore does not skip: the owner login or the migration table is missing there. In every other
case it runs the full, idempotent bootstrap, which needs the admin login; without one the Job fails with
`the database is not ready and no database admin login is available`. `database.bootstrap.force: true`
(`PRORETA_BOOTSTRAP_FORCE`) always runs the full bootstrap, for a password rotation or a new role; turn it off
afterwards.

The recommended practice is still to delete the admin Secret after the first install, because it is the database
server admin login. Doing so no longer requires turning `database.bootstrap.enabled` off first.

## Install order (Helm hooks and ArgoCD sync waves)

The bootstrap and migration Jobs are Helm `pre-install,pre-upgrade` hooks and, with the same numbers, ArgoCD `Sync`
hooks with waves, so plain Helm and ArgoCD run the same order and the very first install works. ArgoCD takes the hook
phase and wave from its own annotations but adds the Helm delete policies to its own: with either tool the hook
ServiceAccounts, Roles and RoleBindings are deleted after a successful run (harmless, they are recreated by the next
run, and it reduces standing privileges), while the Jobs stay until the next run or their TTL.

| Weight / wave | Resources (release `proreta`) |
|---|---|
| -4 | `proreta-db-admin` ExternalSecret (External Secrets only), db and secrets bootstrap ServiceAccount/Role/RoleBinding |
| -3 | `proreta-db-bootstrap` and `proreta-secrets-bootstrap` Jobs |
| -2 | migrate ServiceAccount; ArgoCD also applies the `proreta-admin` / `proreta-crypto` / `proreta-statuspage` / `proreta-oauth` / ExternalSecrets here (with Helm they are ordinary resources) |
| -1 | `proreta-migrate` Job |
| 0 | workloads (api, worker, jobs, statuspage, web), Services, HTTPRoute |

Helm waits for each Job to complete and fails the install or upgrade when one fails or exceeds `--timeout`; the
hook ServiceAccounts and Roles are deleted after all hooks succeeded, the finished Jobs remain until
`ttlSecondsAfterFinished` so their logs stay readable. `migration.hookPhase=PreSync` (ArgoCD only) is available only
with `database.bootstrap.enabled=false` (rendering fails otherwise) and would run the Job before the ExternalSecrets
exist on a first sync.

## Notes

- `imagePullSecrets` is empty by default: the published images are meant to be public (a fork must make its ghcr
  packages public after the first release); set it for a private registry or mirror.
- `networkPolicy` (off by default) admits ingress to the api, web and statuspage ports only from the namespace
  `networkPolicy.gatewayNamespace` (where your Gateway's proxy pods run; empty: `httpRoute.parentRef.namespace`, else
  the release namespace) and to the admin port only from `networkPolicy.monitoringNamespace`. Some controllers run the
  proxies outside the Gateway's namespace (Envoy Gateway: in the controller's namespace by default); set
  `gatewayNamespace` explicitly then. Egress stays open because checks reach arbitrary targets. It protects only when
  the cluster CNI enforces NetworkPolicy.
- `serviceMonitor` is off by default (needs the Prometheus Operator CRDs).
- The worker must never use `hostNetwork`. The node metadata endpoint (169.254.169.254) must be unreachable from
  pods; block it yourself on clouds where the platform does not, and add the cluster and VPC CIDRs to
  `config.blockedCIDRs`.
