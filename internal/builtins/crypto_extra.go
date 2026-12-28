package builtins

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ed25519"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"fmt"

	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/types"
)

const (
	// MaxHKDFSha256Len is the RFC 5869 §2.3 maximum output length (255 * 32).
	MaxHKDFSha256Len = 255 * sha256.Size
	// MaxPBKDF2Iterations caps PBKDF2 work per call to avoid accidental DoS.
	MaxPBKDF2Iterations = 10_000_000
	// MaxPBKDF2KeyLen caps PBKDF2 derived key output length in bytes.
	MaxPBKDF2KeyLen = 1024
)

func init() {
	registerSha512Hex()
	registerSha512Bytes()
	registerHmacSha512()
	registerHmacSha512Bytes()
	registerAesGcmEncrypt()
	registerAesGcmDecrypt()
	registerEd25519FromSeed()
	registerEd25519Sign()
	registerEd25519Verify()
	registerHkdfSha256()
	registerPbkdf2Sha256()
	registerRandBytes()
}

// --- Shared pure helpers (used by both evaluator builtins and VM handlers) ---

// CryptoSha512Hex returns the 128-character lowercase hex SHA-512 digest of input.
func CryptoSha512Hex(input string) string {
	sum := sha512.Sum512([]byte(input))
	return hex.EncodeToString(sum[:])
}

// CryptoSha512Bytes returns the raw 64-byte SHA-512 digest of data.
func CryptoSha512Bytes(data []byte) []byte {
	sum := sha512.Sum512(data)
	out := make([]byte, len(sum))
	copy(out, sum[:])
	return out
}

// CryptoHmacSha512Hex returns the 128-character lowercase hex HMAC-SHA512 digest.
func CryptoHmacSha512Hex(message, key string) string {
	mac := hmac.New(sha512.New, []byte(key))
	mac.Write([]byte(message))
	return hex.EncodeToString(mac.Sum(nil))
}

// CryptoHmacSha512Bytes returns the raw 64-byte HMAC-SHA512 digest.
func CryptoHmacSha512Bytes(data, key []byte) []byte {
	mac := hmac.New(sha512.New, key)
	mac.Write(data)
	return mac.Sum(nil)
}

func validateAESKeyLen(op string, key []byte) error {
	switch len(key) {
	case 16, 24, 32:
		return nil
	default:
		return fmt.Errorf("%s: key must be 16, 24, or 32 bytes, got %d", op, len(key))
	}
}

// CryptoAesGcmEncrypt encrypts plaintext with AES-128/192/256-GCM using an
// explicit 12-byte nonce and associated data, returning ciphertext || 16B tag.
func CryptoAesGcmEncrypt(key, nonce, plaintext, aad []byte) ([]byte, error) {
	if err := validateAESKeyLen("aesGcmEncrypt", key); err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("aesGcmEncrypt: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("aesGcmEncrypt: %w", err)
	}
	if len(nonce) != gcm.NonceSize() {
		return nil, fmt.Errorf("aesGcmEncrypt: nonce must be %d bytes, got %d", gcm.NonceSize(), len(nonce))
	}
	out := gcm.Seal(nil, nonce, plaintext, aad)
	if out == nil {
		out = []byte{}
	}
	return out, nil
}

// CryptoAesGcmDecrypt decrypts and authenticates ciphertext (with trailing 16B
// tag) using AES-128/192/256-GCM and an explicit 12-byte nonce.
func CryptoAesGcmDecrypt(key, nonce, ciphertext, aad []byte) ([]byte, error) {
	if err := validateAESKeyLen("aesGcmDecrypt", key); err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("aesGcmDecrypt: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("aesGcmDecrypt: %w", err)
	}
	if len(nonce) != gcm.NonceSize() {
		return nil, fmt.Errorf("aesGcmDecrypt: nonce must be %d bytes, got %d", gcm.NonceSize(), len(nonce))
	}
	if len(ciphertext) < gcm.Overhead() {
		return nil, fmt.Errorf("aesGcmDecrypt: ciphertext too short (got %d bytes, need at least %d)", len(ciphertext), gcm.Overhead())
	}
	out, err := gcm.Open(nil, nonce, ciphertext, aad)
	if err != nil {
		return nil, fmt.Errorf("aesGcmDecrypt: authentication failed")
	}
	if out == nil {
		out = []byte{}
	}
	return out, nil
}

