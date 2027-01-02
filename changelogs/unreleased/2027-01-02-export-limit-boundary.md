### Fixed

- Package export-limit tests now check whether a manifest passes validation before starting the compiler. This removes a source of Windows CI timeouts and covers batches that request only part of an oversized package. Publish limits and compiler deadlines are unchanged. See the [interface hash design](design_docs/planned/v0_35_0/m-registry-interface-hash-blind-to-signatures.md).
