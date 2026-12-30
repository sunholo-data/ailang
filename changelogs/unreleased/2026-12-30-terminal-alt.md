### Fixed — terminal input after an unsupported Alt key

A delayed terminal read could discard digits typed after an unsupported Alt key. The decoder now reports the key once and preserves the following input.
