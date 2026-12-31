### Fixed — Newline-separated block lines starting with `not` and prefix operators (#3000)

In `{ }` blocks (and unbraced `if`/`match`/dangling-`let` bodies), a new line starting with a strictly prefix token (`not`, `!`, `~`, `\`) or a char literal (`'a'`) now parses as a new statement instead of failing with `expected next token to be }, got not instead`. Same-line missing separators before `not` now report `PAR020` instead of pointing at `}`. Binary `-` across newlines stays an infix continuation.
