### Changed — Site deploys and builds do less repeated work (2026-12-31)

A site deploy no longer runs the Go test suite for a coverage figure that no page showed, which was about 8 of its 13 minutes. "Build and Release" runs the Mac tests once per push instead of twice, and builds the Intel Mac binary on Linux, so each push needs one Mac runner fewer.
