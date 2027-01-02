---
sidebar_position: 7
title: Publishing Your Package
reviewed: 2026-12-28
reviewBy: 2027-03-28
---

# Publishing Your Package

Share packages locally via `{ path = "../pkg" }` in `ailang.toml` during development, or publish immutable versions to the AILANG registry with `ailang publish`.

## Publish Workflow in One Screen

```mermaid
flowchart LR
    M["ailang.toml + CHANGELOG.md + AGENT.md"] --> Q["ailang pkg quality ."]
    Q --> D["ailang publish --dry-run"]
    D --> P["ailang publish --key-file publisher.key"]
    P --> V["Validator: Check + Z3 Verify + v2 Identity"]
    V --> R["GCS Registry + Cascade Notification"]
```

```bash
ailang pkg quality .                       # Local + server-equivalent quality report
ailang publish --dry-run                   # Build preview tarball & print SHA256 digests
ailang publish --key-file /private/pub.key # Upload with mode 0400/0600 scoped key file
```

## Quality Report Gates (`PUBnnn`)

`ailang publish` and `ailang pkg quality .` run the exact checks enforced by the registry validator:

| Provenance | Checks Included | Gates Publish? |
|---|---|---|
| `server` | `ailang check --package`, Z3 `ailang verify --package`, v2 interface identity, `[effects].max`, `[release].kind` + `CHANGELOG.md`, `PUBnnn` docs/style | **Yes** — validator recomputes and enforces |
| `attested` | `ailang test --package` + staged `_smoke.ail` | Locally yes (`--no-run` skips); banked as `attested_by` badge on registry |

- **Stability gates:** `experimental` blocks on compile failures, refuted contracts (`PUB006`), missing release metadata (`PUB001`/`PUB002`), and v2 skew (`PUB005`); `stable`/`frozen` also gate on tests, effect ceilings, and contract coverage.
- **Discoverability & hygiene:** `PUB008` (`license_url`), `PUB018` (`ai_summary`), `PUB021` (`[metadata].repository` for `pkg:` inbox routing), `PUB022` (`AGENT.md` mentions exports), `PUB023` (export overlap check), `PUB024` (stale `_namedtest_body_*.ail` debris), and `PUB025` (`[release].kind` vs measured A/B/C class).
- **Checkpointed dependencies:** a path dependency declared `resolve = "checkpoint"` is published as the **lowest registry version whose content hash equals the checkpoint your lock names**, never its local manifest version. When no published version has those bytes, publish refuses with `PUB026` ("publish `<dep>` first") and nothing is published; a registry that cannot be reached is reported as a lookup failure, not as `PUB026`.
- **Published-view smoke staging:** Smoke runs rewrite local `{ path = ... }` deps to exact published versions in a temporary lock (`PUB015` surfaces root setup failures within a 2048-byte excerpt) without altering your working `ailang.toml`/`ailang.lock`.

## Release Metadata, v2 Signatures & Nested Packages

Every publish requires `[release].kind` (`security | fix | feature | breaking`) and a matching `## <version>` entry in `CHANGELOG.md`:

```toml
# ailang.toml
[package]
name = "myorg/ext_foo"
version = "0.2.1"
edition = "1"
ailang = ">=0.64.0"

[release]
kind = "fix"
```

- **v2 Contract Signatures (`interface_hash_v2` & `interface_signatures`):** Exports carry type signatures, class constraints (`Eq[a]`, `Num[a]`), `literals`, and contract lines (`<module>:contract:<fn>:<clause>` + `meta:contracts:v1`). Contracts do not alter `interface_hash_v2`, so publisher/validator hashes agree, while tightening `requires` under an unchanged type classifies as breaking **Class C** (`affected_exports` listed on cascade notices). Mismatched toolchains fail with `PUB005`.
- **Nested `ailang.toml` packages:** Subdirectories containing their own `ailang.toml` are separate packages — excluded from the parent's compilation, content hash, and tarball so a monorepo can publish a dependency-free core alongside higher-level packages.
- **Path-dep rewriting:** During `ailang publish`, `{ path = "../dep" }` entries are rewritten to exact published registry versions inside the uploaded tarball (leaves must be published before dependents).
- **Consumer docs:** `ailang pkg docs <vendor/name>` prints the package's `AGENT.md` and `pkg/<vendor>/<name>/...` import paths.

## Licence and Sources

A package states its licence, carries the licence text, and lists what it is based on:

