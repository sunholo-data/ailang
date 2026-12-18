#!/usr/bin/env bash
# End-to-end test of the executor's realm sign-in (OAUTH_LOGIN=realm,
# executor_oauth/realm.ail) under a real `serve-api --mcp-connect-only`, with
# stub storage and a fake Sunholo auth-server realm (fake_realm.py).
#
#   executor_oauth/test_realm.sh                  # from the ailang repo root
#   ROOT=<dir with the three tool dirs> AILANG=<binary> executor_oauth/test_realm.sh
#
# The CIMD fetch is live (Claude Code's published client metadata), so this
# needs network access to claude.ai, like test_oauth.sh.
#
# Checks: authorize -> consent page -> /oauth/upstream/start (binding cookie,
# realm authorize URL with PKCE S256, state, nonce) -> realm -> callback ->
# the app's redirect with a code -> token -> a tool call as realm:<sub>.
# Refused: a missing or wrong binding cookie, a reused state, a different
# issuer, a realm error, a bad nonce or audience in the ID token, a userinfo
# answer for another subject, an unverified email, a domain outside the
# allowlist, a token endpoint that rejects the client, and anything a browser
# posts to /oauth/login/complete. In firebase mode the realm routes are 404.
set -uo pipefail
ROOT="${ROOT:-$(cd "$(dirname "$0")/.." && pwd)}"
AILANG="${AILANG:-ailang}"
P="${PORT:-18941}"
FP="${REALM_PORT:-18942}"
BASE="http://localhost:$P"
REALM="http://127.0.0.1:$FP"
RCLIENT="ailang-execute-mcp-test"
RSECRET="test-realm-secret-0123456789abcdef0123456789"
CTL=$(mktemp)
LOG=$(mktemp)
SRV=""
FAKE=""
rc=0
pass() { echo "PASS $1"; }
fail() { echo "FAIL $1: $2"; rc=1; }

user() { # sub email verified [break]
  printf '{"sub":"%s","email":"%s","verified":%s,"break":"%s"}' "$1" "$2" "$3" "${4:-}" >"$CTL"
}

start_fake() {
  user u-1 dev@sunholo.com true
  if curl -s -o /dev/null "$REALM/"; then echo "port $FP is already in use"; exit 1; fi
  python3 -I "$ROOT/executor_oauth/fake_realm.py" "$FP" "$RCLIENT" "$RSECRET" "$BASE/oauth/upstream/callback" "$CTL" &
  FAKE=$!
  for _ in $(seq 1 30); do curl -s -o /dev/null "$REALM/.well-known/openid-configuration" && return 0; sleep 0.2; done
  echo "fake realm did not start"; exit 1
}

start_server() { # extra env as args
  rm -rf /tmp/executor_oauth
  if curl -s -o /dev/null "$BASE/"; then echo "port $P is already in use"; exit 1; fi
  (cd "$ROOT" && exec env -u EXECUTOR_ALLOWED_EMAIL_DOMAINS -u K_SERVICE FIRESTORE_STUB=true OAUTH_ISSUER="$BASE" \
    EXECUTOR_ALLOWED_EMAIL_DOMAINS="${ALLOWED_DOMAINS-sunholo.com}" \
    OAUTH_LOGIN=realm OAUTH_REALM_ISSUER="$REALM" OAUTH_REALM_CLIENT_ID="$RCLIENT" OAUTH_REALM_CLIENT_SECRET="$RSECRET" \
    "$@" \
    EXECUTOR_POLICY="$ROOT/docker/executor-policy.toml" EXECUTOR_AILANG_BIN="$(command -v "$AILANG")" \
    EXECUTOR_WORK_DIR="$(mktemp -d)" AILANG_RELAX_MODULES=1 AILANG_TRACE_VALUES=off AILANG_NO_CACHE=1 \
    "$AILANG" serve-api --port "$P" --mcp-http --routes-only --mcp-connect-only --oauth-issuer "$BASE" \
      --caps Clock,FS,Env,IO,Net,Process,Rand --static executor_oauth/static \
      --process-timeout 90s --process-allowlist "$(command -v "$AILANG"):eval,$(command -v "$AILANG"):run" \
      mcp_tools/ executor_tools/ executor_oauth/ >"$LOG" 2>&1) &
  SRV=$!
  for _ in $(seq 1 60); do curl -s -o /dev/null "$BASE/.well-known/oauth-authorization-server" && return 0; sleep 1; done
  echo "server did not start:"; tail -20 "$LOG"; exit 1
}
stop_server() { [ -n "$SRV" ] && kill "$SRV" 2>/dev/null; wait "$SRV" 2>/dev/null; SRV=""; }
trap 'stop_server; [ -n "$FAKE" ] && kill "$FAKE" 2>/dev/null; rm -f "$LOG" "$CTL"' EXIT

