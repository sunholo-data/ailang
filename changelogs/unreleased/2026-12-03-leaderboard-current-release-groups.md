### Changed — Model leaderboard and ELO page rank only models measured on the current release

The comparison table now groups models by how they were measured: at least 20 runs on the current release
(ranked together), fewer runs on it (too few to rank, ELO hidden), or only older releases (historical,
dimmed, rating shown with its version and marked not comparable). The default order is pass rate. A model
with no failures reads "Passed everything, not rated" instead of heading an "undefeated" group. The ELO page
ranks only current-release ratings with full core coverage; the rest stay listed, unranked, below them.
Before this, a 3-run perfect sample or Claude Fable's 2686 from v0.34.0 could sit above models measured 61
times on rc.4.
