### Fixed — Mission crash notices after a fast-forward (2026-12-07)

A late-kill notice requires a log heading attributed to the current fire. If a fire fails after a fast-forward pulls in a heading committed before the fire started, the driver still sends the crash notice. The driver also sends the crash notice if attribution fails.

This fixes driver:late-kill-misreads-ff-pulled-record-as-landed.
