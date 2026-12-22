### Fixed — Design quorum retries content-free verdicts (2026-12-22)

Review responses with a structurally valid but fewer-than-40-rune trimmed strongest objection are recorded as `content_free` absences. A seated reviewer gets one retry within its remaining budget, with both attempts' usage recorded. If the seat remains absent, the quorum uses the reserve when available and names the absence in its synthesis. Valid rejects and malformed responses with salvaged rejects retain their vetoes.
