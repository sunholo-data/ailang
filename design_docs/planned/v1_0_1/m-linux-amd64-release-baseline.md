# M-LINUX-AMD64-RELEASE-BASELINE — Restore the Linux x64 CPU baseline

**Status**: Planned

**Target**: v1.0.1

**Priority**: P1

**Estimated**: 1–2 engineering days, including Linux CI validation

**Dependencies**: A baseline amd64 GNU/Linux build environment, GNU binutils, a baseline CPU execution environment

**Issue**: [#2660](https://github.com/sunholo-data/ailang/issues/2660)

## Problem and verification

The final v1.0.0 Linux x64 binary requests x86-64-v3. Users with older CPUs and some Rosetta Linux VMs cannot launch it. The reporter observed the loader refusal on rc.4. On December 10, static inspection independently confirmed that the final release carries the same requirement. [v1.0.0 release](https://github.com/sunholo-data/ailang/releases/tag/v1.0.0)

| Artifact check | Result on the published v1.0.0 archive |
|---|---|
| SHA-256 | `4752af62cf2d9f327f1f859a8ba8da6b2a8e687a9724a40ad1a9c44e8d879f82`, matching the published checksum |
| GNU ELF property | `GNU_PROPERTY_X86_ISA_1_NEEDED` (`0xc0008002`) is `0x7`, marking baseline, v2 and v3 as required |
| Go build record | `GOARCH=amd64`, `GOAMD64=v1`, `CGO_ENABLED=1`, `github.com/mattn/go-sqlite3 v1.14.53` |
| Dynamic libc requirements | The highest version in the binary's ELF version-needs table is `GLIBC_2.34` |

At dev commit `689615226`, the release matrix builds Linux x64 natively on `ubuntu-latest` and archives the resulting executable. The reporter traced one possible source of the higher ISA requirement to the C runtime startup objects. The exact startup object on the hosted runner has yet to be inspected. [Release workflow](https://github.com/sunholo-data/ailang/blob/689615226/.github/workflows/release.yml#L229-L300)

The local stores register the cgo-backed SQLite driver. The selected driver's cgo-disabled implementation reports a stub error when opening a database. Preserving working SQLite is a release acceptance criterion. [SQLite opener](https://github.com/sunholo-data/ailang/blob/689615226/internal/sqliteopen/sqliteopen.go#L38-L42)

## Proposed change

1. Build the `linux.x64.ailang` matrix entry in a digest-pinned baseline amd64 build environment with `CGO_ENABLED=1`, `GOAMD64=v1` and the existing release Go version and linker flags. Start with an Ubuntu 22.04 baseline userspace as a candidate. Record the selected image digest, compiler, libc package architecture and the ISA property of the linked startup object during qualification. Select the image on the strength of the resulting binary's checks below.
2. Before the Unix artifact upload, unpack the x64 archive into a fresh directory. Confirm ELF64 x86-64, a readable note table and working inspection tools. Reject any `GNU_PROPERTY_X86_ISA_1_NEEDED` bits above baseline, including future levels. An absent ISA-needed property on a valid ELF is permissible if the baseline execution smoke passes. Inspect version requirements as well and reject a new glibc requirement above 2.34. An inspection failure must fail the job.
3. Execute that archive member on a baseline amd64 CPU or under an explicitly configured Linux emulator with baseline system libraries. Record the CPU model and validate that the guest lacks v2 and v3 before accepting the smoke result. Run `ailang version`, then initialize an isolated local SQLite message store, write a unique message and retrieve it in a second CLI process. Give the fixture a temporary home and select local storage explicitly.
4. Exercise the build and guard on a PR before tagging. Reuse the same verification logic in the release build so an inspection or smoke failure prevents upload. The current release-workflow manual dispatch runs only the existing release gate, so it cannot supply artifact evidence.

**Change surface.** The expected changes are the Linux x64 entry and pre-upload verification in `.github/workflows/release.yml`, a small verification helper under `tools/ci/`, its PR test invocation, and a release-note entry. Existing asset consumers look up the archive by its current name. [Setup action design](../../implemented/v0_18_11/m-ci-setup-ailang-action.md) · [Release gate design](../v1_0_0/m-v1-release-gates.md)

## Decisions before implementation

| Owner | Decision | Recommendation |
|---|---|---|
| Maintainer | CPU and libc compatibility for the patch release | Accept baseline x86-64 with working SQLite and a glibc floor no higher than the published v1.0.0 binary |
| Implementer | Exact build image, digest and baseline execution fixture | Qualify both in CI and record the selected versions with the evidence |

## Acceptance and release evidence

- [ ] The guard rejects the final v1.0.0 artifact for its v3 requirement. A malformed ELF and an unavailable inspector each fail explicitly.
- [ ] A candidate archive passes the ISA and glibc checks and the SQLite write/read round trip on the qualified baseline CPU. Keep the CPU flags and artifact SHA-256 with the run.
- [ ] The PR build and release job use the same artifact verification helper. A deliberately failing check prevents the x64 artifact upload.
- [ ] Required CI passes and the patch release notes identify the repaired asset. Following normal release approval, compare the published archive digest with the validated candidate.

## Axiom compliance

A1 determinism +1 for pinning build inputs, A5 bounded verification +1 for finite artifact checks, A7 machines first +1 for a machine-readable ISA condition, and A11 structured failure +1 for identifying the failed artifact check. A2, A3, A4, A6, A8, A9, A10 and A12 score 0. Net +4.

## Verification limits

This design was checked against the released artifact, its published digest, the Go build record, the ELF notes and the release source. Candidate Linux builds, guest execution, SQLite operation on that guest, and the reporter's Rosetta environment remain to be tested.
