### Fixed — coordinator: a duplicate skipped on the cloud path no longer loops through the backstop sweep

The cloud drain skipped a duplicate message without marking its store row read (the
dispatch path and the local dedup path both do). The backstop sweep re-found the unread
row on every pass, re-enqueued it, and each pass posted another "Task …: deduplicated"
notice: 61 of them in about 25 hours on `pkg:sunholo/ailang_parse` (2026-12-03..04),
from one request that was sent twice. The duplicate is now marked read when it is skipped.
Regression test: `TestCloudDedupMarksStoreRowRead`.
