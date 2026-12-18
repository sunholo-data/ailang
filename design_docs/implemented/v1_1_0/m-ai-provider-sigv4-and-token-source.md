# M-AI-PROVIDER-SIGV4-AND-TOKEN-SOURCE: AWS SigV4 (Bedrock) and Short-Lived Token-Source Auth Shapes for `[[ai_provider]]`

**Status**: Planned
**Target**: v1.1.0
**Priority**: P1 (High — eliminates long-lived static API keys and sidecar proxies for AWS Bedrock, Azure OpenAI/Foundry, and GCP Workload Identity deployments)
**Estimated**: ~2 days (2 milestones)
**Source**: `inbox_1796117297497_00174174` (2026-12-01, `docparse` — `[[ai_provider]]` SigV4 Bedrock + managed-identity token-source auth)
**Related**: `design_docs/planned/v0_15_0/m-ai-provider-config.md`, `design_docs/planned/v1_1_0/m-cli-args-json-and-crypto-hmac-bytes.md`

## Problem

Config-driven `[[ai_provider]]` blocks in `ailang.toml` currently support only static-key auth shapes (`bearer`, `x-api-key`, `query-param`, `none`) plus static `auth_headers` with `${ENV_VAR}` interpolation. Two cloud-native authentication shapes are missing:

1. **AWS SigV4 (Amazon Bedrock)**: Services running on ECS, EKS (IRSA / Pod Identity), or EC2 authenticate to `bedrock-runtime.<region>.amazonaws.com` via IAM role credentials (container credentials endpoint, web-identity token file, or IMDSv2) and per-request AWS Signature Version 4 signing over the HTTP method, URL, headers, and SHA-256 body hash.
2. **Short-lived bearer token source (Azure Managed Identity & Workload Identity)**: Services targeting Azure OpenAI / Azure AI Foundry (via Azure IMDS `169.254.169.254/metadata/identity/oauth2/token` or App Service / Container Apps `IDENTITY_ENDPOINT`), GCP Workload Identity outside Cloud Run, or OIDC token brokers need to fetch a short-lived bearer token from an HTTP endpoint (or operator-approved command), cache it until shortly before expiry, and refresh automatically.

Without these two auth shapes, self-hosted deployments must either store long-lived static keys in secret managers or maintain an OpenAI-compatible proxy sidecar solely to hold cloud workload identity.

## Current Code & Gaps

Verified against `origin/feat/v1.1.0-wave2-ai-stdlib` (`12cc56f29`):

- **`internal/pkg/ai_provider.go`**:
  - `AIProviderSchemaV1 = 1` (line 20).
  - `validAuthTypes` (lines 33–38) admits only `"bearer"`, `"x-api-key"`, `"query-param"`, `"none"`.
  - `AIProviderAuth` (lines 70–74) has only `Type`, `Env`, `Name`.
  - `validateAIProviders` (lines 203–229) enforces `auth.env` for every `auth.type != "none"`.
- **`internal/ai/configdriven/auth.go`**:
  - `applyAuth(req *http.Request, spec *pkg.AIProviderSpec, env ...func(string) string)` (line 27) is synchronous, takes no `context.Context` and no request `body []byte`, and assumes static header/query mutation.
- **`internal/ai/configdriven/provider.go`**:
  - `Provider` (lines 38–42) holds only `spec`, `httpClient`, `envLookup` — no token/credential cache.
  - `Generate` (lines 151–187) builds `body`, then calls `http.NewRequest(http.MethodPost, p.spec.Endpoint, nil)` and `applyAuth(authReq, ...)` **without** passing `body` or `ctx`, before handing `URL`, `Headers`, and `Body` to `ai.DoJSON`.
- **`internal/ai/configdriven/streaming.go`**:
  - `buildStreamRequest` (lines 47–120) calls `buildStreamHeaders(spec, lookup)` without `ctx`, `url`, or the finalized `bodyBytes` (after `injectStreamFlag`), so body-dependent signing (SigV4) cannot yet run on streaming requests.
- **`internal/ai/configdriven/frozen.go`**:
  - `WithFrozenAuthEnvironment()` (lines 9–22) captures only `spec.Auth.Env` and `${VAR}` references in `AuthHeaders`, missing AWS/Azure ambient identity env vars.

## Exact Schema & Runtime Design

All additions are **additive** within `schema_version = 1` (existing manifests remain valid).

### 1. `auth.type = "aws-sigv4"` (Bedrock & AWS-Signed Endpoints)

