# Cloud release and promotion — the full picture

On-demand companion to `SKILL.md` §7.6–7.7. Checked against the live triggers and pipelines on
2026-12-29.

## Which tag does what

| Tag | Trigger | Effect |
|-----|---------|--------|
| `ailang` `vX.Y.Z` | GitHub `release.yml` | CLI binaries on GitHub. No cloud deploy. |
| `ailang-ops` `v*` | Cloud Build `ailang-core-release` | 19 images, deploys TEST, smoke gate |
| `ailang-ops` final `vX.Y.Z` | Cloud Build `ailang-registry-validator-release` | redeploys the **live** package registry |
| `ailang-ops` `vX.Y.Z` | GitHub `release.yml` there | private `ailang-ops` binaries |

Until Stage 3C of M-PLATFORM-SPLIT (2026-12) the images were built from this repo's own tag; the old
`ailang-core-dev` trigger on this repo is disabled. The pipelines and Dockerfiles now live in
`ailang-ops` (`cloudbuild-{dev,release,registry-validator}.yaml`, `docker/`).

Cloud Build runs in project `ailang-multivac-deploy`, region **`europe-west3`**. Without `--region`,
`gcloud builds list` shows nothing, which looks as if the trigger never fired. `europe-west1` is
where the services are deployed, not where the builds run.

```bash
gcloud builds log <BUILD_ID> --project=ailang-multivac-deploy --region=europe-west3
```

## Versions

`ailang-ops` pins an AILANG release in `go.mod`. Its own tag need not equal that pin: an ops-only fix
takes the next free version and keeps the pin. So "prod runs v1.8.2" is ambiguous: say whether you
mean the `ailang-ops` version (image tags, promote) or the AILANG version (what the MCP reports).

`.github/workflows/ailang-bump.yml` checks hourly for a newer **final** AILANG release and opens one
PR per version. It never merges or tags, and does not reopen a bump PR that was closed.

## What an `ailang-ops` `v*` tag does (`cloudbuild-release.yaml`)

```
(0) CI gate     job `test` of that repo's CI must be green for the tagged commit (40 min
                budget). deploy-test waits on it, so red CI leaves TEST untouched.
(1) build       all 19 images → TEST registry, each :vA.B.C AND :latest. No allowFailure.
(2) deploy TEST core services + every executor job, via ailang-multivac's
                scripts/cloudbuild-lib.sh (cloned from its dev branch at run time).
(3) smoke gate  1. MCP serves the AILANG version pinned in go.mod
                2. MCP docs_search answers for it   3. coordinator /health
                4. dashboard API smoke (status codes only)
```

It **stops there**. If the CI gate failed, get CI green and retry the build. The 19 images are
`AILANG_IMAGES` in `cloudbuild-lib.sh`. executor-mcp is build-only here: its services do not exist
in test, so nothing smoke-tests it.

## Promote to prod (`promote-to-prod`, ailang-multivac)

```bash
scripts/release.sh promote core vA.B.C --dry-run       # guards + plan only
YES=1 scripts/release.sh promote core vA.B.C           # copy, retag, roll
```

`vA.B.C` is the `ailang-ops` version. `YES=1` (or `SKIP_CONFIRM=1`) is mandatory without a TTY;
`--dry-run` skips the prompt, so a passing dry run is NOT evidence the real command went ahead.

Guards, before anything is copied: a SUCCESSFUL `ailang-core-release` build exists for the tag, and
every image of the set carries `:vA.B.C` in test. A release candidate is refused. Then the images are
copied by version, prod `:latest` moves to them, jobs are pinned by digest and services roll on
`:latest`. No rebuild. Rollback: `promote core v<previous ailang-ops version>`. That does not roll
back the package registry, which never goes through promote.

Sets: `core`, `agents`, `agent`, `agent-pi`, `coordinator`, `dashboard`, `mcp`, `docparse`,
`billing`, `website-builder`; the last three follow their own repos' versions. There is no `all`.

Terraform and config travel by branch (`dev → test → prod`), never by promote. If a release needs new
terraform or config, push that branch first: `git log --oneline origin/prod..origin/dev`.

## Executor pin (after every `core` promote)

Promote rolls `ailang-executor-mcp-oauth` to the new image, but Terraform pins it by version. In
ailang-multivac, set `executor_mcp_image_tag` in `terraform/environments/prod/terraform.tfvars` to the
**`ailang-ops`** version you promoted (`vA.B.C`). Branch from `origin/prod`, never from `dev`, which
carries commits that are not released to prod.

```bash
git fetch origin && git worktree add --detach <dir> origin/prod && cd <dir>
# edit the one line, then check that `git diff` shows only that line
git commit -am "prod: pin executor-mcp to vA.B.C, the running image"
git push origin HEAD:refs/heads/prod-executor-vA.B.C
gh pr create --base prod --head prod-executor-vA.B.C --fill
```

Merging the PR **applies Terraform to prod** (`ailang-multivac-config-prod`). Make the same one-line
commit on `dev`. The build's plan must say `0 to add, 1 to change, 0 to destroy`, and the service must
then run the pinned tag, not `:latest`:

```bash
gcloud run services describe ailang-executor-mcp-oauth --project=ailang-multivac \
  --region=europe-west1 --format='value(spec.template.spec.containers[0].image)'
```

## Verifying a version is live

Cloud Run reports the linux/amd64 **child** digest of a buildx image, not the OCI index
digest a tag points at. Compare a service's `status.imageDigest` against
`crane manifest <img>:vX.Y.Z | jq .manifests[].digest`, not `crane digest`. The
coordinator (buildpacks, single manifest) is the one image where the two agree. Jobs
expose the digest only on executions (`gcloud run jobs executions describe …
--format 'value(template.containers[0].image)'`).

## Break-glass

If the pipeline is broken and prod needs a build now, `cloudbuild-dev.yaml` can be submitted at prod
from an **`ailang-ops`** checkout (`_TARGET_PROJECT=ailang-multivac,_PREFIX=ailang`). It builds
whatever is in that checkout, skips every gate and tags `:latest` only, so the registry does not
record which version prod runs. Get explicit approval, and promote a real version afterwards. This
has not been exercised since the move to `ailang-ops`.
