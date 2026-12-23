### Changed — A broken optional image now fails the dev Cloud Build

`cloudbuild-dev.yaml` ignored failures of the `agent-motoko`, `agent-agy`, `agent-agy-go`,
`resident-pi` and `executor-mcp` images and reported success, so a stale motoko pin went unnoticed
until the release builds of v1.1.0 to v1.4.0 failed on it. Dev still deploys, and a final
`check-optional-images` step then fails the build and names what broke.