```toml
[[ai_provider]]
schema_version = 1
name = "bedrock"
endpoint = "https://bedrock-runtime.us-east-1.amazonaws.com/model/${MODEL}/invoke"
request_shape = "anthropic_messages"
response_path = "$.content[0].text"

[ai_provider.auth]
type = "aws-sigv4"
service = "bedrock"                 # required; SigV4 service name (e.g. "bedrock")
region = "us-east-1"                # optional if AWS_REGION / AWS_DEFAULT_REGION is set
region_env = "AWS_REGION"           # optional; default "AWS_REGION" (falls back to AWS_DEFAULT_REGION)
credentials = "default"             # "default" (env -> container -> web_identity -> imds) | "env" | "imds"
```

- **Credential resolution chain (`credentials = "default"`)** (pure Go, no heavy AWS SDK dependency):
  1. Static/session env vars: `AWS_ACCESS_KEY_ID` + `AWS_SECRET_ACCESS_KEY` (+ optional `AWS_SESSION_TOKEN`).
  2. ECS/EKS Pod Identity container credentials: `AWS_CONTAINER_CREDENTIALS_RELATIVE_URI` (at `http://169.254.170.2`) or `AWS_CONTAINER_CREDENTIALS_FULL_URI` (with `AWS_CONTAINER_AUTHORIZATION_TOKEN` / `_FILE`), honoring response `Expiration`.
  3. EC2 IMDSv2 (`169.254.169.254`): `PUT /latest/api/token` (TTL 21600s) → `GET /latest/meta-data/iam/security-credentials/<role>`, cached until 5 minutes before `Expiration`.
  - Fail loudly with a structured `ai.ProviderError` if no credential source succeeds — never send an unsigned request.
- **Signing**: Pure-Go AWS Signature Version 4 (`HMAC-SHA256` key derivation `kDate -> kRegion -> kService -> kSigning`, canonical URI/query/headers, `X-Amz-Date`, `X-Amz-Content-Sha256`, `X-Amz-Security-Token` when present, `Authorization: AWS4-HMAC-SHA256 ...`) over the exact finalized `body []byte`, method, and URL.
- **Endpoint `${MODEL}` interpolation (additive)**: If `endpoint` contains `${MODEL}`, substitute `url.PathEscape(req.Model)` before signing (Bedrock encodes the model ID in the URL path).

### 2. `auth.type = "token-source"` (Azure Managed Identity, GCP WI & Generic Token Endpoints)

```toml
[[ai_provider]]
schema_version = 1
name = "azure_openai"
endpoint = "https://my-resource.openai.azure.com/openai/deployments/gpt-4o/chat/completions?api-version=2024-10-21"
request_shape = "openai_chat"
response_path = "$.choices[0].message.content"

[ai_provider.auth]
type = "token-source"
source = "azure-imds"               # "azure-imds" | "http"
resource = "https://cognitiveservices.azure.com/"  # for azure-imds (or scope)
client_id_env = "AZURE_CLIENT_ID"   # optional user-assigned managed identity
# For generic source = "http":
# token_url = "http://169.254.169.254/computeMetadata/v1/instance/service-accounts/default/token"
# token_headers = { Metadata-Flavor = "Google" }   # supports ${ENV} interpolation
# token_path = "$.access_token"                    # JSONPath (default "$.access_token")
# expires_in_path = "$.expires_in"                 # optional; else expires_on_path ("$.expires_on")
# header = "Authorization"                         # default "Authorization"
# prefix = "Bearer "                               # default "Bearer "
```

- **`source = "azure-imds"`**:
  - If `IDENTITY_ENDPOINT` and `IDENTITY_HEADER` are set (Azure App Service / Container Apps / Functions), calls `${IDENTITY_ENDPOINT}?api-version=2019-08-01&resource=<resource>[&client_id=...]` with `X-IDENTITY-HEADER: <IDENTITY_HEADER>`.
  - Otherwise calls Azure IMDS `http://169.254.169.254/metadata/identity/oauth2/token?api-version=2018-02-01&resource=<resource>[&client_id=...]` with `Metadata: true`.
- **`source = "http"`**:
  - Issues `GET` (or `POST` if `token_method = "POST"`) to `token_url` with `token_headers` (supporting `${ENV}` interpolation), extracts the token via existing `jsonpath.go` (`token_path`, default `$.access_token`), and reads expiry from `expires_in_path` (seconds) or `expires_on_path` (Unix epoch seconds / RFC3339).
  - **Command execution deferred**: Executing arbitrary shell commands from a package manifest (`ailang.toml`) is a supply-chain risk unless explicitly gated by operator policy (`--process-allowlist`); v1.1.0 scopes `token-source` to HTTP/IMDS endpoints only, with command-backed sources gated behind a future operator-policy design.
