### Added — fleet idle fingerprint skips unchanged judged-NONE fires

Fleet fires with open tickets now skip the controller when their idle fingerprint matches a recent record.
The fingerprint covers open-ticket signatures, slots lost and last-seen timestamps, ledger statuses, allowlisted directives on the current and previous bookkeeping issue, unread fleet inbox messages, and dev's required-check verdicts.
A record older than 24 hours forces a full fire.
The controller promotes the fire-start snapshot only after the independent judge sustains a NONE verdict.