```toml
[package]
license = "Apache-2.0"          # an SPDX expression: https://spdx.org/licenses/

[attribution]
sources = "listed"              # "none" if there are no outside sources
ai = "generated"                # optional: none | assisted | generated
ai_note = "Written by coding agents from the papers listed; reviewed by the maintainers."
expected_values = "worked out by hand"   # optional: where test values come from

[[attribution.source]]
name = "example-stats"
version = "2.1.0"               # a release, a commit, or the date it was read
url = "https://example.org/example-stats"
authors = "The example-stats developers"
license = "BSD-3-Clause"        # NOASSERTION when none is stated
relation = "ported-from"
what = "the fitting routine"
files = ["fit.ail"]             # optional
changes = "Rewritten in AILANG."  # optional

[[attribution.source]]
citation = "Author, A. (2001). A method. Journal of Examples 1(1), 1-2."
url = "https://doi.org/..."
relation = "method-from"
```

`ailang init package` starts a new package with `license = "Apache-2.0"` and writes the matching `LICENSE`. That is a proposal, not a rule: `--license <SPDX id>` picks another licence, and you can change both files at any time. AILANG carries only the Apache-2.0 text; for any other licence, add its text as `LICENSE` yourself. An existing `LICENSE` is never replaced. If the package folder or the repository around it already has a different licence file, `license` is left as a comment for you to fill in. `ailang init motoko-extension` works the same way.

Nothing fills in a missing licence later: not `ailang publish`, not the registry, not its pages. Only the author can license their code, so a package that states no licence is shown without one.

An entry has a `name` (a project) or a `citation` (a publication). List a source once for each relation it has:

| `relation` | Meaning |
|---|---|
| `ported-from` | Code was translated or adapted |
| `close-to` | The code is close to this implementation, however it came to be written |
| `data-from` | Tables, constants or test data |
| `method-from` | A published method was followed, not code |
| `specification` | A standard or format was implemented |
| `interface-from` | Names or behaviour are modelled on it |
| `checked-against` | Its results were really run and compared |
| `inspired-by` | General inspiration |

The first three also need `license`, and `what` or `files`; for a project, `version` and `url` too.

**Record sources while you work, not from memory afterwards.** If you do not know, leave `[attribution]` out: the package is then shown as "not declared", which is better than a guess.

**Files.** `LICENSE`, `LICENSE.txt`, `LICENSE.md`, `NOTICE`, `THIRD_PARTY_NOTICES.md` and the `LICENSES/` folder at the package root are published with the code. Most permissive licences ask for their notice to travel with it: put the project's name, copyright line and licence text in `THIRD_PARTY_NOTICES.md`.

| Code | Reports |
|---|---|
| `PUB033` | `license` is missing or not an SPDX expression |
| `PUB034` | No licence text in the package |
| `PUB035` | `[attribution]` is missing, incomplete or contradicts itself |
| `PUB036` | No notice found for a `ported-from` or `close-to` project |
| `PUB037` | The licence conflicts with that of a source or dependency, or needs a person to look |
| `PUB038` | A comment or data file names a source that is not listed |
| `PUB039` | Wording such as "clean-room" that a reader cannot check |

All seven are warnings and none blocks a publish. `ailang pkg quality --strict` fails on `PUB033` to `PUB037`, except where `PUB037` only asks for a review.

- **What this shows and what it does not.** Everything here is declared by the author. The checks compare statements with each other and with the files. They cannot tell whether a source was left out, and they are not legal advice. `PUB037` uses a small table; any pair of licences it does not cover needs review.
- **Dependencies.** The registry resolves dependencies itself and checks the versions it gets. The list from `ailang pkg quality` is a preview and names its versions, so you can compare.
- `ailang pkg info` and `ailang pkg docs` show the licence and the sources. `[metadata] inspired_by` still works and is shown beside them.

## Scoped Publish Keys & CI

Prefer `--key-file PATH` (regular non-symlink file owned by you, mode `0400` or `0600`, `<= 16 KiB`, not inherited by child processes) over `AILANG_REGISTRY_API_KEY`:

| Key Kind | Scope Example | Authority |
|---|---|---|
| Scoped (`ailr_...`) | `myorg/*`, `sunholo/my_pkg` | Publish matching globs; stamps `published_by` |
| Superuser | `*` (maintainers only) | Mint/revoke keys (`ailang pkg key create\|list\|revoke`), hide and remove versions, rebuild index |

<details>
<summary>GitHub Actions publish workflow & verifying published packages</summary>

```yaml
# .github/workflows/publish.yml
name: Publish to AILANG registry
on:
  push:
    tags: ['v*']
jobs:
  publish:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: sunholo-data/setup-ailang@v1
        with: { version: latest, cache: true }
      - name: Publish
        env:
          AILANG_REGISTRY_API_KEY: ${{ secrets.AILANG_REGISTRY_API_KEY }}
        run: ailang publish
```

