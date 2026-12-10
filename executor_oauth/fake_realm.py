"""A fake Sunholo auth-server realm for executor_oauth/test_realm.sh.

Standard library only. It plays the realm's side of the executor's realm
sign-in (executor_oauth/realm.ail): discovery, authorize (signs the
configured user in at once), token (checks client_secret_basic, the code,
the redirect URI and PKCE S256) and userinfo.

    python3 -I fake_realm.py PORT CLIENT_ID CLIENT_SECRET REDIRECT_URI CONTROL_FILE

CONTROL_FILE is JSON, re-read on every request, so the test can change the
signed-in user or break one step between flows:
    {"sub": "u1", "email": "a@sunholo.com", "verified": true,
     "break": ""}   # "", "nonce", "aud", "iss", "userinfo_sub", "token_401",
                    # "deny" (authorize answers error=access_denied)

The ID token is unsigned on purpose: the executor checks its claims, not its
signature (OIDC Core 3.1.3.7), so a signature would test nothing here.
"""
import base64
import hashlib
import json
import secrets
import sys
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import parse_qs, urlencode, urlparse

PORT, CLIENT_ID, CLIENT_SECRET, REDIRECT_URI, CONTROL = sys.argv[1:6]
ISSUER = f"http://127.0.0.1:{PORT}"
CODES = {}
TOKENS = {}


def control():
    with open(CONTROL) as f:
        return json.load(f)


def b64url(raw: bytes) -> str:
    return base64.urlsafe_b64encode(raw).rstrip(b"=").decode()


def jwt(claims: dict) -> str:
    head = b64url(json.dumps({"alg": "RS256", "kid": "k1", "typ": "JWT"}).encode())
    body = b64url(json.dumps(claims).encode())
    return f"{head}.{body}.{b64url(b'not-a-signature')}"


class Realm(BaseHTTPRequestHandler):
    def log_message(self, *args):  # quiet
        pass

    def send_json(self, status, obj, extra=None):
        data = json.dumps(obj).encode()
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(data)))
        for k, v in (extra or {}).items():
            self.send_header(k, v)
        self.end_headers()
        self.wfile.write(data)

    def redirect(self, url):
        self.send_response(302)
        self.send_header("Location", url)
        self.send_header("Content-Length", "0")
        self.end_headers()

    def do_GET(self):
        u = urlparse(self.path)
        q = {k: v[0] for k, v in parse_qs(u.query).items()}
        c = control()
        if u.path == "/.well-known/openid-configuration":
            return self.send_json(200, {
                "issuer": ISSUER,
                "authorization_endpoint": f"{ISSUER}/api/auth/oauth2/authorize",
                "token_endpoint": f"{ISSUER}/api/auth/oauth2/token",
                "userinfo_endpoint": f"{ISSUER}/api/auth/oauth2/userinfo",
            })
        if u.path == "/api/auth/oauth2/authorize":
            ok = (q.get("response_type") == "code" and q.get("client_id") == CLIENT_ID
                  and q.get("redirect_uri") == REDIRECT_URI and "openid" in q.get("scope", "").split(" ")
                  and q.get("code_challenge_method") == "S256" and q.get("code_challenge")
                  and q.get("state") and q.get("nonce"))
            if not ok:
                return self.send_json(400, {"error": "invalid_request", "got": q})
            if c.get("break") == "deny":
                return self.redirect(REDIRECT_URI + "?" + urlencode({"error": "access_denied", "state": q["state"], "iss": ISSUER}))
            code = secrets.token_hex(16)
            CODES[code] = {"challenge": q["code_challenge"], "nonce": q["nonce"], "user": c}
            iss = "https://elsewhere.example" if c.get("break") == "iss" else ISSUER
            return self.redirect(REDIRECT_URI + "?" + urlencode({"code": code, "state": q["state"], "iss": iss}))
        if u.path == "/api/auth/oauth2/userinfo":
            tok = self.headers.get("Authorization", "")[len("Bearer "):]
            if tok not in TOKENS:
                return self.send_json(401, {"error": "invalid_token"})
            user = TOKENS.pop(tok)
            sub = "someone-else" if user.get("break") == "userinfo_sub" else user["sub"]
            return self.send_json(200, {"sub": sub, "email": user["email"], "email_verified": user["verified"]})
        self.send_json(404, {"error": "not_found"})

    def do_POST(self):
        u = urlparse(self.path)
        n = int(self.headers.get("Content-Length", "0"))
        f = {k: v[0] for k, v in parse_qs(self.rfile.read(n).decode()).items()}
        if u.path != "/api/auth/oauth2/token":
            return self.send_json(404, {"error": "not_found"})
        want = "Basic " + base64.b64encode(f"{CLIENT_ID}:{CLIENT_SECRET}".encode()).decode()
        if self.headers.get("Authorization") != want or control().get("break") == "token_401":
            return self.send_json(401, {"error": "invalid_client"})
        rec = CODES.pop(f.get("code", ""), None)
        if (rec is None or f.get("grant_type") != "authorization_code" or f.get("redirect_uri") != REDIRECT_URI
                or b64url(hashlib.sha256(f.get("code_verifier", "").encode()).digest()) != rec["challenge"]):
            return self.send_json(400, {"error": "invalid_grant"})
        user = rec["user"]
        brk = user.get("break")
        now = int(time.time())
        claims = {
            "iss": ISSUER, "sub": user["sub"], "aud": "another-client" if brk == "aud" else CLIENT_ID,
            "iat": now, "exp": now + 300, "nonce": "wrong-nonce" if brk == "nonce" else rec["nonce"],
        }
        access = secrets.token_hex(16)
        TOKENS[access] = user
        self.send_json(200, {"access_token": access, "token_type": "Bearer", "expires_in": 300, "id_token": jwt(claims)},
                       {"Cache-Control": "no-store"})


ThreadingHTTPServer(("127.0.0.1", int(PORT)), Realm).serve_forever()
