# Redact sensitive Env.getEnv results at collection

**Status**: Implemented locally, pending integration  
**Issue**: [#2649](https://github.com/sunholo-data/ailang/issues/2649)

The standard-tier collector rendered the runtime result of an environment read before the binding's IFC label could take effect. For a sensitive variable this wrote the value to the effect event. The existing environment policy already identifies sensitive names and defines the operator override.

Apply that policy at the shared effect result renderer, before rendering or retaining a successful read. Keep the variable name in the event and emit a fixed marker in the result. The application still receives its original value. Missing and denied reads retain their diagnostics. The Secret effect always emits its own marker.

## Sprint and verification

- [x] Drive a synthetic value through the normal effect dispatcher and assert the stored result and the result returned to the program independently.
- [x] Verify the existing sensitive-name policy, an ordinary variable, and the explicit redaction opt-out.
- [x] Keep evaluator and VM calls on the existing Env builtin and shared effect dispatch path.

This protects the Env.getEnv effect event. Programs can subsequently pass the returned string to other operations or emit it themselves. Deep function events and application-level egress have separate value policies. The existing policy recognizes key, secret, token, password and credential names.
