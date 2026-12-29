### Fixed — oversized terminal controls leaking into typed text (2026-12-29)

After one InputFailure, the decoder discards the rest of an oversized CSI or SS3 sequence across reads and preserves the following key.
