### Fixed

- On macOS, worker cleanup now briefly rechecks a process group after a permission error so a delayed reap no longer makes a successful run fail when the group disappears (#3097).
