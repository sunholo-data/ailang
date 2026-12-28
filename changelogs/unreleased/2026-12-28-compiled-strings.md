### Added — compiled code carries strings

With `AILANG_COMPILE=on`, a function can now run as machine code when it takes, returns or stores strings, for example records
with a `name`, or compares them with `==` and `!=`. `std/list.partition` is compiled too. Three programs by authors who had not
seen the compiler go from no gain to 18, 5.2 and 2.6 times the speed of the VM. Building a string or looking inside one
(`"${a}${b}"`, `length`, `split`) still runs on the VM.
