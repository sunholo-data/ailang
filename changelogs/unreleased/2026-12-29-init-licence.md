### Added — new packages start with a licence (2026-12-29)

- `ailang init package` writes `license = "Apache-2.0"`, marked as a starting choice, with the matching `LICENSE` file, and prints the licence. `--license <SPDX id>` picks another; AILANG carries only the Apache-2.0 text, so for others the command asks for the file.
- An existing licence file is never replaced. If the package folder or its repository has a different one, `license` stays a comment for the author to fill in.
- `ailang init motoko-extension` does the same. It used to set Apache-2.0 without a `LICENSE` file, and without saying so.
- `ailang init package --help` and `ailang init motoko-extension --help` show their own options; both printed only the general help.
- `[attribution]` stays a commented example, and nothing fills in a licence that is missing at publish.
