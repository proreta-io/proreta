# Releasing

For maintainers. A merge to `main` publishes nothing: images, charts and the GitHub release come from the `release` workflow (`.github/workflows/release.yml`), which runs for a pushed tag `vX.Y.Z` or `vX.Y.Z-<suffix>`.

## Tags

- The tag is `vX.Y.Z` or `vX.Y.Z-<suffix>` (`v1.0.0`, `v1.0.0-rc.1`). Anything else fails the workflow.
- The tagged commit must be on `main`.
- **A tag with a suffix is a pre-release; a tag without one is a final release.** A test release must therefore carry a suffix (`-rc.1`). A bare `v1.0.0` runs the final-release checks below and fails them until they are met.
- The Helm chart version and `appVersion` equal the tag without the `v`, so a pre-release chart is `1.0.0-rc.1`.
- Images are tagged with the full version, plus `X.Y` and `X` for a stable release (no moving `X` tag while the major version is 0) and never `latest`.

## What the workflow does

| Job | What |
|---|---|
| `verify-tag` | tag format, tag on `main`, baseline pin (final only), release notes (below) |
| `ci` | the full CI of `ci.yml`; nothing is published unless it is green |
| `image` | builds and pushes `proreta-backend`, `proreta-web` and `proreta-specula` for `amd64` and `arm64`, with a signed provenance attestation per image digest |
| `chart` | packages and pushes the charts `proreta` and `proreta-specula` to `oci://ghcr.io/proreta-io/charts`, with an attestation |
| `finalize` | checks anonymously that every image has both platforms and every chart has the right version, then creates the GitHub release (marked pre-release when the tag has a suffix). An existing release for the tag is left as it is |

A manual run of the workflow on a branch (`workflow_dispatch`) only builds the three images tagged `sha-<7 hex>`: no CI gate, no charts, no attestations, no release. Use it to test a build of an unmerged commit.

## Release notes

Release notes live in `docs/release-notes/<version>.md`; copy the template `X.Y.Z.md` and fill it in. `scripts/check-release-notes.sh` runs in `verify-tag`:

- **Final tag:** `docs/release-notes/X.Y.Z.md` must exist.
- **Pre-release tag:** a missing `docs/release-notes/X.Y.Z-rc.N.md` only warns. The check looks for the file named by the full version, so it never validates `X.Y.Z.md` for a pre-release; the GitHub release of a pre-release, however, uses `X.Y.Z.md` (the version without its suffix) as its text when that file exists.
- When the notes file exists, it needs a `## Migrations` heading if anything in `backend/migrations` changed since the previous tag (write `No migrations.` if none ships). The previous tag is the one just below this tag in version order; a pre-release sorts below its release; `none` for the first tag.
- When the baseline migration differs from the previous tag's, the notes must mention the `baseline` and say `new installation` or `reinstall`, because there is no upgrade path across a changed baseline.

## Cutting a pre-release

1. `main` is green. Write `docs/release-notes/X.Y.Z.md` and merge it.
2. Tag a commit on `main` and push the tag:
   ```sh
   git tag v1.0.0-rc.1 <commit>
   git push origin v1.0.0-rc.1
   ```
3. Watch the `release` run to the end (`verify-tag`, `ci`, `image`, `chart`, `finalize`).
4. **First release only: make the packages public.** GHCR creates a new package private. In the organization's package settings change the visibility of `proreta-backend`, `proreta-web`, `proreta-specula` and of the chart packages `charts/proreta` and `charts/proreta-specula` to public. `finalize` reads them without a login and fails while one is private; after changing the visibility, re-run the failed `finalize` job.
5. Test the release as an operator would: install from the OCI chart and verify the attestations ([installation guide](install.md#installing-from-the-oci-registry), [Verifying a release](install.md#verifying-a-release)).

A pre-release passes without the baseline pin. If the test finds a problem, fix it on `main` and tag the next one (`-rc.2`).

## Cutting a final release

The baseline migration is frozen at the final tag, not before ([database migrations](runbooks/migrations.md)). Pin it last, after the last change to the baseline:

1. Append the hash of every migration the release ships for the first time, the baseline first, to `backend/migrations/released.sha256`:
   ```sh
   cd backend/migrations && shasum -a 256 20261119111332_baseline.sql >> released.sha256
   ```
   Never change or delete an existing line. Merge this through a pull request. Any later edit of a pinned file fails `TestReleasedMigrationsUnchanged`.
2. Check the pin: `bash scripts/check-baseline-pinned.sh X.Y.Z`.
3. Make sure `docs/release-notes/X.Y.Z.md` is final (see above).
4. Tag the merge commit on `main` with `vX.Y.Z` and push the tag.
5. Watch the run, then check the GitHub release and the attestations as for a pre-release.

## When a run fails

- **`verify-tag` or `ci` failed:** nothing was published. Fix the cause on `main` through a pull request, delete the tag (`git push origin :refs/tags/vX.Y.Z`, `git tag -d vX.Y.Z`) and tag the new commit.
- **`image` or later failed:** images may already exist under this version. Re-run the failed jobs when the cause is transient (a registry error, a private package); otherwise do not reuse the version, publish the next one.
