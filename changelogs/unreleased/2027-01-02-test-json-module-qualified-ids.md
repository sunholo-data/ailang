### Added

- `ailang test --format json` (and `--json`) now includes module-qualified test and property identities (`module` and `id` formatted as `<module>.<name>`) alongside the existing `name` field, preventing collisions when multiple modules define identically named tests or properties (#2944).