// CryptoEd25519FromSeed deterministically derives an Ed25519 keypair from a
// 32-byte seed, returning copied (publicKey, privateKey) slices.
func CryptoEd25519FromSeed(seed32 []byte) (pub []byte, priv []byte, err error) {
	if len(seed32) != ed25519.SeedSize {
		return nil, nil, fmt.Errorf("ed25519FromSeed: seed must be %d bytes, got %d", ed25519.SeedSize, len(seed32))
	}
	key := ed25519.NewKeyFromSeed(seed32)
	priv = make([]byte, ed25519.PrivateKeySize)
	copy(priv, key)
	pubKey := key.Public().(ed25519.PublicKey)
	pub = make([]byte, ed25519.PublicKeySize)
	copy(pub, pubKey)
	return pub, priv, nil
}

// CryptoEd25519Sign returns the deterministic 64-byte Ed25519 signature over message.
func CryptoEd25519Sign(privateKey, message []byte) ([]byte, error) {
	if len(privateKey) != ed25519.PrivateKeySize {
		return nil, fmt.Errorf("ed25519Sign: private key must be %d bytes, got %d", ed25519.PrivateKeySize, len(privateKey))
	}
	return ed25519.Sign(ed25519.PrivateKey(privateKey), message), nil
}

// CryptoEd25519Verify verifies an Ed25519 signature, returning false for
// malformed key or signature lengths without panicking.
func CryptoEd25519Verify(publicKey, message, signature []byte) bool {
	if len(publicKey) != ed25519.PublicKeySize || len(signature) != ed25519.SignatureSize {
		return false
	}
	return ed25519.Verify(ed25519.PublicKey(publicKey), message, signature)
}

// CryptoHkdfSha256 derives length bytes via RFC 5869 HKDF-SHA256.
func CryptoHkdfSha256(secret, salt, info []byte, length int) ([]byte, error) {
	if length < 0 || length > MaxHKDFSha256Len {
		return nil, fmt.Errorf("hkdfSha256: length must be in [0, %d], got %d", MaxHKDFSha256Len, length)
	}
	if length == 0 {
		return []byte{}, nil
	}
	derived, err := hkdf.Key(sha256.New, secret, salt, string(info), length)
	if err != nil {
		return nil, fmt.Errorf("hkdfSha256: %w", err)
	}
	return derived, nil
}

// CryptoPbkdf2Sha256 derives keyLen bytes via PBKDF2-HMAC-SHA256.
func CryptoPbkdf2Sha256(password, salt []byte, iterations, keyLen int) ([]byte, error) {
	if iterations < 1 || iterations > MaxPBKDF2Iterations {
		return nil, fmt.Errorf("pbkdf2Sha256: iterations must be in [1, %d], got %d", MaxPBKDF2Iterations, iterations)
	}
	if keyLen < 1 || keyLen > MaxPBKDF2KeyLen {
		return nil, fmt.Errorf("pbkdf2Sha256: keyLen must be in [1, %d], got %d", MaxPBKDF2KeyLen, keyLen)
	}
	derived, err := pbkdf2.Key(sha256.New, string(password), salt, iterations, keyLen)
	if err != nil {
		return nil, fmt.Errorf("pbkdf2Sha256: %w", err)
	}
	return derived, nil
}

// --- Result helpers for evaluator builtins ---

func cryptoWrapOk(val eval.Value) eval.Value {
	return &eval.TaggedValue{
		ModulePath: "std/result",
		TypeName:   "Result",
		CtorName:   "Ok",
		Fields:     []eval.Value{val},
	}
}

func cryptoWrapErr(msg string) eval.Value {
	return &eval.TaggedValue{
		ModulePath: "std/result",
		TypeName:   "Result",
		CtorName:   "Err",
		Fields:     []eval.Value{&eval.StringValue{Value: msg}},
	}
}

// --- Builtin registrations ---

