### Fixed — Acknowledged inbox messages no longer trigger an extra mission fire (2026-12-06)

The idle fingerprint now drops inbox IDs acknowledged during a no-pick fire. New unread messages and other mid-fire input changes still wake the next fire.

Ticket signature is idle-fingerprint:controller-inbox-ack-rewakes-next-fire.