CLIENT="https://claude.ai/oauth/claude-code-client-metadata"
CB="http://localhost:33418/callback"
VERIFIER="dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
CHALLENGE="E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"
COOKIE="__Host-ax_upstream"
loc() { curl -s -o /dev/null -w '%{redirect_url}' "$@"; }
qparam() { sed -n "s/.*[?&]$2=\([^&]*\).*/\1/p" <<<"$1"; }
authorize() { loc -G "$BASE/oauth/authorize" --data-urlencode response_type=code --data-urlencode "client_id=$CLIENT" \
  --data-urlencode "redirect_uri=$CB" --data-urlencode "code_challenge=$CHALLENGE" \
  --data-urlencode code_challenge_method=S256 --data-urlencode state=st1; }
mcp() { # token method params -> "status body"
  curl -s -w '\nHTTP%{http_code}' -X POST "$BASE/mcp/connect/" -H 'content-type: application/json' \
    -H 'accept: application/json, text/event-stream' ${1:+-H "Authorization: Bearer $1"} \
    -d "{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"$2\",\"params\":$3}"
}

# begin -> sets HANDLE, START_HDRS, BINDING, REALM_URL, CALLBACK (the realm's redirect back)
begin() {
  HANDLE=$(qparam "$(authorize)" handle)
  START_HDRS=$(curl -s -D - -o /dev/null "$BASE/oauth/upstream/start?handle=$HANDLE")
  BINDING=$(sed -n "s/^[Ss]et-[Cc]ookie: $COOKIE=\([^;]*\);.*/\1/p" <<<"$START_HDRS" | tr -d '\r')
  REALM_URL=$(sed -n 's/^[Ll]ocation: //p' <<<"$START_HDRS" | tr -d '\r')
  CALLBACK=$(loc "$REALM_URL")
}
# finish [cookie] -> the callback's response: headers, then body
finish() { curl -s -D - ${1:+-H "Cookie: $1"} "$CALLBACK"; }

start_fake
start_server

R=$(curl -s "$BASE/oauth/login-config")
[[ "$R" == '{"mode":"realm"}' ]] && pass "login-config says realm" || fail "login-config says realm" "$R"
R=$(curl -s "$BASE/oauth-login.js")
[[ "$R" == *"/oauth/upstream/start?handle="* ]] && pass "sign-in page has the realm button" || fail "sign-in page has the realm button" "no start URL"