func registerSha512Hex() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/crypto",
		Name:    "_crypto_sha512hex",
		NumArgs: 1,
		IsPure:  true,
		Effect:  "",
		Type: func() types.Type {
			T := types.NewBuilder()
			return T.Func(T.String()).Returns(T.String()).Build()
		},
		Impl: func(_ *effects.EffContext, args []eval.Value) (eval.Value, error) {
			s, ok := args[0].(*eval.StringValue)
			if !ok {
				return nil, fmt.Errorf("_crypto_sha512hex: expected String, got %T", args[0])
			}
			return &eval.StringValue{Value: CryptoSha512Hex(s.Value)}, nil
		},
		Metadata: &BuiltinMetadata{
			Description: "SHA-512 hash of a string, returned as 128-character lowercase hex",
			Params:      []ParamDoc{{Name: "input", Description: "The string to hash"}},
			Returns:     "128-character lowercase hex digest",
			Since:       "v1.8.0",
			Stability:   StabilityExperimental,
			Tags:        []string{"crypto", "hash", "sha512", "security"},
			Category:    "crypto",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _crypto_sha512hex: %v", err))
	}
}

func registerSha512Bytes() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/crypto",
		Name:    "_crypto_sha512bytes",
		NumArgs: 1,
		IsPure:  true,
		Effect:  "",
		Type: func() types.Type {
			T := types.NewBuilder()
			return T.Func(T.Bytes()).Returns(T.Bytes()).Build()
		},
		Impl: func(_ *effects.EffContext, args []eval.Value) (eval.Value, error) {
			b, ok := args[0].(*eval.BytesValue)
			if !ok {
				return nil, fmt.Errorf("_crypto_sha512bytes: expected Bytes, got %T", args[0])
			}
			return &eval.BytesValue{Value: CryptoSha512Bytes(b.Value)}, nil
		},
		Metadata: &BuiltinMetadata{
			Description: "SHA-512 hash of raw bytes, returned as raw 64-byte digest",
			Params:      []ParamDoc{{Name: "data", Description: "The bytes to hash"}},
			Returns:     "Raw 64-byte SHA-512 digest",
			Since:       "v1.8.0",
			Stability:   StabilityExperimental,
			Tags:        []string{"crypto", "hash", "sha512", "bytes", "security"},
			Category:    "crypto",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _crypto_sha512bytes: %v", err))
	}
}

func registerHmacSha512() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/crypto",
		Name:    "_crypto_hmacsha512",
		NumArgs: 2,
		IsPure:  true,
		Effect:  "",
		Type: func() types.Type {
			T := types.NewBuilder()
			return T.Func(T.String(), T.String()).Returns(T.String()).Build()
		},
		Impl: func(_ *effects.EffContext, args []eval.Value) (eval.Value, error) {
			msg, ok := args[0].(*eval.StringValue)
			if !ok {
				return nil, fmt.Errorf("_crypto_hmacsha512: expected String for message, got %T", args[0])
			}
			key, ok := args[1].(*eval.StringValue)
			if !ok {
				return nil, fmt.Errorf("_crypto_hmacsha512: expected String for key, got %T", args[1])
			}
			return &eval.StringValue{Value: CryptoHmacSha512Hex(msg.Value, key.Value)}, nil
		},
		Metadata: &BuiltinMetadata{
			Description: "HMAC-SHA512 keyed hash returning 128-character lowercase hex",
			Params: []ParamDoc{
				{Name: "message", Description: "The message to authenticate"},
				{Name: "key", Description: "The secret key"},
			},
			Returns:   "128-character lowercase hex HMAC-SHA512 digest",
			Since:     "v1.8.0",
			Stability: StabilityExperimental,
			Tags:      []string{"crypto", "hmac", "sha512", "authentication", "security"},
			Category:  "crypto",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _crypto_hmacsha512: %v", err))
	}
}

func registerHmacSha512Bytes() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/crypto",
		Name:    "_crypto_hmacsha512bytes",
		NumArgs: 2,
		IsPure:  true,
		Effect:  "",
		Type: func() types.Type {
			T := types.NewBuilder()
			return T.Func(T.Bytes(), T.Bytes()).Returns(T.Bytes()).Build()
		},
		Impl: func(_ *effects.EffContext, args []eval.Value) (eval.Value, error) {
			data, ok := args[0].(*eval.BytesValue)
			if !ok {
				return nil, fmt.Errorf("_crypto_hmacsha512bytes: expected Bytes for data, got %T", args[0])
			}
			key, ok := args[1].(*eval.BytesValue)
			if !ok {
				return nil, fmt.Errorf("_crypto_hmacsha512bytes: expected Bytes for key, got %T", args[1])
			}
			return &eval.BytesValue{Value: CryptoHmacSha512Bytes(data.Value, key.Value)}, nil
		},
		Metadata: &BuiltinMetadata{
			Description: "Byte-oriented HMAC-SHA512 returning the raw 64-byte MAC",
			Params: []ParamDoc{
				{Name: "data", Description: "The message bytes to authenticate"},
				{Name: "key", Description: "The secret key bytes"},
			},
			Returns:   "Raw 64-byte HMAC-SHA512 digest",
			Since:     "v1.8.0",
			Stability: StabilityExperimental,
			Tags:      []string{"crypto", "hmac", "sha512", "bytes", "authentication", "security"},
			Category:  "crypto",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _crypto_hmacsha512bytes: %v", err))
	}
}

