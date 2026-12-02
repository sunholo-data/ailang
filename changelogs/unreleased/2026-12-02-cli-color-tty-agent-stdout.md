### Fixed — no ANSI colour off a terminal or with NO_COLOR

- A piped or captured run (`ailang verify x.ail | head`, the `store:` header of
  `ailang messages list`, an agent's tool call) printed raw escapes such as
  `[2m208.583333ms[0m`: the two hand-written `dim()` helpers (cmd/ailang and
  internal/runner) wrote `\033[2m…\033[0m` unconditionally. Colour now has one
  decision point, `internal/display` (`ColorEnabled`, `ColorEnabledFor`, `Dim`):
  on only when the writer is a terminal, `NO_COLOR` is unset or empty
  (https://no-color.org) and `TERM` is not `dumb`. It sets fatih/color's
  process-wide switch, so every `green`/`red`/`dim` helper obeys it.
- `ailang test` coloured its report unless `--no-color` was passed, and
  `ailang eval-compare` always coloured; both now also follow the shared decision.
- `NO_COLOR` and `TERM` are registered in `internal/config` and listed in the
  environment-variable reference.

### Fixed — warnings stay off machine-read stdout

- Two observatory migration warnings (trace_summaries back-fill) went to stdout,
  where they could land inside a `--json` listing; they now go to stderr. The
  stdlib version-mismatch warning `ailang inspect --format=agent` was reported
  printing was already on stderr; a new test pins that inspect's agent and JSON
  stdout stay clean of it.
