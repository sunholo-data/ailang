### Security — update Go and the HTTP networking library

CI and container builds use Go 1.26.12 and the module pins golang.org/x/net v0.64.0. These patch versions address the December Go vulnerability findings reported by the repository's govulncheck job.
