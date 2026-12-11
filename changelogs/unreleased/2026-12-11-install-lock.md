### Fixed — registry install updates the consuming package lock

Installing a registry dependency now resolves the consuming package's lockfile before returning success. A subsequent package check can import the dependency immediately. Reinstalling also repairs a missing lockfile. [#2611](https://github.com/sunholo-data/ailang/issues/2611)
