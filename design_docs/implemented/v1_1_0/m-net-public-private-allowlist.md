# M-NET-PUBLIC-PRIVATE-ALLOWLIST: Operator Allowlist for Private CIDRs & Hosts Under `Net[scope=public]`

**Status**: Implemented (core + CLI) / Planned (v1.1.0 release)
**Target**: v1.1.0
**Priority**: P1 (High — unblocks VPC/VNet private-endpoint storage fetches under `Net[scope=public]` without weakening SSRF defaults)
**Estimated**: ~4 hours
**Source**: `inbox_1796117302960_d048e9b9` (2026-12-01, `docparse` — Azure Private Link / AWS PrivateLink presigned URLs refused under `Net[scope=public]`)
**Related**: `design_docs/implemented/v0_52_0/m-net-scope-public.md` (#1522), `design_docs/planned/ailang-core-triage/serve-api-net-ssrf-surface-1522.md`

## Problem

`Net[scope=public]` (M-NET-SCOPE-PUBLIC, #1522) blocks loopback, link-local (including cloud metadata), RFC 1918, IPv6 ULA (`fc00::/7`), CGNAT/Tailscale (`100.64.0.0/10`), and `0.0.0.0/8` for every hop, regardless of process-level `--net-allow-localhost` / `--net-allow-metadata` flags.

Inside a customer VPC or VNet, presigned Azure Blob or S3 URLs resolve via Private Link / VPC endpoints to private RFC 1918 / ULA / CGNAT IP addresses (e.g. `myacct.privatelink.blob.core.windows.net` → `10.20.4.12`). Today `internal/effects/net_authorize.go` (`destinationPolicy.validateIP`) refuses every private IP with `(no override available)`, so a `Net[scope=public]` service cannot fetch customer storage inside its own private network without abandoning `Net[scope=public]`.

## Current Code & Gaps

Verified against `origin/feat/v1.1.0-wave2-ai-stdlib` (`12cc56f29`):

- **`internal/effects/context.go`**: `NetContext` (lines 227–242) carries `AllowHTTP`, `AllowLocalhost`, `AllowMetadata`, `AllowedDomains`, `RefuseProxy`, `SensitiveHeaders`, but no private CIDR or private hostname allowlist.
- **`internal/effects/net_ipclass.go`**: `EffectiveIP` unwraps IPv4-mapped (`::ffff:`), NAT64 (`64:ff9b::/96`, `64:ff9b:1::/48`), and IPv4-compatible (`::a.b.c.d`) addresses. No explicit `IsCloudMetadata` helper exists; `169.254.169.254` is checked inline inside `ip.IsLinkLocalUnicast()`, and AWS IMDSv2 IPv6 (`fd00:ec2::254`) only happens to be caught by `ip.IsPrivate()` (because `fd00::/8` is inside `fc00::/7`).
- **`internal/effects/net_authorize.go`**:
  - `netPolicy(ctx)` (lines 70–98) derives `destinationPolicy` and forces `allowLocalhost` and `allowMetadata` off when `ctx.NetScopePublic()` is true.
  - `validateIP(ip)` (lines 225–262) unconditionally blocks `ip.IsPrivate()` and `IsSharedAddressSpace(ip)`.
  - `forTarget(u)` (in `net_allow.go:167–175`) computes per-hop policy overrides (currently port-qualified loopback grants).
  - `forRedirectHop()` (lines 350–359) strips `allowLocalhost`, `allowMetadata`, and `noLoopbackGrant` on every redirect hop.
- **`cmd/ailang/net_flags.go` & `internal/runner/handlers.go`**: `registerNetDestFlags` shares `--net-allow-domains`, `--net-timeout`, `--net-max-bytes`, and `--stream-allow-domains` across `ailang run` and `ailang serve-api`, wired through `runner.SetupNet`.

## Exact API, CLI & Security Design

### 1. Operator-Controlled Flags & Environment Variables (Off by Default)

Added to `registerNetDestFlags` (shared by `ailang run` and `ailang serve-api`) and `internal/config/compiler.go`:

| CLI Flag | Env Var (fallback when flag unset) | Syntax | Default |
|---|---|---|---|
| `--net-allow-private-cidrs` | `AILANG_NET_ALLOW_PRIVATE_CIDRS` | Comma-separated CIDRs or bare IPs (e.g. `10.20.0.0/16,fd12:3456::/32,10.20.1.5`) | empty (all private IPs blocked) |
| `--net-allow-private-hosts` | `AILANG_NET_ALLOW_PRIVATE_HOSTS` | Comma-separated exact hostnames or `*.suffix` wildcards (e.g. `*.privatelink.blob.core.windows.net,storage.internal`) | empty (no host may resolve to a private IP) |

- **Fail-fast validation**: `runner.SetupNet` validates every CIDR via `effects.ParsePrivateCIDR` and every host pattern via `effects.ParsePrivateHost` (rejecting empty entries, slashes, ports, bare `*`, `localhost`, and IP literals in the host list). Malformed entries fail startup immediately (no silent fallback).
- **Startup visibility**: `ailang serve-api` logs active private CIDRs and private hosts at startup whenever non-empty.
- **Orthogonal to `--net-allow-domains`**: `--net-allow-domains` continues to restrict *which* destinations may be contacted at all; `--net-allow-private-cidrs` / `--net-allow-private-hosts` only relax the private-IP rejection for matching targets.

### 2. `NetContext` & `destinationPolicy` Semantics

- `NetContext` adds:
  - `AllowedPrivateCIDRs []string`
  - `AllowedPrivateHosts []string`
- `net_ipclass.go` adds `IsCloudMetadata(ip net.IP) bool`, matching `169.254.169.254` (GCP/AWS/Azure IPv4 IMDS) and `fd00:ec2::254` (AWS IPv6 IMDSv2) on `EffectiveIP(ip)`.
- **Security invariants in `validateIP(ip)` (checked in exact order on `EffectiveIP(ip)`)**:
  1. **Loopback** (`127.0.0.0/8`, `::1`): controlled exclusively by `allowLocalhost` (always `false` in `Net[scope=public]` and redirect hops). Private allowlists NEVER admit loopback.
  2. **Cloud metadata** (`169.254.169.254` and `fd00:ec2::254`) — **checked BEFORE `ip.IsPrivate()` and BEFORE any private allowlist**:
     - Allowed ONLY when `p.allowMetadata` is true (bare `Net` hop-0 with `--net-allow-metadata`).
     - ALWAYS refused under `Net[scope=public]`, on redirect hops, and whenever `--net-allow-metadata` is unset — **even if** `169.254.0.0/16`, `169.254.169.254/32`, `fd00::/8`, `fd00:ec2::254/128`, `0.0.0.0/0`, `::/0`, or a matching hostname is in the private allowlist.
     - Because `EffectiveIP` runs first, IPv4-mapped (`::ffff:169.254.169.254`), NAT64 (`64:ff9b::a9fe:a9fe`, `64:ff9b:1::a9fe:a9fe`), and IPv4-compatible (`::169.254.169.254`) forms are equally blocked.
  3. **Private (`ip.IsPrivate()`) & shared address space (`100.64.0.0/10`)**:
     - Permitted if `p.targetPrivateHostAllowed` (set per hop by `forTarget(u)` when `u.Hostname()` matches `p.allowedPrivateHosts`) OR `ip` is contained in any parsed `p.allowedPrivateCIDRs`.
     - Otherwise refused with `E_NET_IP_BLOCKED`.
  4. **This-network (`0.0.0.0/8`), other link-local (`169.254.0.0/16`, `fe80::/10`), unspecified (`0.0.0.0`, `::`), multicast**: ALWAYS refused; private allowlists never open them.
- **Redirect hop re-checking**:
  - `forRedirectHop()` resets `allowLocalhost = false`, `allowMetadata = false`, `noLoopbackGrant = true`, and `targetPrivateHostAllowed = false`, while keeping `allowedPrivateCIDRs` and `allowedPrivateHosts`.
  - Both `checkRedirect` (pre-dial) and `netProxyRoundTripper.RoundTrip` (per-hop, post-DNS `resolvePinned`) re-evaluate `forTarget(req.URL)` on each redirect hop:
    - A hop to a non-allowlisted private IP or non-allowlisted hostname resolving to a private IP is refused (hop-0 host allowance never leaks to hop-1).
    - A hop to cloud metadata (`169.254.169.254` / `fd00:ec2::254`) is ALWAYS refused.
    - A hop to an allowlisted private CIDR or allowlisted private host (e.g. Azure Blob / S3 PrivateLink shard redirect) succeeds.

## Implementation Plan

1. `internal/effects/net_ipclass.go`: add `IsCloudMetadata(ip net.IP) bool` covering `169.254.169.254` and `fd00:ec2::254`.
2. `internal/effects/net_private_allow.go`: add `ParsePrivateCIDR`, `ParsePrivateHost`, `parsePrivateCIDRs`, `parsePrivateHosts`, and `isAllowedPrivateHost`.
3. `internal/effects/context.go`: add `AllowedPrivateCIDRs` and `AllowedPrivateHosts` to `NetContext`.
4. `internal/effects/net_allow.go` & `internal/effects/net_authorize.go`: wire `allowedPrivateCIDRs`, `allowedPrivateHosts`, `targetPrivateHostAllowed` into `destinationPolicy`, `netPolicy`, `forTarget`, `forRedirectHop`, and `validateIP` (with `IsCloudMetadata` ahead of `IsPrivate`).
5. `internal/config/compiler.go`, `internal/runner/handlers.go`, `cmd/ailang/net_flags.go`, `cmd/ailang/main_run.go`, `cmd/ailang/main_run_exec.go`, `cmd/ailang/serve_api.go`: wire `--net-allow-private-cidrs` / `--net-allow-private-hosts` and `AILANG_NET_ALLOW_PRIVATE_CIDRS` / `AILANG_NET_ALLOW_PRIVATE_HOSTS` with startup validation and `serve-api` startup logging.
6. `internal/effects/net_private_allow_test.go` + `internal/runner/handlers_test.go` + `cmd/ailang/serve_api_net_allow_test.go`: unit and SSRF security tests.

## Acceptance Criteria & Tests

- Allowed private CIDR (`10.20.0.0/16`) succeeds under both bare `Net` and `Net[scope=public]`.
- Allowed private host (`*.privatelink.blob.core.windows.net`) resolving to a private IP succeeds under `Net[scope=public]`; an unrelated host resolving to the same private IP is refused.
- Non-allowlisted private IP (`10.99.0.5`, `192.168.1.1`, `172.16.0.5`, `fd99::1`) is refused.
- Cloud metadata `169.254.169.254` (including `::ffff:169.254.169.254` and `64:ff9b::a9fe:a9fe`) and `fd00:ec2::254` are ALWAYS refused even when covered by `169.254.0.0/16`, `fd00::/8`, `0.0.0.0/0`, `::/0`, or an allowlisted private host (both with `Net[scope=public]` + `AllowMetadata=true` and bare `Net` + `AllowMetadata=false`).
- Loopback (`127.0.0.1`, `::1`) and non-metadata link-local (`169.254.1.1`, `fe80::1`) remain refused even if covered by a private CIDR or host.
- Redirects re-check the allowlist: redirect from allowlisted host to non-allowlisted host/IP is refused; redirect to metadata is ALWAYS refused; redirect to an allowlisted CIDR/host succeeds.
- CLI flags and env vars validate malformed CIDRs/hosts at startup and pass through `runner.SetupNet` for both `run` and `serve-api`.
