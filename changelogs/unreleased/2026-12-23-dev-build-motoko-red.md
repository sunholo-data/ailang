### Changed — A broken motoko image now fails the dev Cloud Build

`cloudbuild-dev.yaml` ignored a failed `agent-motoko` build and reported success, so a stale pin went
unnoticed until the release builds of v1.1.0 to v1.4.0 failed on it. Dev still deploys, and a final
`check-agent-motoko` step then fails the build.
