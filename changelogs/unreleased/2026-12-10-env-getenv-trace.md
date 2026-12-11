### Fixed — mask sensitive environment reads in effect traces

With default redaction, the Env.getEnv effect event now masks successful reads of variables whose names match the environment redaction policy. The running program receives the original value. [#2649](https://github.com/sunholo-data/ailang/issues/2649)