func registerAesGcmEncrypt() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/crypto",
		Name:    "_crypto_aes_gcm_encrypt",
		NumArgs: 4,
		IsPure:  true,
		Effect:  "",
		Type: func() types.Type {
			T := types.NewBuilder()
			return T.Func(T.Bytes(), T.Bytes(), T.Bytes(), T.Bytes()).
				Returns(T.App("Result", T.Bytes(), T.String())).Build()
		},
		Impl: func(_ *effects.EffContext, args []eval.Value) (eval.Value, error) {
			key, ok := args[0].(*eval.BytesValue)
			if !ok {
				return nil, fmt.Errorf("_crypto_aes_gcm_encrypt: expected Bytes for key, got %T", args[0])
			}
			nonce, ok := args[1].(*eval.BytesValue)
			if !ok {
				return nil, fmt.Errorf("_crypto_aes_gcm_encrypt: expected Bytes for nonce, got %T", args[1])
			}
			pt, ok := args[2].(*eval.BytesValue)
			if !ok {
				return nil, fmt.Errorf("_crypto_aes_gcm_encrypt: expected Bytes for plaintext, got %T", args[2])
			}
			aad, ok := args[3].(*eval.BytesValue)
			if !ok {
				return nil, fmt.Errorf("_crypto_aes_gcm_encrypt: expected Bytes for aad, got %T", args[3])
			}
			ct, err := CryptoAesGcmEncrypt(key.Value, nonce.Value, pt.Value, aad.Value)
			if err != nil {
				return cryptoWrapErr(err.Error()), nil
			}
			return cryptoWrapOk(&eval.BytesValue{Value: ct}), nil
		},
		Metadata: &BuiltinMetadata{
			Description: "Encrypt bytes with AES-128/192/256-GCM using an explicit 12-byte nonce",
			Params: []ParamDoc{
				{Name: "key", Description: "AES key (16, 24, or 32 bytes)"},
				{Name: "nonce", Description: "Unique 12-byte GCM nonce"},
				{Name: "plaintext", Description: "Plaintext bytes to encrypt"},
				{Name: "aad", Description: "Additional authenticated data"},
			},
			Returns:   "Result[bytes, string]: Ok(ciphertext || 16-byte tag) or Err(message)",
			Since:     "v1.8.0",
			Stability: StabilityExperimental,
			Tags:      []string{"crypto", "aead", "aes", "gcm", "encrypt", "security"},
			Category:  "crypto",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _crypto_aes_gcm_encrypt: %v", err))
	}
}

