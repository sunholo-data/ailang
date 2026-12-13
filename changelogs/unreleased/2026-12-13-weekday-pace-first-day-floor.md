### Fixed — mission quota: a weekly window that opens on a weekend no longer blocks Codex until Monday

The weekday pace line (`WeekdayPacePercent`) counted only weekday hours, so a Codex window
that opened on a Saturday sat at 0% allowed until Monday. Spending a reset credit on
Saturday 2026-12-12 at 07:08 re-anchored every following window to Saturday. The account
then showed 17% used against 0% allowed, and every mission's Codex roles (Sol planners and
executors, triage's Astra 6.3) fell back to Claude or Kimi from Saturday morning until Monday
evening. The rule repeats every week at a weekend anchor.

A window's first 24 hours now accrue at the weekday rate whatever the calendar day,
reaching one weekday's share (20%), and the line never falls below that. It accrues hour
by hour, so an hour into any window is still about 0.8%. Windows that start on a weekday
are unchanged. A weekend-start window spends Monday's share early, and the weekly total
is unchanged. Live reading after the fix: `17.0% used / 20.0% allowed` → ok.
