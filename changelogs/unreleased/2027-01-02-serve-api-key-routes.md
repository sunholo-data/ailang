### Fixed — `serve-api` API key covers every path of a route (2027-01-02)

- **`--api-key-header`**: whether a route needs the key now depends on the route as declared, not on the path of each request.
  HTTP routes declared under `/api/_` or `/.well-known/` still need no key. An unknown path under them now gets 401 rather
  than 404 without the key.

Upgrade a service that uses the API key with a `/` route or a route with a `{wildcard}`.