func registerAesGcmDecrypt() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/crypto",
		Name:    "_crypto_aes_gcm_decrypt",
		NumArgs: 4,
		IsPure:  true,
		Effect:  "",
		Type: func() types.Type {
			T := types.NewBuilder()
			return T.Func(T.Bytes(), T.Bytes(), T.Bytes(), T.Bytes()).
				Returns(T.App("Result", T.Bytes(), T.String())).Build()
		},
		Impl: func(_ *effects.EffContext, args []eval.Value) (eval.Value, error) {
			key, ok := args[0].(*eval.BytesValue)
			if !ok {
				return nil, fmt.Errorf("_crypto_aes_gcm_decrypt: expected Bytes for key, got %T", args[0])
			}
			nonce, ok := args[1].(*eval.BytesValue)
			if !ok {
				return nil, fmt.Errorf("_crypto_aes_gcm_decrypt: expected Bytes for nonce, got %T", args[1])
			}
			ct, ok := args[2].(*eval.BytesValue)
			if !ok {
				return nil, fmt.Errorf("_crypto_aes_gcm_decrypt: expected Bytes for ciphertext, got %T", args[2])
			}
			aad, ok := args[3].(*eval.BytesValue)
			if !ok {
				return nil, fmt.Errorf("_crypto_aes_gcm_decrypt: expected Bytes for aad, got %T", args[3])
			}
			pt, err := CryptoAesGcmDecrypt(key.Value, nonce.Value, ct.Value, aad.Value)
			if err != nil {
				return cryptoWrapErr(err.Error()), nil
			}
			return cryptoWrapOk(&eval.BytesValue{Value: pt}), nil
		},
		Metadata: &BuiltinMetadata{
			Description: "Decrypt and authenticate bytes with AES-128/192/256-GCM",
			Params: []ParamDoc{
				{Name: "key", Description: "AES key (16, 24, or 32 bytes)"},
				{Name: "nonce", Description: "12-byte GCM nonce used during encryption"},
				{Name: "ciphertext", Description: "Ciphertext with trailing 16-byte authentication tag"},
				{Name: "aad", Description: "Additional authenticated data"},
			},
			Returns:   "Result[bytes, string]: Ok(plaintext) or Err(message)",
			Since:     "v1.8.0",
			Stability: StabilityExperimental,
			Tags:      []string{"crypto", "aead", "aes", "gcm", "decrypt", "security"},
			Category:  "crypto",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _crypto_aes_gcm_decrypt: %v", err))
	}
}

func registerEd25519FromSeed() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/crypto",
		Name:    "_crypto_ed25519_from_seed",
		NumArgs: 1,
		IsPure:  true,
		Effect:  "",
		Type: func() types.Type {
			T := types.NewBuilder()
			keyPair := T.Record(
				types.Field("privateKey", T.Bytes()),
				types.Field("publicKey", T.Bytes()),
			)
			return T.Func(T.Bytes()).Returns(T.App("Result", keyPair, T.String())).Build()
		},
		Impl: func(_ *effects.EffContext, args []eval.Value) (eval.Value, error) {
			seed, ok := args[0].(*eval.BytesValue)
			if !ok {
				return nil, fmt.Errorf("_crypto_ed25519_from_seed: expected Bytes for seed32, got %T", args[0])
			}
			pub, priv, err := CryptoEd25519FromSeed(seed.Value)
			if err != nil {
				return cryptoWrapErr(err.Error()), nil
			}
			return cryptoWrapOk(&eval.RecordValue{
				Fields: map[string]eval.Value{
					"publicKey":  &eval.BytesValue{Value: pub},
					"privateKey": &eval.BytesValue{Value: priv},
				},
			}), nil
		},
		Metadata: &BuiltinMetadata{
			Description: "Deterministically derive an Ed25519 keypair from an explicit 32-byte seed",
			Params:      []ParamDoc{{Name: "seed32", Description: "32-byte Ed25519 seed"}},
			Returns:     "Result[{ publicKey: bytes, privateKey: bytes }, string]",
			Since:       "v1.8.0",
			Stability:   StabilityExperimental,
			Tags:        []string{"crypto", "ed25519", "keypair", "signature", "security"},
			Category:    "crypto",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _crypto_ed25519_from_seed: %v", err))
	}
}

func registerEd25519Sign() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/crypto",
		Name:    "_crypto_ed25519_sign",
		NumArgs: 2,
		IsPure:  true,
		Effect:  "",
		Type: func() types.Type {
			T := types.NewBuilder()
			return T.Func(T.Bytes(), T.Bytes()).Returns(T.App("Result", T.Bytes(), T.String())).Build()
		},
		Impl: func(_ *effects.EffContext, args []eval.Value) (eval.Value, error) {
			priv, ok := args[0].(*eval.BytesValue)
			if !ok {
				return nil, fmt.Errorf("_crypto_ed25519_sign: expected Bytes for privateKey, got %T", args[0])
			}
			msg, ok := args[1].(*eval.BytesValue)
			if !ok {
				return nil, fmt.Errorf("_crypto_ed25519_sign: expected Bytes for message, got %T", args[1])
			}
			sig, err := CryptoEd25519Sign(priv.Value, msg.Value)
			if err != nil {
				return cryptoWrapErr(err.Error()), nil
			}
			return cryptoWrapOk(&eval.BytesValue{Value: sig}), nil
		},
		Metadata: &BuiltinMetadata{
			Description: "Sign a message with a 64-byte Ed25519 private key",
			Params: []ParamDoc{
				{Name: "privateKey", Description: "64-byte Ed25519 private key"},
				{Name: "message", Description: "Message bytes to sign"},
			},
			Returns:   "Result[bytes, string]: Ok(64-byte signature) or Err(message)",
			Since:     "v1.8.0",
			Stability: StabilityExperimental,
			Tags:      []string{"crypto", "ed25519", "sign", "signature", "security"},
			Category:  "crypto",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _crypto_ed25519_sign: %v", err))
	}
}

