### Fixed — three more false proofs in `ailang verify` (2026-12-28)

- `absInt(a) >= 0` was VERIFIED with no warning, but `absInt` of the smallest int is that same negative
  number. It now carries the `int_overflow` caveat, and is a violation under `--int-model=int64`.
- An int division by `-1` had the same gap for the smallest int, with the same fix.
- `_list_extract` with a negative offset was proved empty; the runtime starts at 0.

A function that calls `absInt`, or divides by something that may be `-1`, can now show an `int_overflow`
caveat it did not show before. Bound the input in `requires` to remove it.

### Added — a test that the verifier and the VM agree (2026-12-28)

`TestVerifierAgreesWithVM` runs every operation the verifier can encode on concrete inputs on the bytecode
VM, and asks `verify` to prove the VM's answer: 163 operations, 2135 inputs. It found the three bugs above.
An operation added to the encoder without a row fails
`TestEveryEncodedOperationHasAGroundRow`. This is testing: it finds disagreements, and cannot show there
are none. Design:
[M-VERIFY-RUNTIME-AGREEMENT](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_7_0/m-verify-runtime-agreement.md), milestone M2.
