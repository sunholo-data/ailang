### Fixed — Terminal interrupt test no longer races the program under test

- `TestTerminalCLIPTYLifecycle` sent SIGINT just after the program printed `READY`, sometimes before it waited in `readEvent`. Exit 130 is right in that case, and the probe now runs again. A SIGINT that is never delivered still fails the test.