func registerEd25519Verify() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/crypto",
		Name:    "_crypto_ed25519_verify",
		NumArgs: 3,
		IsPure:  true,
		Effect:  "",
		Type: func() types.Type {
			T := types.NewBuilder()
			return T.Func(T.Bytes(), T.Bytes(), T.Bytes()).Returns(T.Bool()).Build()
		},
		Impl: func(_ *effects.EffContext, args []eval.Value) (eval.Value, error) {
			pub, ok := args[0].(*eval.BytesValue)
			if !ok {
				return nil, fmt.Errorf("_crypto_ed25519_verify: expected Bytes for publicKey, got %T", args[0])
			}
			msg, ok := args[1].(*eval.BytesValue)
			if !ok {
				return nil, fmt.Errorf("_crypto_ed25519_verify: expected Bytes for message, got %T", args[1])
			}
			sig, ok := args[2].(*eval.BytesValue)
			if !ok {
				return nil, fmt.Errorf("_crypto_ed25519_verify: expected Bytes for signature, got %T", args[2])
			}
			return &eval.BoolValue{Value: CryptoEd25519Verify(pub.Value, msg.Value, sig.Value)}, nil
		},
		Metadata: &BuiltinMetadata{
			Description: "Verify a 64-byte Ed25519 signature against a 32-byte public key",
			Params: []ParamDoc{
				{Name: "publicKey", Description: "32-byte Ed25519 public key"},
				{Name: "message", Description: "Message bytes that were signed"},
				{Name: "signature", Description: "64-byte Ed25519 signature"},
			},
			Returns:   "bool: true if signature is valid, false otherwise",
			Since:     "v1.8.0",
			Stability: StabilityExperimental,
			Tags:      []string{"crypto", "ed25519", "verify", "signature", "security"},
			Category:  "crypto",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _crypto_ed25519_verify: %v", err))
	}
}

func registerHkdfSha256() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/crypto",
		Name:    "_crypto_hkdf_sha256",
		NumArgs: 4,
		IsPure:  true,
		Effect:  "",
		Type: func() types.Type {
			T := types.NewBuilder()
			return T.Func(T.Bytes(), T.Bytes(), T.Bytes(), T.Int()).
				Returns(T.App("Result", T.Bytes(), T.String())).Build()
		},
		Impl: func(_ *effects.EffContext, args []eval.Value) (eval.Value, error) {
			secret, ok := args[0].(*eval.BytesValue)
			if !ok {
				return nil, fmt.Errorf("_crypto_hkdf_sha256: expected Bytes for secret, got %T", args[0])
			}
			salt, ok := args[1].(*eval.BytesValue)
			if !ok {
				return nil, fmt.Errorf("_crypto_hkdf_sha256: expected Bytes for salt, got %T", args[1])
			}
			info, ok := args[2].(*eval.BytesValue)
			if !ok {
				return nil, fmt.Errorf("_crypto_hkdf_sha256: expected Bytes for info, got %T", args[2])
			}
			length, ok := args[3].(*eval.IntValue)
			if !ok {
				return nil, fmt.Errorf("_crypto_hkdf_sha256: expected Int for length, got %T", args[3])
			}
			derived, err := CryptoHkdfSha256(secret.Value, salt.Value, info.Value, length.Value)
			if err != nil {
				return cryptoWrapErr(err.Error()), nil
			}
			return cryptoWrapOk(&eval.BytesValue{Value: derived}), nil
		},
		Metadata: &BuiltinMetadata{
			Description: "Derive key material using RFC 5869 HKDF-SHA256",
			Params: []ParamDoc{
				{Name: "secret", Description: "Input keying material (IKM)"},
				{Name: "salt", Description: "Optional salt bytes (empty allowed)"},
				{Name: "info", Description: "Optional context/application info bytes"},
				{Name: "length", Description: "Output key length in bytes (0..8160)"},
			},
			Returns:   "Result[bytes, string]: Ok(derived key) or Err(message)",
			Since:     "v1.8.0",
			Stability: StabilityExperimental,
			Tags:      []string{"crypto", "kdf", "hkdf", "sha256", "security"},
			Category:  "crypto",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _crypto_hkdf_sha256: %v", err))
	}
}