```bash
ailang pkg info myorg/ext_foo --refresh
ailang lock && jq '[.packages[] | select(.name=="myorg/ext_foo") | {name, version, source}]' ailang.lock
```

</details>

## When the Validator Stops the Check {#check-budgets}

The registry runs `ailang check --package .` with a memory cap and a limit of 200 seconds. A package that exceeds one is refused with HTTP 422 and nothing is published. This is not a compile error: the package may be valid.

The refusal gives the numbers:

| Part | Meaning |
|---|---|
| Memory cap, and where it is from | The server's memory limit less room for the server itself. `fallback` means no limit could be read |
| Sampled peak | The highest resident memory seen, read every 100 ms. A shorter spike can be missed |
| Wall | How long the check ran. Downloading dependencies is not included |
| Platform, `GOMAXPROCS`, `GOMEMLIMIT` | What the check ran on. `GOMEMLIMIT` is 64 MiB under the cap: it makes Go collect garbage harder before the cap is reached |

A measurement on your own machine does not compare with these: the architecture, the number of CPUs and the sandbox differ, and your dependencies are already compiled. The refusal therefore includes a `docker run` command to run in the package directory. It uses the validator's image, CPU count and memory, works on a copy of the package, and starts without a compile cache. Path dependencies outside the directory are not visible to it. Docker is still not the same sandbox, so expect a difference.

If the check is too expensive there too, look for:

- **Wide records and long `let` chains.** A record with many fields that passes through many `let` bindings is a known expensive shape. Try splitting the record or the function.
- **Dependencies.** They are compiled from nothing on every publish. Drop the ones you do not need, or split the package.

If it passes there with room to spare, send the refusal text to AILANG core.

For each version published since this was added, `metadata.json` has `validation.check_peak_rss` (bytes) and `validation.check_wall_ms`. A missing value was not measured.

## Moving a Module Without Breaking Dependents

To move a module to another package (for example into a smaller core package), leave a
**facade** at the old path that re-exports it:

```ailang parse
module docparse/types/document
export import pkg/sunholo/docparse_core/types/document
  (Block, Heading, Text, Table, ParsedDocument) @deprecated("pkg/sunholo/docparse_core/types/document")
```

Dependents compile unchanged: the names keep their identity, and a dependent needs no
direct dependency on the new package. Each name they import through the line warns
`TC_DEPRECATED_001` with the new path. The facade's signature lines are the moved
module's lines, so the release measures as no removal. Removing the facade later is a
class C change.

The facade package's `[effects].max` must cover the functions it re-exports: re-exporting
a `! {Net}` function under `max = []` fails `ailang check` and names the function.

## Hiding and Removing Versions

Only the registry's maintainer can do this. To ask for it, or to report a problem, see [Reporting a package](./report-a-package.md).

| State | Offered by search, `@latest` and `install` | Projects that lock it | Files |
|---|---|---|---|
| active | yes | work | available |
| hidden | no | keep working, with a warning | available |
| removed | no | fail when they have to download it, with the reason | deleted; kept privately for 12 months |

```bash
ailang pkg unpublish vendor/name@1.2.0 --hide --category licence   # stop offering it
ailang pkg unpublish vendor/name@1.2.0 --restore                   # offer it again
ailang pkg unpublish vendor/name@1.2.0 --category author-request   # remove it, for good
```

- The date, the category (`licence`, `security`, `author-request`, `other`) and a one-line note are public and are never edited; later changes are added. `--note` sets the note.
- The record of a removed version stays: what was published, when, and its hashes. **Its number can never be published again.**
- Copies people already downloaded are not affected, and web caches may serve a removed file for up to an hour.
- `ailang` 1.7.0 and older do not know these states. They are not offered hidden versions either, but show no warning, and report a removed one as "not found".

## Current Limitations

- **Central key minting:** No self-serve signup; request a scoped key from maintainers.
- **Immutable versions:** A published version never changes. Publish a patch bump (`x.y.(z+1)`) to supersede a broken release.
- **Single public registry:** Private packages use `{ path = ... }` or git dependencies inside a repo.

## Related Guides

- [Package System](./packages.md) — `ailang.toml`, atomic `ailang.lock`, effect ceilings
- [Autonomous Package Updates](./autonomous-package-updates.md) — downstream PR cascades
- [Reporting a package](./report-a-package.md) — licence, credit or security problems
- [Extension Packages](./extension-packages.md) — `experimental` plugin registry generator
