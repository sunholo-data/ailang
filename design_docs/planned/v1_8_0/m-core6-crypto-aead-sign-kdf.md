# M-CORE6-CRYPTO-AEAD-SIGN-KDF: `std/crypto` AEAD/Signing/KDF & `std/rand.randomBytes`

**Status**: Implementing
**Parent**: [M-ECOSYSTEM-NUMERIC-PACKAGES](../v1_7_0/m-ecosystem-numeric-packages.md) (Track B, Core-6)
**Target**: v1.8.0 (`@experimental` exports in `std/crypto` and `std/rand`)

## Goal

Provide Go-stdlib-backed constant-time cryptographic primitives in `std/crypto` and a capability-gated CSPRNG byte generator in `std/rand` so ecosystem packages (JWT/JWS, encrypted storage, webhook signing, content addressing, key derivation) never hand-roll cryptography in userland AILANG.

Zero new external dependencies are added: all primitives use Go 1.26 standard library packages (`crypto/sha512`, `crypto/hmac`, `crypto/aes`, `crypto/cipher`, `crypto/ed25519`, `crypto/hkdf`, `crypto/pbkdf2`, `crypto/rand`). `ChaCha20-Poly1305` and `Argon2` are deferred because they live outside the Go standard library (`golang.org/x/crypto` is currently indirect-only in `go.mod`).

## Design Principles

- **Pure & deterministic in `std/crypto`**: Every new `std/crypto` function is `pure`, takes explicit nonces/salts/seeds, and contains **zero hidden RNG**.
- **Explicit capability for randomness**: `randomBytes` lives in `std/rand` and requires `! {Rand}`.
- **Single source of truth**: Shared Go helpers in `internal/builtins/crypto_extra.go` back both the evaluator builtins and the native VM handlers in `internal/vm/builtins_crypto_extra.go`.
- **Fail loudly on invalid inputs**: Wrong key/nonce/seed lengths, truncated ciphertexts, authentication failures, and out-of-range lengths return `Err(message)`. `ed25519Verify` returns `false` on malformed lengths without panicking.

## Public API

### `std/crypto` (`@experimental`, pure, `Since: "v1.8.0"`)

| Export | Signature | Builtin | Semantics |
|--------|-----------|---------|-----------|
| `sha512Hex` | `sha512Hex(input: string) -> string` | `_crypto_sha512hex` | 128-char lowercase hex SHA-512 digest. |
| `sha512Bytes` | `sha512Bytes(data: bytes) -> bytes` | `_crypto_sha512bytes` | Raw 64-byte SHA-512 digest. |
| `hmacSha512` | `hmacSha512(message: string, key: string) -> string` | `_crypto_hmacsha512` | 128-char lowercase hex HMAC-SHA512 digest. |
| `hmacSha512Bytes` | `hmacSha512Bytes(data: bytes, key: bytes) -> bytes` | `_crypto_hmacsha512bytes` | Raw 64-byte HMAC-SHA512 digest. |
| `aesGcmEncrypt` | `aesGcmEncrypt(key: bytes, nonce: bytes, plaintext: bytes, aad: bytes) -> Result[bytes, string]` | `_crypto_aes_gcm_encrypt` | AES-128/192/256-GCM; validates 16/24/32B key and 12B nonce; returns `ciphertext \|\| 16B tag`. |
| `aesGcmDecrypt` | `aesGcmDecrypt(key: bytes, nonce: bytes, ciphertext: bytes, aad: bytes) -> Result[bytes, string]` | `_crypto_aes_gcm_decrypt` | AES-128/192/256-GCM open; validates key, nonce, and `len >= 16`; returns generic `"authentication failed"` error on tag mismatch. |
| `ed25519FromSeed` | `ed25519FromSeed(seed32: bytes) -> Result[{ publicKey: bytes, privateKey: bytes }, string]` | `_crypto_ed25519_from_seed` | Deterministic Ed25519 keypair derivation from an explicit 32-byte seed (32B public, 64B private). |
| `ed25519Sign` | `ed25519Sign(privateKey: bytes, message: bytes) -> Result[bytes, string]` | `_crypto_ed25519_sign` | Validates 64B private key; returns deterministic 64B Ed25519 signature. |
| `ed25519Verify` | `ed25519Verify(publicKey: bytes, message: bytes, signature: bytes) -> bool` | `_crypto_ed25519_verify` | Verifies Ed25519 signature; returns `false` on wrong key/signature length or invalid signature. |
| `hkdfSha256` | `hkdfSha256(secret: bytes, salt: bytes, info: bytes, length: int) -> Result[bytes, string]` | `_crypto_hkdf_sha256` | RFC 5869 HKDF-SHA256 via Go `crypto/hkdf`; enforces `0 <= length <= 8160` (`255 * 32`). |
| `pbkdf2Sha256` | `pbkdf2Sha256(password: bytes, salt: bytes, iterations: int, keyLen: int) -> Result[bytes, string]` | `_crypto_pbkdf2_sha256` | PBKDF2-HMAC-SHA256 via Go `crypto/pbkdf2`; enforces `1 <= iterations <= 10_000_000` and `1 <= keyLen <= 1024`. |

### `std/rand` (`@experimental`, `! {Rand}`, `Since: "v1.8.0"`)

| Export | Signature | Builtin | Semantics |
|--------|-----------|---------|-----------|
| `randomBytes` | `randomBytes(n: int) -> Result[bytes, string] ! {Rand}` | `_rand_bytes` | Generates `n` bytes (`0 <= n <= 16 MiB`). Uses `crypto/rand.Read` in `os` and `crypto` modes; draws deterministically from the per-context seeded PRNG in `Rand[mode=seeded]` (and fails loudly with `*SeededModeError` if `AILANG_SEED` is unset). |

## Wiring

- Pure builtins (`_crypto_*`) have native handlers in `internal/vm/builtins_crypto_extra.go` for registration in `internal/bytecode/builtin_names.go` and `internal/vm/builtins.go`.
- Effectful builtin (`_rand_bytes`) is dispatched via `internal/bytecode/effect_names.go` (`__rand_bytes`) through `internal/vm/effects.go`, preserving capability, budget, and trace checks.
