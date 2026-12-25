### Fixed — a run no longer stops for seconds to clean the compile cache

Once for every 64 MB written to the cache, one run looked at every file in it before the program started. With 46,000 files that
took 1 to 5 seconds, and 90 when the disk had to be read; `make vm-parity` reported it as a program that hangs.
A run now cleans one of 64 parts of the cache, 64 times as often. The limits on the cache's size and age are the same.
