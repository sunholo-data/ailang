### Added — hosted executor: sign-in through a Sunholo auth-server realm

- The hosted executor's OAuth service (`executor_oauth/`) can sign users in through a Sunholo
  auth-server realm (OIDC) instead of Firebase, with `OAUTH_LOGIN=realm` and
  `OAUTH_REALM_ISSUER`, `OAUTH_REALM_CLIENT_ID` and `OAUTH_REALM_CLIENT_SECRET`. The executor
  stays the authorization server that Claude, ChatGPT and Gemini Enterprise talk to (client ID
  metadata documents, dynamic registration, public clients); only the sign-in step moves. It is
  a confidential client of the realm: authorization code with PKCE S256, `state`, `nonce` and
  `client_secret_basic`.
- The consent page keeps its request details and legal links, and in realm mode shows one
  "Sign in and allow" button. That goes to `/oauth/upstream/start`, which sets a `__Host-`
  binding cookie and sends the browser to the realm. `/oauth/upstream/callback` makes these
  checks before it issues the app's code:
  - the single-use state and the binding cookie;
  - the `iss` parameter (RFC 9207);
  - the ID token's `iss`, `aud`, `azp`, `exp` and `nonce`;
  - that userinfo names the same subject;
  - the verified-email and domain allowlist gate, as before.

  Accounts are named `realm:<sub>`.
- In realm mode, `/oauth/login/complete` accepts only a one-time ticket that the callback
  minted on the server, so nothing a browser posts can sign anyone in. `OAUTH_LOGIN` unset or
  `firebase` keeps the Firebase sign-in, with the realm routes returning 404; any other value
  fails closed.
- `executor_oauth/test_realm.sh` runs the whole flow against a fake realm
  (`executor_oauth/fake_realm.py`) and checks each refusal.