- **Caching & concurrency**:
  - Per-`Provider` `tokenCache` protected by `sync.Mutex` + singleflight-style refresh lock, refreshing eagerly when remaining TTL `< 60s` (or 10% of TTL, whichever is smaller).
  - On HTTP `401` from the provider, invalidate the cached token once and retry with a fresh token (never infinite-loop).
- **Security & observability**:
  - Token-fetch requests use a dedicated short-timeout `http.Client` (5s) with redirects disabled (`CheckRedirect` returns `http.ErrUseLastResponse`) so a misconfigured endpoint cannot redirect metadata headers off-host.
  - Tokens, `X-Amz-Security-Token`, and `Authorization` signatures are NEVER written to OTEL span attributes or error messages (matching `safeEndpointForTrace`).

### 3. Wiring `Provider.Generate`, `BuildStreamRequest`, and `WithFrozenAuthEnvironment`

- Change internal `applyAuth` signature to:
  `applyAuth(ctx context.Context, req *http.Request, body []byte, spec *pkg.AIProviderSpec, cache *authCache, lookup func(string) string) error`
- `Provider` owns `authCache *authCache` initialized in `New(...)` (with injectable clock and `tokenClient` for deterministic unit tests).
- `BuildStreamRequest` passes the finalized `bodyBytes` and `EffectiveStreamingEndpoint()` into `applyAuth`, so streaming Bedrock and Azure OpenAI calls sign/authenticate identically to `Generate`.
- `WithFrozenAuthEnvironment()` captures the AWS (`AWS_*`) and Azure (`IDENTITY_*`, `AZURE_CLIENT_ID`) env vars when `auth.type` is `aws-sigv4` or `token-source`, preserving frozen-env guarantees.

## Implementation Plan

### Milestone 1: Schema Validation & `token-source` (`azure-imds` + generic `http`)
- `internal/pkg/ai_provider.go`: extend `validAuthTypes` (`"aws-sigv4"`, `"token-source"`), extend `AIProviderAuth` with optional fields (`Service`, `Region`, `RegionEnv`, `Credentials`, `Source`, `Resource`, `ClientIDEnv`, `TokenURL`, `TokenHeaders`, `TokenPath`, `ExpiresInPath`, `ExpiresOnPath`, `Header`, `Prefix`), and add strict validation in `validateAIProviders`.
- `internal/ai/configdriven/token_source.go`: implement `authCache`, `azure-imds` and generic `http` fetchers, expiry parsing, and single-retry invalidation.
- `internal/ai/configdriven/auth.go`, `provider.go`, `streaming.go`, `frozen.go`: thread `ctx`, `body`, and `authCache` through `applyAuth` and streaming header construction.

### Milestone 2: Pure-Go `aws-sigv4` Signer & AWS Credential Chain
- `internal/ai/configdriven/sigv4.go`: pure-Go AWS SigV4 canonical request + string-to-sign + HMAC-SHA256 signing (zero external SDK deps).
- `internal/ai/configdriven/aws_creds.go`: env → ECS/EKS container credentials → EC2 IMDSv2 credential chain with expiry caching.
- `internal/ai/configdriven/provider.go`: `${MODEL}` endpoint substitution prior to SigV4 signing.

## Acceptance Criteria & Tests

- **Schema tests (`internal/pkg/ai_provider_test.go`)**: valid/invalid `aws-sigv4` (missing `service`, bad `credentials`) and `token-source` (missing `resource` for `azure-imds`, missing `token_url` for `http`, malformed `token_headers`) configs.
- **SigV4 vector tests (`internal/ai/configdriven/sigv4_test.go`)**: byte-exact match against official AWS SigV4 test suite vectors (canonical request, string-to-sign, `Authorization` header, `X-Amz-Security-Token`, and body SHA-256).
- **AWS credential chain tests (`internal/ai/configdriven/aws_creds_test.go`)**: httptest mocks for container credentials (`AWS_CONTAINER_CREDENTIALS_FULL_URI`) and IMDSv2 (`PUT /latest/api/token` + role fetch), verifying caching, expiry refresh, and loud failure when all sources fail.
- **Token-source tests (`internal/ai/configdriven/token_source_test.go`)**: httptest mocks for Azure IMDS (`Metadata: true`), Azure `IDENTITY_ENDPOINT` (`X-IDENTITY-HEADER`), and generic HTTP JSONPath token endpoint; verifies caching across calls, proactive refresh near expiry, single 401 refresh-retry, redirect refusal, and zero token leakage in spans/errors.
- **Streaming parity (`internal/ai/configdriven/provider_test.go`)**: `BuildStreamRequest` produces valid SigV4 headers over the `stream: true`-injected body and valid bearer tokens from `token-source`.
