# Proreta Specula chart

Installs the **Specula executor** in a Kubernetes cluster (or any namespace) inside your own network. It checks services that have no public address and reports to Proreta over HTTPS; it accepts no inbound connections and has no database. See the [Specula runbook](../../../docs/runbooks/specula.md).

## Install
1. In Proreta, open **Specula → Register a Specula** (owners and maintainers), name it, choose who can use it and copy the token. It is shown once.
2. Put the token in a Secret in the namespace where the executor will run, without leaving it in your shell history (paste it, then press Ctrl-D):
   ```sh
   kubectl create namespace proreta-specula
   kubectl -n proreta-specula create secret generic proreta-specula-token --from-file=token=/dev/stdin
   ```
3. Install the chart:
   ```sh
   helm upgrade --install specula oci://ghcr.io/proreta-io/charts/proreta-specula --version <release> \
     --namespace proreta-specula \
     --set proreta.url=https://proreta.example.com \
     --set token.existingSecret=proreta-specula-token
   ```
   The image tag defaults to the chart's version, so a released chart installs the matching executor.
4. In Proreta the Specula turns **Online** within a minute. Choose it under **Run from** when you add a monitor.

The pods must reach `proreta.url` over HTTPS and the services you want to check. Nothing needs to reach the pods.

The executor has no address guard: it can also reach loopback, link-local and cloud metadata addresses. Share the Specula only with projects you trust and limit what the namespace may reach with egress rules (a NetworkPolicy). A schedule holds at most 5000 monitors. The readiness probe only says the process runs; "Ready" does not mean the executor has reached Proreta. Check that the Specula is **Online** in Proreta.

## Values
| Value | Default | Meaning |
|---|---|---|
| `proreta.url` | none, required | Your Proreta address (`PRORETA_URL`). |
| `token.existingSecret`, `token.key` | none, required; `token` | The Secret that holds the token. |
| `replicas` | `1` | One pod per Specula (`0` stops it). A second pod with the same token would run every check twice, so values above 1 are rejected. The Deployment replaces the pod with the `Recreate` strategy. |
| `state.enabled`, `state.mountPath`, `state.sizeLimit` | `true`, `/var/lib/specula`, `512Mi` | The directory (`PRORETA_SPECULA_STATE_DIR`) where the executor keeps its schedule and the results it could not send yet, an `emptyDir` of that size. `enabled: false` mounts nothing and the executor works from memory only. |
| `state.persistence.existingClaim` | empty | Name of a ReadWriteOnce PersistentVolumeClaim to keep the state on instead of the `emptyDir`. |
| `specula.concurrency` | `20` | Checks in flight per pod. |
| `specula.pollInterval` | `5s` | How often a pod asks for work (1s to 1m). Used only against an older gateway without a schedule endpoint (pull mode); in schedule mode it does nothing. |
| `specula.logLevel`, `specula.adminPort` | `info`, `9090` | Logging and the health/metrics port. |
| `serviceMonitor.enabled`, `.interval`, `.path`, `.labels` | `false`, `30s`, `/metrics`, `{}` | A Service and a Prometheus Operator ServiceMonitor for the admin port (needs the Operator CRDs) |
| `image.repository`, `image.tag` | `ghcr.io/proreta-io/proreta-specula`, chart appVersion | The image holds only the executor binary. Set `image.tag` when installing from a git checkout. |
| `env` | `[]` | Extra environment variables, for example `HTTPS_PROXY` for the call to Proreta. Checks never use a proxy. The chart has no value for the buffer limits: set `PRORETA_SPECULA_BUFFER_MAX_MIB` (default 256, 1 to 100000) and `PRORETA_SPECULA_BUFFER_MAX_AGE` (default 24h, 1m to 7d) here, and raise `state.sizeLimit` with the first. |
| `resources`, `nodeSelector`, `tolerations`, `affinity`, `podAnnotations`, `podLabels`, `imagePullSecrets` | | Usual Kubernetes settings. |

## Missed and lost checks
The executor tells Proreta once a minute how many slots it never checked and how many results it dropped; Proreta shows them by reason on the Specula page. What each reason means and what to do is in the [Specula runbook](../../../docs/runbooks/specula.md#missed-and-lost-checks). Upgrade Proreta before the executor.

## State and what it survives
The executor runs checks from a schedule it caches, and keeps results it cannot deliver in a buffer, both in the state directory. With the default `emptyDir` they survive a restart of the container (a crash, an out-of-memory kill) but **not the replacement of the pod** (an upgrade, an eviction, a node drain). If the pod is replaced while the link to Proreta is down, the buffered results and the cached schedule are lost and the executor checks nothing until it can reach Proreta again. A replacement is safe when the buffer is small, because the executor lets running checks finish (up to 15 seconds) and then sends what it has (one call of up to 20 seconds, inside the 45 second grace period); a replay that is still running when the pod stops loses its tail. A crash of the process loses nothing that was buffered; only a crash of the node loses up to about a second. Do not drain or reboot the executor's node while Proreta is unreachable, and if the executor and Proreta are restarted together (for example by one Argo CD sync), restart Proreta first, for example with sync waves. To keep the state across pod replacement, set `state.persistence.existingClaim` (below).

A rollout takes the old pod down before the new image is pulled. Above 3 minutes the Specula shows *unreachable* and notifies although nothing is lost; in slow networks pre-pull the image or use a registry mirror. With `state.enabled: false` nothing is written to disk, which also keeps the decrypted monitor settings (headers and bodies may hold tokens) out of the file system, but a restart while Proreta is unreachable stops the checks. See the [Specula runbook](../../../docs/runbooks/specula.md) for the buffer, the outage behaviour and the upgrade.

## Persistent state
`state.persistence.existingClaim` names a PersistentVolumeClaim, created by you in the release namespace (at least 1 GiB), that is mounted at the state directory instead of the `emptyDir`. Then the buffer, the cached schedule and the instance id survive a rollout, an eviction or a drain, so Proreta and the executor can be restarted together (for example by one Argo CD sync) without losing results, and the new pod checks from the cached schedule before Proreta answers. The supported combination is a `ReadWriteOnce` claim with the `Recreate` strategy and one replica, which keeps a single writer; `ReadWriteMany` is not supported. The chart creates no claim, so removing the release never deletes your data, and it sets `fsGroup` to the pod's group unless you set one. `state.sizeLimit` does not apply to a claim.
```sh
helm upgrade --install specula ... --set state.persistence.existingClaim=specula-state
```

The pod runs as a non-root user with a read-only root file system (only `/tmp` and the state directory are writable), no capabilities and no Kubernetes API token. Unknown values are rejected (`values.schema.json`).

## Rotating or revoking
Register a new Specula, update the Secret and restart the Deployment, then revoke the old one in Proreta. A revoked token makes the executor stop with an error; the Deployment then restarts in a loop until the Secret is replaced or the release is removed.