func registerPbkdf2Sha256() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/crypto",
		Name:    "_crypto_pbkdf2_sha256",
		NumArgs: 4,
		IsPure:  true,
		Effect:  "",
		Type: func() types.Type {
			T := types.NewBuilder()
			return T.Func(T.Bytes(), T.Bytes(), T.Int(), T.Int()).
				Returns(T.App("Result", T.Bytes(), T.String())).Build()
		},
		Impl: func(_ *effects.EffContext, args []eval.Value) (eval.Value, error) {
			password, ok := args[0].(*eval.BytesValue)
			if !ok {
				return nil, fmt.Errorf("_crypto_pbkdf2_sha256: expected Bytes for password, got %T", args[0])
			}
			salt, ok := args[1].(*eval.BytesValue)
			if !ok {
				return nil, fmt.Errorf("_crypto_pbkdf2_sha256: expected Bytes for salt, got %T", args[1])
			}
			iterations, ok := args[2].(*eval.IntValue)
			if !ok {
				return nil, fmt.Errorf("_crypto_pbkdf2_sha256: expected Int for iterations, got %T", args[2])
			}
			keyLen, ok := args[3].(*eval.IntValue)
			if !ok {
				return nil, fmt.Errorf("_crypto_pbkdf2_sha256: expected Int for keyLen, got %T", args[3])
			}
			derived, err := CryptoPbkdf2Sha256(password.Value, salt.Value, iterations.Value, keyLen.Value)
			if err != nil {
				return cryptoWrapErr(err.Error()), nil
			}
			return cryptoWrapOk(&eval.BytesValue{Value: derived}), nil
		},
		Metadata: &BuiltinMetadata{
			Description: "Derive key material using PBKDF2-HMAC-SHA256",
			Params: []ParamDoc{
				{Name: "password", Description: "Password bytes"},
				{Name: "salt", Description: "Explicit salt bytes"},
				{Name: "iterations", Description: "Iteration count (1..10000000)"},
				{Name: "keyLen", Description: "Derived key length in bytes (1..1024)"},
			},
			Returns:   "Result[bytes, string]: Ok(derived key) or Err(message)",
			Since:     "v1.8.0",
			Stability: StabilityExperimental,
			Tags:      []string{"crypto", "kdf", "pbkdf2", "sha256", "security"},
			Category:  "crypto",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _crypto_pbkdf2_sha256: %v", err))
	}
}

func registerRandBytes() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/rand",
		Name:    "_rand_bytes",
		NumArgs: 1,
		IsPure:  false,
		Effect:  "Rand",
		Type: func() types.Type {
			T := types.NewBuilder()
			return T.Func(T.Int()).Returns(T.App("Result", T.Bytes(), T.String())).Effects("Rand")
		},
		Impl: func(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
			if err := ctx.RequireCapWithBudget("Rand", ""); err != nil {
				return nil, err
			}
			n, ok := args[0].(*eval.IntValue)
			if !ok {
				return nil, fmt.Errorf("_rand_bytes: expected Int for n, got %T", args[0])
			}
			buf, err := ctx.RandBytes("_rand_bytes", n.Value)
			if err != nil {
				var sme *effects.SeededModeError
				if errors.As(err, &sme) {
					return nil, err
				}
				return cryptoWrapErr(err.Error()), nil
			}
			return cryptoWrapOk(&eval.BytesValue{Value: buf}), nil
		},
		Metadata: &BuiltinMetadata{
			Description: "Generate n random bytes (CSPRNG in os/crypto mode, deterministic in seeded mode)",
			Params:      []ParamDoc{{Name: "n", Description: "Number of random bytes to generate (0..16777216)"}},
			Returns:     "Result[bytes, string]: Ok(random bytes) or Err(message)",
			Since:       "v1.8.0",
			Stability:   StabilityExperimental,
			Tags:        []string{"random", "rand", "bytes", "csprng", "crypto", "security"},
			Category:    "rand",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _rand_bytes: %v", err))
	}
}
