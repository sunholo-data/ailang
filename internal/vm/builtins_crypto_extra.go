package vm

import (
	"fmt"

	"github.com/sunholo-data/ailang/internal/builtins"
	"github.com/sunholo-data/ailang/internal/bytecode"
)

// Core-6: VM-native pure std/crypto builtins (AEAD, Ed25519, SHA-512, KDF).
// Shared crypto implementations live in internal/builtins/crypto_extra.go so
// the VM and evaluator agree bit-for-bit on outputs and error messages.
//
// Effectful _rand_bytes is dispatched via bytecode.EffectBuiltinNames
// ("__rand_bytes") through internal/vm/effects.go.

func builtinCryptoSha512Hex(args []bytecode.Value) (bytecode.Value, error) {
	if len(args) != 1 || args[0].Tag != bytecode.TagString {
		return bytecode.Value{}, fmt.Errorf("_crypto_sha512hex: expected 1 string arg")
	}
	return bytecode.NewString(builtins.CryptoSha512Hex(args[0].AsString())), nil
}

func builtinCryptoSha512Bytes(args []bytecode.Value) (bytecode.Value, error) {
	if len(args) != 1 || args[0].Tag != bytecode.TagBytes {
		return bytecode.Value{}, fmt.Errorf("_crypto_sha512bytes: expected 1 bytes arg")
	}
	return bytecode.NewBytes(&bytecode.BytesObj{B: builtins.CryptoSha512Bytes(args[0].AsBytes().B)}), nil
}

func builtinCryptoHmacSha512(args []bytecode.Value) (bytecode.Value, error) {
	if len(args) != 2 || args[0].Tag != bytecode.TagString || args[1].Tag != bytecode.TagString {
		return bytecode.Value{}, fmt.Errorf("_crypto_hmacsha512: expected (string, string)")
	}
	return bytecode.NewString(builtins.CryptoHmacSha512Hex(args[0].AsString(), args[1].AsString())), nil
}

func builtinCryptoHmacSha512Bytes(args []bytecode.Value) (bytecode.Value, error) {
	if len(args) != 2 || args[0].Tag != bytecode.TagBytes || args[1].Tag != bytecode.TagBytes {
		return bytecode.Value{}, fmt.Errorf("_crypto_hmacsha512bytes: expected (bytes, bytes)")
	}
	out := builtins.CryptoHmacSha512Bytes(args[0].AsBytes().B, args[1].AsBytes().B)
	return bytecode.NewBytes(&bytecode.BytesObj{B: out}), nil
}

func builtinCryptoAesGcmEncrypt(args []bytecode.Value) (bytecode.Value, error) {
	if len(args) != 4 ||
		args[0].Tag != bytecode.TagBytes ||
		args[1].Tag != bytecode.TagBytes ||
		args[2].Tag != bytecode.TagBytes ||
		args[3].Tag != bytecode.TagBytes {
		return bytecode.Value{}, fmt.Errorf("_crypto_aes_gcm_encrypt: expected (bytes, bytes, bytes, bytes)")
	}
	ct, err := builtins.CryptoAesGcmEncrypt(
		args[0].AsBytes().B,
		args[1].AsBytes().B,
		args[2].AsBytes().B,
		args[3].AsBytes().B,
	)
	if err != nil {
		return vmResultErr(err.Error()), nil
	}
	return vmResultOk(bytecode.NewBytes(&bytecode.BytesObj{B: ct})), nil
}

func builtinCryptoAesGcmDecrypt(args []bytecode.Value) (bytecode.Value, error) {
	if len(args) != 4 ||
		args[0].Tag != bytecode.TagBytes ||
		args[1].Tag != bytecode.TagBytes ||
		args[2].Tag != bytecode.TagBytes ||
		args[3].Tag != bytecode.TagBytes {
		return bytecode.Value{}, fmt.Errorf("_crypto_aes_gcm_decrypt: expected (bytes, bytes, bytes, bytes)")
	}
	pt, err := builtins.CryptoAesGcmDecrypt(
		args[0].AsBytes().B,
		args[1].AsBytes().B,
		args[2].AsBytes().B,
		args[3].AsBytes().B,
	)
	if err != nil {
		return vmResultErr(err.Error()), nil
	}
	return vmResultOk(bytecode.NewBytes(&bytecode.BytesObj{B: pt})), nil
}

