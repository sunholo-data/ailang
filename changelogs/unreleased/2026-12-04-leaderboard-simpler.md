### Changed — Model leaderboard page: numbers and charts first, text last

- `docs/benchmarks/performance` opens with three tiles from the current release's picks: the strongest model, the best value (with how many times cheaper it is), and the median AILANG minus Python pass rate for the same models (the fastest pick in coding-agent mode, where no Python picks exist). A direct-model / coding-agent switch at the top drives the whole page.
- New chart: pass rate against cost per solved task (log scale) for every model compared on the current release, labels placed to avoid covering another label or dot, or sitting nearer another dot than their own.
- "Which model to use" is one table (job · strongest · best value · fastest) instead of four text cards.
- The comparison table is three columns: model, AILANG pass rate as a bar with that model's Python score as a tick on the same bar (and as text), and cost per solved task as a bar. ELO, timing and measured versions moved to the model's detail drawer; rows whose runs span releases say so.
- One trend chart (AILANG against Python over releases) with benchmark-suite changes marked on it and a hover tooltip, replacing two charts and a slider readout. Model ELO over releases moved to the ELO page.
- Eight scattered caveat notes are one "How to read these numbers" section; the snapshot table and download are one footer line.