R=$(mcp "" tools/list '{}')
[[ "$R" == *executor_whoami* && "$R" != *basicAuth* && "$R" != *realmConfigFrom* && "$R" != *safeErrorCode* && "$R" != *oauthUpstream* && "$R" != *upstreamTtlSec* ]] \
  && pass "no realm helper or route is an MCP tool" || fail "no realm helper or route is an MCP tool" "$(grep -o '"name":"[^"]*"' <<<"$R" | tr '\n' ' ')"

# --- The whole flow ---
begin
[[ "$START_HDRS" == *" 302"* && -n "$BINDING" && ${#BINDING} -eq 64 ]] && pass "start: 302 and a binding cookie" || fail "start: 302 and a binding cookie" "$START_HDRS"
[[ "$START_HDRS" == *"$COOKIE="*"; Path=/; Secure; HttpOnly; SameSite=Lax"* ]] && pass "binding cookie is __Host-, Secure, HttpOnly, Lax" || fail "binding cookie attributes" "$START_HDRS"
[[ "$START_HDRS" == *"Referrer-Policy: no-referrer"* && "$START_HDRS" == *"Cache-Control: no-store"* ]] && pass "start: no-referrer, no-store" || fail "start: no-referrer, no-store" "$START_HDRS"
[[ "$REALM_URL" == "$REALM/api/auth/oauth2/authorize?"* && "$REALM_URL" == *"client_id=$RCLIENT"* && "$REALM_URL" == *"code_challenge_method=S256"* \
  && "$REALM_URL" == *"scope=openid%20email%20profile"* && "$REALM_URL" == *"nonce="* && "$REALM_URL" == *"state="* ]] \
  && pass "start: realm authorize URL with PKCE, state, nonce" || fail "start: realm authorize URL" "$REALM_URL"
[[ "$REALM_URL" != *"$HANDLE"* ]] && pass "the realm never sees the handle" || fail "the realm never sees the handle" "$REALM_URL"
[[ "$CALLBACK" == "$BASE/oauth/upstream/callback?code="* ]] && pass "realm signs in and returns to the callback" || fail "realm returns to the callback" "$CALLBACK"
R=$(finish "$COOKIE=$BINDING")
L=$(sed -n 's/^[Ll]ocation: //p' <<<"$R" | tr -d '\r')
CODE=$(qparam "$L" code)
[[ "$L" == "$CB?"* && -n "$CODE" && "$L" == *"state=st1"* ]] && pass "callback returns the app's code and state" || fail "callback returns a code" "$R"
[[ "$R" == *"$COOKIE=; Max-Age=0"* ]] && pass "callback clears the binding cookie" || fail "callback clears the binding cookie" "$R"
TOK=$(curl -s -X POST "$BASE/oauth/token" --data-urlencode grant_type=authorization_code --data-urlencode "code=$CODE" \
  --data-urlencode "code_verifier=$VERIFIER" --data-urlencode "client_id=$CLIENT" --data-urlencode "redirect_uri=$CB")
ACCESS=$(sed -n 's/.*"access_token":"\([^"]*\)".*/\1/p' <<<"$TOK")
[[ "$ACCESS" == ax_* ]] && pass "token issued" || fail "token issued" "$TOK"
R=$(mcp "$ACCESS" tools/call '{"name":"executor_whoami","arguments":{}}')
[[ "$R" == *HTTP200* && "$R" == *'realm:u-1'* ]] && pass "the tool sees realm:<sub>" || fail "the tool sees realm:<sub>" "$R"
R=$(mcp "$ACCESS" tools/call '{"name":"ailang_eval","arguments":{"expression":"6 * 7"}}')
[[ "$R" == *HTTP200* && "$R" == *42* ]] && pass "token runs ailang_eval" || fail "token runs ailang_eval" "$R"
R=$(finish "$COOKIE=$BINDING")
[[ "$R" == *" 400"* && "$R" == *"expired or was already used"* ]] && pass "a reused state is refused" || fail "a reused state is refused" "$R"

# --- The browser binding ---
begin; R=$(finish "")
[[ "$R" == *" 400"* && "$R" == *"different browser"* ]] && pass "no binding cookie -> refused" || fail "no binding cookie -> refused" "$R"
begin; R=$(finish "$COOKIE=0000000000000000000000000000000000000000000000000000000000000000")
[[ "$R" == *" 400"* && "$R" == *"different browser"* ]] && pass "wrong binding cookie -> refused" || fail "wrong binding cookie -> refused" "$R"
begin; B1=$BINDING; C1=$CALLBACK; begin
R=$(curl -s -D - -H "Cookie: $COOKIE=$BINDING" "$C1")
[[ "$R" == *" 400"* && "$R" == *"different browser"* ]] && pass "another sign-in's cookie -> refused" || fail "another sign-in's cookie" "$R"

# --- What the realm says, checked ---
breaks() { # break expected-text name
  user u-1 dev@sunholo.com true "$1"; begin; local r; r=$(finish "$COOKIE=$BINDING")
  [[ "$r" == *" 400"* && "$r" == *"$2"* ]] && pass "$3" || fail "$3" "$r"
}
breaks iss "different issuer" "a different iss in the answer -> refused"
breaks deny "did not sign you in (access_denied)" "a realm error -> refused, its code shown"
breaks nonce "nonce does not match" "a wrong nonce in the ID token -> refused"
breaks aud "different client" "an ID token for another client -> refused"
breaks userinfo_sub "different subject" "userinfo for another subject -> refused"
breaks token_401 "refused the sign-in code (401 invalid_client)" "the realm rejects the client -> refused"
user u-2 dev@sunholo.com false; begin; R=$(finish "$COOKIE=$BINDING")
[[ "$R" == *" 400"* && "$R" == *"not verified"* ]] && pass "an unverified email -> refused" || fail "an unverified email -> refused" "$R"
user u-3 someone@gmail.com true; begin; R=$(finish "$COOKIE=$BINDING")
[[ "$R" == *" 400"* && "$R" == *"not allowed to sign in"* ]] && pass "gmail.com refused under a sunholo.com allowlist" || fail "domain allowlist" "$R"
user u-1 dev@sunholo.com true

# --- Nothing a browser posts can sign in ---
HANDLE=$(qparam "$(authorize)" handle)
for t in "test-id-token-0123456789abcdef0123456789" "rt_0000000000000000000000000000000000000000000000000000000000000000" "eyJhbGciOiJSUzI1NiJ9.e30.x"; do
  R=$(curl -s -w ' HTTP%{http_code}' -X POST "$BASE/oauth/login/complete" --data-urlencode "handle=$HANDLE" --data-urlencode "id_token=$t")
  [[ "$R" == *HTTP400* && "$R" != *code=* ]] && pass "login/complete refuses a posted ${t:0:8}…" || fail "login/complete refuses a posted ${t:0:8}…" "$R"
done
R=$(curl -s -w ' HTTP%{http_code}' "$BASE/oauth/upstream/start?handle=not-a-handle")
[[ "$R" == *HTTP400* && "$R" == *"unknown or expired"* ]] && pass "start refuses an unknown handle" || fail "start refuses an unknown handle" "$R"

# --- The log holds no secret ---
sleep 1
if grep -qF "$RSECRET" "$LOG" || grep -qF "$BINDING" "$LOG" || { [ -n "$ACCESS" ] && grep -qF "$ACCESS" "$LOG"; }; then
  fail "log holds no secret, cookie or token" "leaked"
else pass "log holds no secret, cookie or token"; fi
stop_server

# --- Firebase mode: the realm routes do not exist ---
start_server OAUTH_LOGIN=firebase GOOGLE_CLOUD_PROJECT=test-project
for u in /oauth/upstream/start /oauth/upstream/callback; do
  R=$(curl -s -o /dev/null -w '%{http_code}' "$BASE$u?handle=x&state=y")
  [[ "$R" == 404 ]] && pass "firebase mode: $u -> 404" || fail "firebase mode: $u -> 404" "$R"
done
stop_server

# --- Misconfigured: fails closed ---
start_server OAUTH_LOGIN=okta
R=$(curl -s -w ' HTTP%{http_code}' "$BASE/oauth/login-config")
[[ "$R" != *HTTP200* && "$R" == *"firebase or realm"* ]] && pass "an unknown OAUTH_LOGIN fails closed" || fail "an unknown OAUTH_LOGIN fails closed" "$R"
stop_server
start_server OAUTH_REALM_CLIENT_SECRET=short
HANDLE=$(qparam "$(authorize)" handle)
R=$(curl -s -w ' HTTP%{http_code}' "$BASE/oauth/upstream/start?handle=$HANDLE")
[[ "$R" == *HTTP500* && "$R" == *"OAUTH_REALM_CLIENT_SECRET is not configured"* ]] && pass "a short client secret fails closed" || fail "a short client secret fails closed" "$R"
stop_server
start_server K_SERVICE=executor
HANDLE=$(qparam "$(authorize)" handle)
R=$(curl -s -w ' HTTP%{http_code}' "$BASE/oauth/upstream/start?handle=$HANDLE")
[[ "$R" == *HTTP500* && "$R" == *"must be an https URL"* ]] && pass "an http realm is refused on Cloud Run" || fail "an http realm is refused on Cloud Run" "$R"
stop_server

[ $rc -eq 0 ] && echo "ALL PASS" || echo "SOME FAILED"
exit $rc