func builtinCryptoEd25519FromSeed(args []bytecode.Value) (bytecode.Value, error) {
	if len(args) != 1 || args[0].Tag != bytecode.TagBytes {
		return bytecode.Value{}, fmt.Errorf("_crypto_ed25519_from_seed: expected 1 bytes arg")
	}
	pub, priv, err := builtins.CryptoEd25519FromSeed(args[0].AsBytes().B)
	if err != nil {
		return vmResultErr(err.Error()), nil
	}
	return vmResultOk(bytecode.NewRecord([]bytecode.RecordField{
		{Name: "privateKey", Value: bytecode.NewBytes(&bytecode.BytesObj{B: priv})},
		{Name: "publicKey", Value: bytecode.NewBytes(&bytecode.BytesObj{B: pub})},
	})), nil
}

func builtinCryptoEd25519Sign(args []bytecode.Value) (bytecode.Value, error) {
	if len(args) != 2 || args[0].Tag != bytecode.TagBytes || args[1].Tag != bytecode.TagBytes {
		return bytecode.Value{}, fmt.Errorf("_crypto_ed25519_sign: expected (bytes, bytes)")
	}
	sig, err := builtins.CryptoEd25519Sign(args[0].AsBytes().B, args[1].AsBytes().B)
	if err != nil {
		return vmResultErr(err.Error()), nil
	}
	return vmResultOk(bytecode.NewBytes(&bytecode.BytesObj{B: sig})), nil
}

func builtinCryptoEd25519Verify(args []bytecode.Value) (bytecode.Value, error) {
	if len(args) != 3 ||
		args[0].Tag != bytecode.TagBytes ||
		args[1].Tag != bytecode.TagBytes ||
		args[2].Tag != bytecode.TagBytes {
		return bytecode.Value{}, fmt.Errorf("_crypto_ed25519_verify: expected (bytes, bytes, bytes)")
	}
	return bytecode.NewBool(builtins.CryptoEd25519Verify(
		args[0].AsBytes().B,
		args[1].AsBytes().B,
		args[2].AsBytes().B,
	)), nil
}

func builtinCryptoHkdfSha256(args []bytecode.Value) (bytecode.Value, error) {
	if len(args) != 4 ||
		args[0].Tag != bytecode.TagBytes ||
		args[1].Tag != bytecode.TagBytes ||
		args[2].Tag != bytecode.TagBytes ||
		args[3].Tag != bytecode.TagInt {
		return bytecode.Value{}, fmt.Errorf("_crypto_hkdf_sha256: expected (bytes, bytes, bytes, int)")
	}
	derived, err := builtins.CryptoHkdfSha256(
		args[0].AsBytes().B,
		args[1].AsBytes().B,
		args[2].AsBytes().B,
		int(args[3].Int),
	)
	if err != nil {
		return vmResultErr(err.Error()), nil
	}
	return vmResultOk(bytecode.NewBytes(&bytecode.BytesObj{B: derived})), nil
}

func builtinCryptoPbkdf2Sha256(args []bytecode.Value) (bytecode.Value, error) {
	if len(args) != 4 ||
		args[0].Tag != bytecode.TagBytes ||
		args[1].Tag != bytecode.TagBytes ||
		args[2].Tag != bytecode.TagInt ||
		args[3].Tag != bytecode.TagInt {
		return bytecode.Value{}, fmt.Errorf("_crypto_pbkdf2_sha256: expected (bytes, bytes, int, int)")
	}
	derived, err := builtins.CryptoPbkdf2Sha256(
		args[0].AsBytes().B,
		args[1].AsBytes().B,
		int(args[2].Int),
		int(args[3].Int),
	)
	if err != nil {
		return vmResultErr(err.Error()), nil
	}
	return vmResultOk(bytecode.NewBytes(&bytecode.BytesObj{B: derived})), nil
}
