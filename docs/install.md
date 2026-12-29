# Installing Proreta on Kubernetes

To install on one server without Kubernetes, see [Installing with Docker](install-docker.md).

This guide takes you from an empty namespace to a working installation with the Helm chart in [deploy/helm/proreta](../deploy/helm/proreta/README.md). It assumes you have a Kubernetes cluster with Gateway API and a PostgreSQL server, and nothing else from this project.

Contents: [Prerequisites](#prerequisites) · [Install](#install) · [After installing](#after-installing) · [Upgrade](#upgrade) · [Uninstall](#uninstall) · [Sizing](#sizing) · [Troubleshooting](#troubleshooting)

## Prerequisites

### Kubernetes
- **Kubernetes 1.29 or newer** (the chart's `kubeVersion`), nodes `amd64` or `arm64` (the images are multi-arch).
- **`kubectl` and Helm 3** (tested with Helm 3.18; other Helm 3 versions should work but were not tested, and Helm 4 was not tested at all). Always point both at the right cluster (`--context` / `--kube-context`); the commands below leave that out for readability.
- **Gateway API, not Ingress.** The chart creates one `HTTPRoute` (`gateway.networking.k8s.io/v1`) and no Ingress objects; Ingress is not supported. You need:
  - the Gateway API CRDs, standard channel, v1.2 or newer (the route sets request `timeouts`);
  - a Gateway controller that implements them (tested with Envoy Gateway; Istio, Cilium, NGINX Gateway Fabric and others implement the same API);
  - a `Gateway` with an **HTTPS listener** for your host name, whose `allowedRoutes` admits routes from the Proreta namespace (for example `namespaces: {from: All}` or a selector).
- **TLS is the Gateway's job.** The listener needs a certificate (cert-manager or any other way). Proreta's session cookies are `Secure`, so sign-in only works over https.
- **The cluster must reach the PostgreSQL server** and, for the checks, the internet (port 443 of the sites you monitor).
- **Not needed:** External Secrets Operator (optional, see the chart README), cert-manager (only if your Gateway uses it), metrics-server, Prometheus Operator (only for the optional `ServiceMonitor`), a StorageClass (the chart creates no PersistentVolumeClaims).
- The pods satisfy the Pod Security Standard **restricted** profile, so the namespace can enforce it.

### PostgreSQL
- **PostgreSQL 16** (the version CI tests; other versions are not tested), reachable from the cluster. A bundled database is not part of the chart: bring your own server, managed or self-hosted.
- **An admin login** for the one-time bootstrap. It needs `LOGIN`, `CREATEROLE` and `CREATEDB`; it does not need to be a superuser. It must be able to connect to the database `postgres`. On Amazon RDS and Aurora use the master user (member of `rds_superuser`), on Google Cloud SQL the default `postgres` user (`cloudsqlsuperuser`), on Azure Database for PostgreSQL the server admin.
- **What the bootstrap does with it** (`proretactl db bootstrap`, idempotent, under an advisory lock):
  - creates the roles `proreta_owner` (migrations), `proreta_api`, `proreta_worker` and `proreta_statuspage`, all `LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS`, with connection limits 3, 20, 20 and 10 and per-role statement timeouts. Passwords are random, sent as SCRAM verifiers, and stored only in the Secret `proreta-db` in your namespace;
  - creates the database `proreta` (`database.name`) owned by `proreta_owner`, revokes `PUBLIC` access, grants `CONNECT` to the four roles;
  - temporarily grants itself `proreta_owner` (needed on RDS to create a database owned by another role) and revokes it at the end. On PostgreSQL 16 and newer the admin keeps an implicit membership as the role's creator; the bootstrap log reports whether the admin is still a member (`admin member of proreta_owner: true` or `false`, depending on the server and its version); both are fine, because the migrations and the application do not depend on it;
  - in the new database: makes `proreta_owner` the owner of schema `public` and creates the extension **`citext`** as `proreta_owner`.
- **Extensions:** only `citext` is needed. It is a trusted extension, so the database owner may create it without superuser rights. It is part of the standard contrib modules (present in the official images, RDS, Aurora and Cloud SQL). On Azure Database for PostgreSQL allow-list it first (server parameter `azure.extensions` must include `CITEXT`). The migrations themselves create no extensions.
- **One installation per PostgreSQL server:** the role names (`proreta_owner`, `proreta_api`, `proreta_worker`, `proreta_statuspage`) are fixed and not configurable, so one PostgreSQL server hosts exactly one Proreta installation. A second installation on the same server, even with another `database.name`, would reset the role passwords of the first one. Use a separate server (or managed instance) per installation.
- `pg_hba.conf` (or the provider's firewall) must allow password (SCRAM) logins of the four roles and the admin login from the cluster's pod network, and `max_connections` must leave room for up to 53 connections of these roles.
- TLS: the default `database.sslmode` is `require` (encrypted, certificate not verified). For production set `verify-full` (checks the certificate chain and that it is issued for `database.host`). Managed servers (RDS, Aurora, Cloud SQL, Azure) sign with a CA that is not in the image's system store: create a Secret with the CA bundle, for example `kubectl -n proreta create secret generic db-ca --from-file=ca.crt=./global-bundle.pem`, and set `database.tlsCA.existingSecret: db-ca` (`database.tlsCA.key` if the key is not `ca.crt`). The chart mounts it in every pod and Job that connects and sets `PGSSLROOTCERT`, so the application, the migration and the bootstrap all verify the server. Use `disable` only for a server without TLS, for example a throwaway test database.

### Images
`ghcr.io/proreta-io/proreta-backend` (api, worker, jobs, status pages, migrations, bootstrap) `ghcr.io/proreta-io/proreta-web` (the web app, nginx) and `ghcr.io/proreta-io/proreta-specula` (the Specula executor, one static binary, for a customer network), all `amd64` and `arm64`. Release tags are `X.Y.Z` (no `v`), plus `X.Y` (and `X` from major version 1 on); a manual test build is `sha-<7 hex>` (the release workflow, run by hand; nothing is published for a push to `main`). If you build them from a fork, GitHub creates the packages as private: make them public or set `imagePullSecrets`.

## Install

The commands below install the chart from a git checkout. Every release is also published as an OCI artifact; see [Installing from the OCI registry](#installing-from-the-oci-registry) for the three steps that differ.

Worked example: host `proreta.example.com`, Gateway `gateway` with the HTTPS listener `https` in namespace `gateway-system`, PostgreSQL at `postgres.example.internal`. The resource and Secret names below are those of the release `proreta`; a release name that does not contain `proreta` gives `<release>-proreta-...` names (for example the database Secret `<release>-proreta-db`, or `database.secretName` when set), and a name that contains it is used as it is (a release called `platform-proreta` gives `platform-proreta-api`, `platform-proreta-admin-initial` and so on; Argo CD uses the name of the Application as the release name unless you set `helm.releaseName`), so several releases can share a namespace, each with its own PostgreSQL server.

**1. Get the chart**
```sh
git clone https://github.com/proreta-io/proreta.git
cd proreta
git checkout <release tag or commit>   # the chart and the image tag should come from the same version
```

**2. Create the namespace and the database admin Secret**
```sh
kubectl create namespace proreta
kubectl label namespace proreta pod-security.kubernetes.io/enforce=restricted   # optional, the chart complies
kubectl -n proreta create secret generic proreta-db-admin-login --from-env-file=/dev/stdin
```
The last command reads from the terminal, so the password stays out of your shell history. Type two lines, then press Ctrl-D:
```text
username=<admin login>
password=<admin password>
```
The values are taken literally (no quotes, no trailing spaces). You delete this Secret again after the first install.

**3. Write your values file**
```sh
cp deploy/helm/proreta/values.example.yaml my-values.yaml
```
Edit every line marked `CHANGE`:

| Key | Example | Notes |
|---|---|---|
| `image.tag` | `1.2.3` or `sha-1a2b3c4` | Required from a git checkout: pass it with `--set image.tag=...` (step 4) or uncomment it in the file. `web.image.tag` follows it. |
| `config.publicUrl` | `https://proreta.example.com` | Required. https, no trailing slash. Its host is the host name of the HTTPRoute (set `httpRoute.hostnames` only to serve more names). |
| `httpRoute.parentRef` | `gateway` / `gateway-system` / `https` | Name (required), namespace (empty: the Proreta namespace) and listener (`sectionName`) of your Gateway. There is no built-in Gateway name. |
| `database.host` | `postgres.example.internal` | `port` (5432) and `sslmode` (`require`) next to it. |
| `config.trustedProxyHops` | `1` | The default and the value in the example: one Gateway in front. `0` only without a proxy. The Gateway must set `X-Forwarded-Proto`: the API sends `Strict-Transport-Security` only for requests it believes arrived over TLS (the web container sends it always; browsers ignore it over plain HTTP). |
| `statuspage.customDomains.cnameTarget` | `customers.example.net` | Optional. Only with `statuspage.customDomains.enabled: true` (off by default): the host customers point their CNAME at; required when enabled. `abuseUrl`, `tlsAsk` and the other keys are in the chart README. |

Leave `database.bootstrap.adminSecret.existingSecret: proreta-db-admin-login` (the Secret from step 2), `config.registrationEnabled: false` and `secrets.*.source: generate`. The chart validates the file against `values.schema.json` and fails with a message naming the key when something is missing, malformed or unknown (a typo such as `database.hots` is rejected, not ignored).

**4. Install**
```sh
TAG=1.2.3   # a release version (no v) or sha-<7 hex>, matching the checkout from step 1
helm upgrade --install proreta deploy/helm/proreta -n proreta -f my-values.yaml --set image.tag="$TAG" --wait --timeout 10m
```
Keep using the same `--set image.tag=...` on every later `helm upgrade` (or put the tag into `my-values.yaml`): an upgrade without it fails to render.
Helm runs these steps in order (the same order applies to ArgoCD as sync waves) and stops at the first failure:

| Order | What | Result |
|---|---|---|
| 1 | ServiceAccounts and Roles of the two bootstrap Jobs | allowed to create Secrets in this namespace only |
| 2 | Job `proreta-db-bootstrap` | database, roles, Secret `proreta-db` |
| 2 | Job `proreta-secrets-bootstrap` | Secrets `proreta-admin`, `proreta-admin-initial`, `proreta-crypto`, `proreta-request`, `proreta-statuspage` (created only if absent, never overwritten) |
| 3 | ServiceAccount `proreta-migrate`, then Job `proreta-migrate` | applies the database migrations as `proreta_owner` |
| 4 | Deployments `api`, `worker`, `jobs`, `statuspage`, `web`, Services, HTTPRoute | `--wait` waits until they are ready |

With plain Helm only the ServiceAccounts, Roles and Jobs above are hooks. ExternalSecrets (`externalSecrets.enabled`) are ordinary release objects, so Helm creates them with the Deployments in step 4, after the migration; the migration needs only the database Secret that the bootstrap Job creates. ArgoCD orders the ExternalSecrets before the migration with sync waves (-2).

On a small test cluster the whole install took about 20 seconds. The output ends with the next steps (`NOTES`). To follow it from a second terminal:
```sh
kubectl -n proreta get jobs,pods -w
kubectl -n proreta logs job/proreta-db-bootstrap    # role summary, never passwords
kubectl -n proreta logs job/proreta-migrate
```

**5. Check the route**
```sh
kubectl -n proreta get httproute proreta -o jsonpath='{range .status.parents[*].conditions[*]}{.type}={.status} {.reason}{"\n"}{end}'
kubectl -n gateway-system get gateway gateway     # ADDRESS: point the DNS name of config.publicUrl here
```
`Accepted=True` and `ResolvedRefs=True` mean the Gateway serves the route. `/api` goes to the api, `/status` to the status page renderer, everything else to the web app.

**6. Sign in as the platform admin**
```sh
kubectl -n proreta get secret proreta-admin-initial -o jsonpath='{.data.login}' | base64 -d; echo
kubectl -n proreta get secret proreta-admin-initial -o jsonpath='{.data.password}' | base64 -d; echo
```
Open `config.publicUrl` and sign in with that login (default `admin`) and password. Proreta tells you that this is your first sign-in and asks you to set a new password before anything else works; the one-time password cannot be reused as the new one. Store the new password in a password manager. Later you can change it again under **Profile → Change password**. The application reads only the hash (Secret `proreta-admin`), and after the first change the one-time password no longer works, so keeping `proreta-admin-initial` does no harm, but it is readable by everyone who can read Secrets in the namespace, so deleting it is recommended. It is never recreated:
```sh
kubectl -n proreta delete secret proreta-admin-initial
```
A password you chose in the app is kept: the api compares the hash in the Secret `proreta-admin` with the one it saw at its previous start and only applies it when it is a new one. If you lose the password, reset it: delete the Secrets `proreta-admin` and `proreta-admin-initial`, run the same `helm upgrade` again (a new one-time password is generated), restart the api (`kubectl -n proreta rollout restart deploy/proreta-api`) and sign in with the new one-time password, which replaces the one you chose, ends the admin's sessions and asks for a new password again ([admin panel runbook](runbooks/admin-panel.md)).

**7. Start using it.** The admin is the owner of the organization **Default** (slug `default`; plan `internal`: a self-hosted installation has no limits, so monitors, heartbeats, channels, members, projects, status pages and Specula are unlimited and every feature is on). Registration is closed by default, so nobody can create an organization until you open it. For a single company that is all you need: add monitors there and invite colleagues under **Members → Invite someone** (more organizations for other teams: **Admin → Organizations → New organization**, [admin panel](runbooks/admin-panel.md#create-an-organization)) (an invitation link works while registration is off; see [invitations](runbooks/invitations.md)). Self-service registration (`config.registrationEnabled: true`, or **Admin → Registration** after the install, which needs no redeploy and wins over the chart value) is only for letting other people create separate organizations (they get the same `internal` plan, with no limits); an address is confirmed only if you turn on [outgoing email](runbooks/email.md) (Admin → Email) and the user opens the link, and nothing requires it, so leave it off unless you want that.

### Installing from the OCI registry
Steps 1, 3 and 4 change; everything else is the same. Do not copy `values.example.yaml` from a checkout and do not set `image.tag`: the packaged chart uses its own release as the image tag.

Write a minimal `my-values.yaml` with the keys from the table in step 3 (everything else keeps the chart defaults):
```yaml
config:
  publicUrl: https://proreta.example.com
  trustedProxyHops: 1
database:
  host: postgres.example.internal
  sslmode: require
  bootstrap:
    enabled: true
    adminSecret:
      existingSecret: proreta-db-admin-login
httpRoute:
  parentRef:
    name: gateway
    namespace: gateway-system   # empty: the Proreta namespace
    sectionName: https          # optional: a single listener
```
Then install:
```sh
VERSION=X.Y.Z   # the release you install, without a leading v
helm upgrade --install proreta oci://ghcr.io/proreta-io/charts/proreta --version "$VERSION" -n proreta -f my-values.yaml --wait --timeout 10m
```
`helm show values oci://ghcr.io/proreta-io/charts/proreta --version "$VERSION"` prints every default with its comment, as a reference. For later upgrades pass the new `--version`.

### Verifying a release
Every release image and chart carries a signed build provenance attestation that ties it to this repository's release workflow and to the release tag; the flags below make `gh` check both, not just the organization. Check it with a recent [GitHub CLI](https://cli.github.com/manual/gh_attestation_verify) (signed in with `gh auth login`, or with `GH_TOKEN` set) before you install:
```sh
VERSION=X.Y.Z
gh attestation verify "oci://ghcr.io/proreta-io/proreta-backend:$VERSION" --repo proreta-io/proreta --signer-workflow proreta-io/proreta/.github/workflows/release.yml --source-ref "refs/tags/v$VERSION"
gh attestation verify "oci://ghcr.io/proreta-io/proreta-web:$VERSION" --repo proreta-io/proreta --signer-workflow proreta-io/proreta/.github/workflows/release.yml --source-ref "refs/tags/v$VERSION"
gh attestation verify "oci://ghcr.io/proreta-io/proreta-specula:$VERSION" --repo proreta-io/proreta --signer-workflow proreta-io/proreta/.github/workflows/release.yml --source-ref "refs/tags/v$VERSION"
helm pull oci://ghcr.io/proreta-io/charts/proreta --version "$VERSION"
gh attestation verify "proreta-$VERSION.tgz" --repo proreta-io/proreta --signer-workflow proreta-io/proreta/.github/workflows/release.yml --source-ref "refs/tags/v$VERSION"
```
The same works for the `proreta-specula` chart (its image is `proreta-specula`, not `proreta-backend`). Tags can be moved by anyone who can write to the registry, so to install exactly what you verified, pin the images by digest: `docker buildx imagetools inspect ghcr.io/proreta-io/proreta-backend:$VERSION` prints the `Digest:`; set it as `image.digest` (and the web image's as `web.image.digest`) in `my-values.yaml`. The digest takes precedence over the tag.

### Installing with Argo CD
The chart works under Argo CD with the same order as Helm: the ServiceAccounts, Roles, bootstrap Jobs and the migration Job are hooks ordered by sync waves, the workloads come last. Tested with Argo CD 3.x, Envoy Gateway and Amazon RDS (PostgreSQL 16), from the git source below; installing from the OCI registry as an Argo CD source was not tested (it needs the registry registered in Argo CD as a Helm repository with OCI enabled).

```yaml
apiVersion: argoproj.io/v1alpha1
kind: Application
metadata:
  name: proreta
  namespace: argocd
spec:
  project: default
  source:
    repoURL: https://github.com/proreta-io/proreta.git
    targetRevision: vX.Y.Z            # the release tag; chart and image tag come from the same version
    path: deploy/helm/proreta
    helm:
      releaseName: proreta            # Argo CD otherwise uses the Application name, which changes every resource name
      parameters:
        - name: image.tag
          value: "X.Y.Z"              # required from a git checkout; image tags have no leading v
      valuesObject:                   # the minimal values from "Installing from the OCI registry"
        config:
          publicUrl: https://proreta.example.com
          trustedProxyHops: 1
        database:
          host: postgres.example.internal
          bootstrap:
            enabled: true
            adminSecret:
              existingSecret: proreta-db-admin-login
        httpRoute:
          parentRef: {name: gateway, namespace: gateway-system, sectionName: https}
  destination:
    server: https://kubernetes.default.svc
    namespace: proreta
  syncPolicy:
    syncOptions: [CreateNamespace=true]
```

- The database admin Secret has to exist before the first sync, and a Secret needs its namespace: create the namespace and the Secret first (steps 2 of the worked example), then sync. If you let Argo CD create the namespace with `CreateNamespace=true` and add the Secret afterwards, the first sync fails in `proreta-db-bootstrap` with `no database admin login is available`; add the Secret and sync again.
- Create the namespace yourself if you want Pod Security enforcement (`pod-security.kubernetes.io/enforce=restricted`; the pods satisfy it) instead of `CreateNamespace=true`; then remove `syncOptions` from the example.
- The database admin Secret (`proreta-db-admin-login`, keys `username` and `password`) can come from an ExternalSecret or any other source.
- If you do not set `helm.releaseName`, replace `proreta-` in the Secret and workload names used elsewhere in this guide with the Application name (for example `platform-proreta-admin-initial`).
- Turning the bootstrap off later is a second change to the Application (`database.bootstrap.enabled: false`) and a sync; only then remove the admin Secret ([After installing](#after-installing)).

### Trying it without a Gateway controller
For a local trial (kind, minikube) you can skip the Gateway controller, but the Gateway API CRDs are still required: the chart creates an `HTTPRoute`. Without a controller the route has no `status` and nothing serves the host name, yet the pods and the API work. Set `httpRoute.parentRef.name` to any name. The Services listen on port 8080 (not 80); reach them with port-forwards:
```sh
kubectl -n proreta port-forward svc/proreta-api 8080:8080     # the API
kubectl -n proreta port-forward svc/proreta-web 8081:8080     # the web app, http://localhost:8081
```
Over plain http the `Secure` session cookie is not kept, so for such a trial only, set `config.cookieSecure: false` (with a `config.publicUrl` such as `http://localhost:8081`, which is accepted only for `localhost`, `127.0.0.1` and `[::1]` and then requires `cookieSecure: false`; the cookie is then named `proreta_session` instead of `__Host-proreta_session`). Never do this in production. The web app expects `/api` on the same origin, so without a Gateway use the API directly with `curl`:
```sh
ADMIN_PASSWORD=$(kubectl -n proreta get secret proreta-admin-initial -o jsonpath='{.data.password}' | base64 -d)
curl -s -c jar -H 'Content-Type: application/json' \
  -d "{\"login\":\"admin\",\"password\":\"$ADMIN_PASSWORD\"}" \
  http://localhost:8080/api/v1/auth/login > session.json    # the answer contains "csrfToken"
CSRF=$(sed -n 's/.*"csrfToken":"\([^"]*\)".*/\1/p' session.json)
curl -s -b jar -H "X-CSRF-Token: $CSRF" -H 'Content-Type: application/json' \
  -d '{"type":"http","name":"Example","http":{"url":"https://example.com/"}}' \
  http://localhost:8080/api/v1/monitors
```
Writes (POST, PUT, PATCH, DELETE) need the `X-CSRF-Token` header; the login itself does not. `projectId` is optional (the Default project). The first check runs within about 30 seconds; `curl -s -b jar http://localhost:8080/api/v1/monitors` shows the status. The API reference is [api/openapi.yaml](../api/openapi.yaml).

## After installing

**Delete the admin login Secret (recommended).** `database.bootstrap.enabled` may stay `true`: on every later `helm upgrade` the bootstrap Job checks whether the database is already set up (the Secret `proreta-db` exists, `proreta_owner` connects with its password, and the migrations have started) and, if so, skips itself without reading the admin login. The Job treats the admin Secret as optional, so deleting it does not stop the pod. The admin login is the database server's admin account, so remove it from the namespace once it is no longer needed:
```sh
kubectl -n proreta delete secret proreta-db-admin-login
```
The Secret `proreta-db` (the role passwords) stays; it is not managed by Helm. If a later run needs the login again (a new or empty database, a missing or outdated `proreta-db`), the Job fails with `the database is not ready and no database admin login is available`: create the admin Secret again (step 2) and rerun the upgrade. To rotate the role passwords or add a role on a working installation, set `database.bootstrap.force: true` together with the admin Secret, upgrade, then set it back to `false` ([database bootstrap](runbooks/database-bootstrap.md)). You can still set `database.bootstrap.enabled: false` after the first install if you prefer not to run the Job at all.

**Back up the encryption keys.** Do this now, once. The Secret `proreta-crypto` holds the keys that encrypt the Slack and webhook URLs and the Telegram bot tokens stored in the database, and `proreta-request` the keys for the header values and bodies of monitor requests. Without them those values in the database (and in any backup of it) cannot be decrypted: they are lost and must be entered again. The Secret `proreta-statuspage` (the cookie signing key of the status page) is less critical: losing it only signs visitors of password-protected pages out, but it is cheap to keep with the others. [Back up the secrets](#back-up-the-secrets) shows how.

**Optional next steps:** Slack, [Telegram](runbooks/alerts-telegram.md) and [webhook](runbooks/alerts-webhook.md) channels in the app, [outgoing email](runbooks/email.md) (configured after your first sign-in under **Admin → Email**: an SMTP server, a test message and three switches; everything is off by default, and nothing is emailed until you turn it on), [sign-in with Google or GitHub](runbooks/oauth.md), [status pages](runbooks/status-page.md), [status pages on your customers' own domains](runbooks/custom-domains.md) (off by default; you terminate TLS for those hosts), [Alertmanager watchdog](runbooks/heartbeat-alertmanager.md), [metrics and alerts](runbooks/observability.md). Public ranges of your own that monitors must not probe (for example a VPC's public CIDRs) go into `config.blockedCIDRs`; the private ranges are already blocked ([chart README](../deploy/helm/proreta/README.md)).

## Back up the secrets
The database backup alone is not enough to restore an installation. Three Secrets are generated in the cluster and exist nowhere else (with `secrets.*.source: externalSecret` your secret store is the copy, and you can skip this):

| Secret (release `proreta`) | Keys | What it protects | If it is lost |
|---|---|---|---|
| `proreta-crypto` | `keys` (JSON `{"<keyId>":"<base64 of 32 bytes>"}`, for example `{"k1":"..."}`), `active_key_id` | AES-256-GCM encryption of the Slack and webhook URLs and the Telegram bot tokens in the database (each stored value names the key id that sealed it) | The stored webhook URLs and bot tokens cannot be decrypted and are lost. Monitors, incidents and users are unaffected; Slack, Telegram and webhook channels must be created again. |
| `proreta-request` | `keys` (JSON, like `proreta-crypto`; for example `{"r1":"..."}`), `active_key_id` | AES-256-GCM encryption of the header values and bodies of monitor requests; the worker holds only this key | The stored header values and bodies cannot be decrypted and are lost; monitors with them fail their checks until the values are entered again. Nothing else is affected. |
| `proreta-statuspage` | `cookie_key` | Signature of the cookie that records a visitor's password unlock on a protected status page | Visitors of protected pages enter the password again. Nothing is lost. |

**Export.** Print the data of each Secret without the cluster-specific metadata (name, namespace, uid, resource version) and store the output in a password manager or an external secret store, never in Git or in the same place as the database backup:
```sh
kubectl -n proreta get secret proreta-crypto -o yaml \
  | yq 'del(.metadata) | .metadata.name = "proreta-crypto"'
kubectl -n proreta get secret proreta-request -o yaml \
  | yq 'del(.metadata) | .metadata.name = "proreta-request"'
kubectl -n proreta get secret proreta-statuspage -o yaml \
  | yq 'del(.metadata) | .metadata.name = "proreta-statuspage"'
```
Without `yq`, copy the `data` entries of each Secret: `kubectl -n proreta get secret proreta-crypto -o jsonpath='{.data}'`. The values are base64 encoded once by Kubernetes; the `keys` value decodes to the JSON above. Repeat the export after every key rotation (see below).

**Restore.** On a new cluster or after `kubectl delete namespace`, create the Secrets before the first `helm upgrade --install` (the secrets bootstrap Job creates a Secret only when it is absent and never overwrites it):
```sh
kubectl create namespace proreta
kubectl -n proreta apply -f proreta-crypto.yaml -f proreta-request.yaml -f proreta-statuspage.yaml   # the saved files, with metadata.name and no namespace or uid
```
Then install with the same `secrets.crypto.keyId`, restore the database, and check that a channel can send a test message. If the Secrets already exist with other content, apply the saved files over them and restart `api`, `worker` and `jobs` (`kubectl -n proreta rollout restart deploy/proreta-api deploy/proreta-worker deploy/proreta-jobs`) and the `statuspage` Deployment, which read the Secrets only at start.

**Rotation.** Add a second entry to `keys` and point `active_key_id` at it; never remove an old entry while stored values may still be sealed with it, because there is no re-encryption tool and a value is re-sealed only when its channel or monitor is saved again. The snippet rotates `proreta-crypto` (key id `k2`, restart `api` and `jobs`); for the request key use the Secret `proreta-request`, key id `r2` and restart `api` and `worker`:
```sh
NEW=$(openssl rand -base64 32)
KEYS=$(kubectl -n proreta get secret proreta-crypto -o jsonpath='{.data.keys}' | base64 -d)
PATCH=$(jq -cn --arg old "$KEYS" --arg new "$NEW" '{stringData: {keys: ($old | fromjson | . + {k2: $new} | tojson), active_key_id: "k2"}}')
kubectl -n proreta patch secret proreta-crypto --type merge -p "$PATCH"
kubectl -n proreta rollout restart deploy/proreta-api deploy/proreta-jobs   # proreta-request: deploy/proreta-api deploy/proreta-worker
```
Rotating also ends OAuth sign-ins that are in progress ([OAuth runbook](runbooks/oauth.md)). Export the Secret again afterwards. The cookie key of the status page is rotated by deleting `proreta-statuspage` ([status page runbook](runbooks/status-page.md)); that only signs visitors out.

## Back up the database
The Secrets above are half of a backup; the database is the other half. Take a backup on a schedule and always right before an upgrade that contains a migration.
- **Preferred: your provider's snapshot or point-in-time recovery** (RDS, Cloud SQL, Azure, or your own base backups). It captures roles, ownership and grants exactly.
- **`pg_dump`**, in custom format, as a role that bypasses row level security: a superuser, or on a managed service the account that has `BYPASSRLS` (the master user on Amazon RDS; not rehearsed). The roles of the application cannot be used: `proreta_owner` fails with `query would be affected by row-level security policy for table "audit_log"` because every tenant table forces RLS, and `pg_dump --enable-row-security` as `proreta_owner` does not fail but silently leaves out the rows of `check_results` and `audit_log`. A database admin without superuser (the login of the [PostgreSQL prerequisites](#postgresql)) cannot connect to the database `proreta` at all. Use a `pg_dump` at least as new as the server, and compare a few row counts of the restored database with the source: a dump taken with the wrong role can still list every table, so its table list proves nothing:
  ```sh
  pg_dump -Fc -h <host> -U <superuser or BYPASSRLS role> -d proreta -f proreta.dump
  ```
  The dump does not contain the four roles or their passwords; those live in the Secret `proreta-db` and in the server.
- **Restore from a provider snapshot:** restore it as a new instance and point `database.host` at it; the roles and passwords come with it and match the Secret `proreta-db`.
- **Restore from a `pg_dump`.** Restore only into a database with the schema version of the backup. `pg_restore --clean` over a newer schema loses data: it cannot drop the newer objects, loads only some tables, and the next migration can fail. Do these steps in this order:
  1. **Find the version that made the backup**, and use the chart of exactly this version in step 3. Upgrade after the restore, not before.
  2. **If a database `proreta` exists**, for example after a failed upgrade, stop the application and rename the database. Do not restore over it. Use the database admin login:
     ```sh
     kubectl -n proreta scale deploy -l app.kubernetes.io/instance=proreta --replicas=0
     psql -h <host> -U <database admin> -d postgres -c 'GRANT proreta_owner TO CURRENT_USER' -c 'ALTER DATABASE proreta RENAME TO proreta_failed'
     ```
     The rename fails while a client is connected to the database. Delete `proreta_failed` when the restored installation works.
  3. **Install the version of the backup.** The bootstrap needs the Secret with the database admin login again. It creates the roles that are missing (with new passwords on a new server, which is fine, the dump holds none) and an empty database. The migration Job then creates the schema of this version:
     ```sh
     helm upgrade --install proreta oci://ghcr.io/proreta-io/charts/proreta --version "$BACKUP_VERSION" -n proreta -f my-values.yaml --wait --timeout 10m
     ```
     With `database.bootstrap.enabled: false`, create the database first ([manual fallback](runbooks/database-bootstrap.md#manual-fallback)).
  4. **Stop the application and restore**, as `proreta_owner` (it needs no other privilege):
     ```sh
     kubectl -n proreta scale deploy -l app.kubernetes.io/instance=proreta --replicas=0
     pg_restore --clean --if-exists -h <host> -U proreta_owner -d proreta proreta.dump   # prompts for the owner password (Secret proreta-db, key owner_password)
     ```
     `pg_restore` prints one error `cannot drop inherited constraint "check_results_p..._pkey"` for each partition of `check_results`. They are harmless. **Any other error means that the schema has a different version: stop and start again at step 1.** Do not omit `--clean --if-exists`: without it `pg_restore` reports hundreds of `already exists` errors and loads only some tables.
  5. Restore the Secrets ([restore](#back-up-the-secrets)), then run the command of step 3 again. It starts the application with the replicas of your values. If a Deployment stays at 0, scale it by hand.
  6. Compare a few row counts with the source, check a channel with a test message and open the dashboard. Then [upgrade](#upgrade) if you want a newer version.
- **Rehearsed.** The `pg_dump` path was run locally against PostgreSQL 16 (Docker), bootstrapped by `proretactl db bootstrap`: two organizations with monitors, seven check results, an encrypted Slack channel and a password changed in the app were dumped as a superuser and restored as `proreta_owner` into a second server with new role passwords. After starting `api`, `worker` and `jobs` against it with the same encryption keys: both users signed in (the changed password included), the monitor list and check history were complete and new checks kept arriving, the stored webhook URL decrypted (a channel test reached Slack), the other organization's monitor answered 404, `proreta_api` saw no rows without `app.tenant_id` and only its organization's with it, the roles still were neither superuser nor `BYPASSRLS`, `migrate` reported `database is up to date` and `proretactl db bootstrap` skipped itself. The order of the restore steps (a failed upgrade, the rename, the older version, the restore and the upgrade after it) was run with the 1.1.0 and 1.2.2 programs on PostgreSQL 16. **Not rehearsed:** other PostgreSQL versions (including restoring into a newer major), managed services (RDS, Cloud SQL, Azure), point-in-time recovery, provider snapshots, the Kubernetes procedure itself (the commands above are the same ones run against Docker containers), large databases and the time a restore takes. Rehearse a restore once on a scratch server with your own data before you rely on it.

## Upgrade
**The 0.x test releases cannot be upgraded in place.** Their migration chain was replaced by one baseline that every later release shares; every later change is a forward-only expand/contract migration. An installation made from a release built before the baseline has a migration history the new image does not know: install the new release on a new, empty database and take the data you need out of the old one first ([back up](#back-up-the-database)). Do not point the new image at an old database: the migration Job fails and api, worker and jobs do not start (see [Troubleshooting](#troubleshooting)). The baseline is frozen only at the final release tag; a pre-release (`-rc.N`) may still change it, and then its installation is reinstalled, not upgraded ([migrations runbook](runbooks/migrations.md#the-baseline)). From the final release on, every release can be upgraded to the next with the steps below.

1. Read the release notes (`docs/release-notes/<version>.md` in the repository, or the GitHub release page of the tag). **Back up the database** right before the upgrade ([above](#back-up-the-database)): migrations are forward-only and the backup is the only way back ([migrations runbook](runbooks/migrations.md)). Keep your `my-values.yaml` in version control and compare it with the new chart's `values.yaml` and README for renamed or new values.
2. Check out the new version of the chart and use the new image tag in `--set image.tag=...`. With the OCI chart pass the new `--version` only:
   ```sh
   helm upgrade --install proreta oci://ghcr.io/proreta-io/charts/proreta --version "$NEW_VERSION" -n proreta -f my-values.yaml --wait --timeout 10m
   ```
3. Run the same `helm upgrade --install ... --wait --timeout 10m`. The secrets bootstrap (a no-op when the Secrets exist) and the migration Job run first; then the Deployments roll with `maxUnavailable: 0`, so the old pods keep serving until the new ones are ready.
4. Check the result: `kubectl -n proreta logs job/proreta-migrate` ends with the migration it applied (or `database is up to date`), `kubectl -n proreta get pods` shows every pod `Running` and ready, and `kubectl -n proreta get deploy -o wide` shows the new image tag. Verify the new release's attestations before step 2 if you verified the previous ones ([Verifying a release](#verifying-a-release)).

**Never roll the image back below the database schema.** api, worker and jobs refuse to start when the database has a migration their image does not know ("database schema is newer than this binary"). A `helm rollback` or an older `image.tag` across a migration therefore leaves the new pods crash-looping while the old ones keep running; roll forward instead, or restore the backup together with the old version ([restore steps](#back-up-the-database)).

## Uninstall
```sh
helm uninstall proreta -n proreta
```
This removes the Deployments, Services, HTTPRoute and ServiceAccounts. It leaves:
- the Secrets created by the bootstrap Jobs: `proreta-db`, `proreta-admin`, `proreta-crypto`, `proreta-request`, `proreta-statuspage` (and `proreta-admin-initial` if you did not delete it). Keep them to reinstall later with the same data: `proreta-crypto` holds the key that encrypts the Slack webhook URLs and the SMTP password stored in the database (and the emails waiting in the queue), so [export it](#back-up-the-secrets) before deleting anything;
- the finished Jobs, until `ttlSecondsAfterFinished` removes them (10 minutes for the bootstrap Jobs, 1 hour for the migration);
- the database and the four roles on your PostgreSQL server. There are no PersistentVolumeClaims.

To remove everything for good:
```sh
# export proreta-crypto, proreta-request and proreta-statuspage first: see "Back up the secrets"
kubectl -n proreta delete secret proreta-db proreta-admin proreta-admin-initial proreta-crypto proreta-request proreta-statuspage --ignore-not-found
kubectl delete namespace proreta
```
If you keep the namespace, also remove hook objects that a failed install left behind (after a successful run Helm deletes them itself; all chart objects carry the label `app.kubernetes.io/instance=<release>`):
```sh
kubectl -n proreta delete sa,role,rolebinding,job -l app.kubernetes.io/instance=proreta
```
and, as the admin login on the PostgreSQL server: `DROP DATABASE proreta;` then `DROP ROLE proreta_api, proreta_worker, proreta_statuspage, proreta_owner;`. The admin is not a member of `proreta_owner` after the bootstrap (not rehearsed): if `DROP DATABASE` fails with `must be owner of database`, run `GRANT proreta_owner TO <admin login>;` first.

## Sizing
The defaults fit a single-company installation with a few hundred monitors on a small cluster: about 0.5 GiB of memory requests in total (plus 64 MiB for two web pods). Every container has requests and limits ([values.yaml](../deploy/helm/proreta/values.yaml)).

| Component | Default replicas | Requests (cpu/memory) | Scaling |
|---|---|---|---|
| `api` | 2 | 50m / 96Mi | Stateless; add replicas for load. Login and status page rate limits are counted per replica. |
| `worker` | 2 | 50m / 96Mi | Runs the checks. Replicas share the due checks through database leases (`FOR UPDATE SKIP LOCKED`), so more replicas add capacity; also see `worker.concurrency`. |
| `jobs` | 1 | 25m / 64Mi | Slack, Telegram and webhook delivery and housekeeping. The chart allows only 0 or 1; keep 1 (0 stops alerts). |
| `statuspage` | 1 | 10m / 48Mi | Caches per replica; more replicas multiply the per-replica rate limits. |
| `web` | 2 | 10m / 32Mi | Static files served by nginx. |

**Database connections.** Every process has a pool (`PRORETA_DATABASE_MAX_CONNS`, set per component with `api.env`, `worker.env` and so on): the defaults are `api` 6, `worker` 5, `jobs` 10, `statuspage` 5 and the Specula gateway 10. The roles are limited on the server ([database bootstrap](runbooks/database-bootstrap.md#what-the-roles-are-limited-to)): `proreta_api` 20, `proreta_worker` 20 (shared by `worker`, `jobs` and the gateway), `proreta_statuspage` 10, `proreta_owner` 3. A rollout starts one extra pod of each component (`strategy.rollingUpdate.maxSurge: 1`), so count one more pod than `replicas`:

| Role | Limit | Default replicas, all pools full | With the extra pods of a rollout |
|---|---|---|---|
| `proreta_api` | 20 | 12 (2 x 6) | 18 |
| `proreta_worker` | 20 | 20 (`worker` 2 x 5, `jobs` 10) | 35 |
| `proreta_worker` with the Specula gateway | 20 | 40 (and the gateway 2 x 10) | 65 |
| `proreta_statuspage` | 10 | 5 | 10 |

A pool opens connections only when it needs them, so these are upper bounds. When a role reaches its limit, a process gets `too many connections for role "..."`. This can happen to `proreta_api` when you run three `api` replicas (24 during a rollout) or more, and to `proreta_worker` during a rollout under load or with the Specula gateway. Then lower the pools or raise the role limit (`ALTER ROLE ... CONNECTION LIMIT`, which a bootstrap run with `force` resets), and keep the sum within the server's `max_connections`. `worker.concurrency` and the per-tenant and per-host caps limit how many checks run at once, not connections.

Two replicas of `api`, `worker` and `web` survive the loss of one pod. To keep a node drain from evicting both, the chart renders a PodDisruptionBudget (`maxUnavailable: 1`) for every component that runs more than one replica (`pdb.enabled`, on by default) and prefers to place the replicas of a component on different nodes (`topologySpread`, `ScheduleAnyway`, so a single-node cluster still schedules everything). Components with one replica (`jobs`, `statuspage` by default) get no budget, because it would block every drain of their node; raise `statuspage.replicas` if the status page must survive a drain. For a hard guarantee that replicas never share a node set `topologySpread.whenUnsatisfiable: DoNotSchedule`; pods then stay pending when fewer nodes than replicas are available, which is why it is not the default. Requests are small on purpose; raise them deliberately when the metrics show pressure.

## Troubleshooting

### Helm fails with `pre-install hooks failed` (or `pre-upgrade hooks failed`)
 One of the Jobs did not finish. The last line of the message tells how:
- `job proreta-db-bootstrap failed: BackoffLimitExceeded` (or `proreta-secrets-bootstrap`, `proreta-migrate`): the container ran and exited with an error three times (`backoffLimit: 2`). The Job's logs say why.
- `job ... failed: DeadlineExceeded`: the Job did not finish within `activeDeadlineSeconds` (300 s for the bootstrap Jobs, 600 s for the migration). Usually the pod never started: a missing Secret the Job needs (the admin login Secret is optional, so it is not the usual cause) or an image that cannot be pulled.
- `timed out waiting for the condition`: Helm's `--timeout` ran out first, for the same reasons. Use `--timeout 10m` so the Job's own limit decides.

Find which Job and why:
```sh
kubectl -n proreta get jobs,pods
kubectl -n proreta get job proreta-db-bootstrap -o jsonpath='{range .status.conditions[*]}{.type}={.status} {.reason}: {.message}{"\n"}{end}'
kubectl -n proreta describe pod -l app.kubernetes.io/component=db-bootstrap   # or secrets-bootstrap, migrate
kubectl -n proreta logs job/proreta-db-bootstrap
```
After fixing the cause, run the same `helm upgrade --install` again; a failed first install is retried in place (tested), and the failed Job is replaced.

### `another operation (install/upgrade/rollback) is in progress`

A previous `helm` command was interrupted (Ctrl-C, closed terminal, lost connection) while it waited for the hooks, and the release is stuck in a `pending-*` state. Check with `helm -n proreta history proreta`, then:
- last status `pending-install` (first install): `helm -n proreta uninstall proreta`, then install again. This keeps the Secrets generated by the bootstrap Jobs and the database, so nothing is lost.
- last status `pending-upgrade`: if the migration Job did not finish, `helm -n proreta rollback proreta` (to the last `deployed` revision; no migration runs on a rollback), then upgrade again. If the Job had finished, a rollback also restores the old `image.tag` and the old pods then crash-loop on `database schema is newer than this binary`: do not roll back, run the same `helm upgrade` with the new tag again instead.

This recovery is the generic Helm procedure. It was tried against this chart only for an install interrupted after its hook Jobs had finished; an interrupted upgrade (`pending-upgrade`, `helm rollback`) was not tried. Wait until no `helm` process is still running for the release before you use it.

### `ImagePullBackOff` / `ErrImagePull`
The first pod to fail is usually `proreta-db-bootstrap`. `kubectl -n proreta describe pod <pod>` shows the message under Events:
- `not found` / `failed to resolve reference`: the tag does not exist. Check `image.tag` (release tags have no `v`; manual test builds are `sha-` plus 7 hex digits) against the package list on GitHub, or `docker manifest inspect ghcr.io/proreta-io/proreta-backend:<tag>`.
- `unauthorized` / `denied`: the package is private (typical for images built from a fork). Make it public in the package settings on GitHub, or create a pull Secret and set `imagePullSecrets: [{name: <secret>}]`.

### The database bootstrap cannot connect or is not allowed
`kubectl -n proreta logs job/proreta-db-bootstrap` names the cause:
- `failed SASL auth: FATAL: password authentication failed`: wrong `username` or `password` in the admin Secret. Recreate it (step 2), then rerun the upgrade.
- `failed to verify certificate: x509: certificate signed by unknown authority` (`verify-ca` / `verify-full`): the server's CA is not trusted; provide it with `database.tlsCA.existingSecret` (see the PostgreSQL requirements above). `certificate is valid for ..., not <host>`: use `verify-ca`, or set `database.host` to a name on the certificate.
- `tls error: server refused TLS connection`: the server has no TLS; set `database.sslmode: disable` (only on a trusted network) or enable TLS on the server.
- `no pg_hba.conf entry`, `i/o timeout`, `connection refused`, `no such host`: the pod cannot reach the server. Check `database.host` and `database.port`, DNS, security groups or firewall rules, `pg_hba.conf`, and any NetworkPolicy in the namespace.
- `permission denied to create role` or `permission denied to create database`: the admin login lacks `CREATEROLE` or `CREATEDB`.
- `the database is not ready and no database admin login is available`: the database has to be set up (the log names why: `proreta-db` missing or outdated, `proreta_owner` cannot connect, or no migration table yet) and the admin Secret named in `database.bootstrap.adminSecret.existingSecret` does not exist in the namespace or lacks the keys `username` and `password` (or the names set in `usernameKey` / `passwordKey`). Create it (step 2) and rerun the upgrade.

### The migration or the bootstrap fails because of an extension
- `extension "citext" is not available` or `not allow-listed` in the bootstrap log: install the contrib modules on a self-hosted server, or allow-list `CITEXT` (Azure: server parameter `azure.extensions`), then rerun.
- `type "citext" does not exist` in `kubectl -n proreta logs job/proreta-migrate`: the database was created without the bootstrap. Create the extension as the database owner (`CREATE EXTENSION citext;` in database `proreta`), or run the bootstrap once.
- `permission denied for schema public`: the database or schema is not owned by `proreta_owner`; run the bootstrap once, it repairs both.

### The pods run but the site does not answer: the HTTPRoute is not accepted
```sh
kubectl -n proreta get httproute proreta -o jsonpath='{range .status.parents[*].conditions[*]}{.type}={.status} {.reason}: {.message}{"\n"}{end}'
kubectl -n <gateway namespace> get gateway <gateway> -o yaml    # listeners, hostnames, allowedRoutes, status
```
- No `status` at all: no controller handles this Gateway (check its `gatewayClassName` and the controller), or `httpRoute.parentRef` names a Gateway that does not exist.
- `NoMatchingParent`: `httpRoute.parentRef.sectionName` is not a listener of the Gateway, or the listener's `hostname` does not match the route's host names (`httpRoute.hostnames`, by default the host of `config.publicUrl`).
- `NotAllowedByListeners`: the listener's `allowedRoutes` does not admit the `proreta` namespace.
- `Accepted=True` but no answer: the DNS name does not point at the Gateway's address, or the listener's certificate Secret is missing (see the Gateway's listener conditions).

### Pods stay in `CreateContainerConfigError`
`kubectl -n proreta describe pod <pod>` says `secret "proreta-db" not found` or `couldn't find key ...`. The pods read the database URLs from the Secret `proreta-db` (or `database.secretName`). With `database.bootstrap.enabled: false` the chart does not create it: create it yourself ([database bootstrap](runbooks/database-bootstrap.md#without-the-bootstrap-job)) or enable the bootstrap. If the Secret exists, check that it has the keys the pod reads (`api_url` for the api, `worker_url` for the worker and jobs, `statuspage_url` for the status page; the migration Job reads `owner_url`).

### Pods crash with `database schema is newer than this binary`
`kubectl -n proreta logs deploy/proreta-api` (or `-worker`, `-jobs`) shows `database at migration N, binary knows up to M`. The image is older than the database, usually after a rollback or a typo in `image.tag`. Set `image.tag` to a release that contains migration N (the current one or newer) and upgrade. The old pods keep serving meanwhile.

### OAuth sign-in fails with a redirect URI mismatch
The provider shows `redirect_uri_mismatch` (Google) or "The redirect_uri is not associated with this application" (GitHub). The registered URI must be exactly `<config.publicUrl>/api/v1/auth/oauth/google/callback` (or `.../github/callback`): https, the same host, no trailing slash. Compare with `helm get values proreta -n proreta`. Details: [OAuth runbook](runbooks/oauth.md).

### Other first-day problems
- **The schema check rejects my values** (`values don't meet the specifications of the schema`): the line `at '/config/publicUrl'` (for example) names the key; its description is in `values.schema.json` and [values.yaml](../deploy/helm/proreta/values.yaml).
- **Where to look:** `kubectl -n proreta logs deploy/proreta-<api|worker|jobs|statuspage>` (JSON lines with `request_id`); `/readyz` on the admin port 9090 of each pod; [metrics and alerts](runbooks/observability.md).
- **A monitor stays pending or fails at once:** read the worker log. The checks refuse private and blocked addresses (SSRF guard) and, for HTTP monitors, accept only `https` on port 443.
- **No alert arrives:** send a test message from the channel in the app, then read the `jobs` log; deliveries are retried and a `429` from Slack or Telegram is honoured with the delay it asks for.
- **Sign-in "works" but you are logged out at once:** the site is served over http. The session cookie is `Secure`; use the Gateway's HTTPS listener.
- **Every visitor shares one rate limit:** `config.trustedProxyHops` was set to `0` behind a Gateway (the chart default is `1`); set `1`.
