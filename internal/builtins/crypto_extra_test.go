package builtins

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"testing"

	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
)

func cryptoMustDecodeHex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatalf("bad hex %q: %v", s, err)
	}
	return b
}

func cryptoExpectOkBytes(t *testing.T, v eval.Value) []byte {
	t.Helper()
	tv, ok := v.(*eval.TaggedValue)
	if !ok || tv.CtorName != "Ok" || len(tv.Fields) != 1 {
		t.Fatalf("expected Ok(bytes), got %#v", v)
	}
	bv, ok := tv.Fields[0].(*eval.BytesValue)
	if !ok {
		t.Fatalf("expected BytesValue inside Ok, got %T", tv.Fields[0])
	}
	return bv.Value
}

func cryptoExpectErrString(t *testing.T, v eval.Value) string {
	t.Helper()
	tv, ok := v.(*eval.TaggedValue)
	if !ok || tv.CtorName != "Err" || len(tv.Fields) != 1 {
		t.Fatalf("expected Err(string), got %#v", v)
	}
	sv, ok := tv.Fields[0].(*eval.StringValue)
	if !ok {
		t.Fatalf("expected StringValue inside Err, got %T", tv.Fields[0])
	}
	return sv.Value
}

func callCryptoExtraBuiltin(t *testing.T, name string, ctx *effects.EffContext, args ...eval.Value) (eval.Value, error) {
	t.Helper()
	spec, ok := GetSpec(name)
	if !ok {
		t.Fatalf("builtin %q is not registered", name)
	}
	return spec.Impl(ctx, args)
}

func TestCryptoExtra_Sha512AndHmac(t *testing.T) {
	// FIPS 180-4 SHA-512("abc")
	const wantAbc = "ddaf35a193617abacc417349ae20413112e6fa4e89a97ea20a9eeee64b55d39a2192992a274fc1a836ba3c23a3feebbd454d4423643ce80e2a9ac94fa54ca49f"

	gotHexV, err := callCryptoExtraBuiltin(t, "_crypto_sha512hex", nil, &eval.StringValue{Value: "abc"})
	if err != nil {
		t.Fatalf("_crypto_sha512hex: %v", err)
	}
	if got := gotHexV.(*eval.StringValue).Value; got != wantAbc {
		t.Errorf("sha512Hex(abc) = %s, want %s", got, wantAbc)
	}

	gotBytesV, err := callCryptoExtraBuiltin(t, "_crypto_sha512bytes", nil, &eval.BytesValue{Value: []byte("abc")})
	if err != nil {
		t.Fatalf("_crypto_sha512bytes: %v", err)
	}
	sum := sha512.Sum512([]byte("abc"))
	if !bytes.Equal(gotBytesV.(*eval.BytesValue).Value, sum[:]) {
		t.Errorf("sha512Bytes(abc) mismatch")
	}

	// RFC 4231 Case 2: key = "Jefe", data = "what do ya want for nothing?"
	const wantRFC4231Case2 = "164b7a7bfcf819e2e395fbe73b56e0a387bd64222e831fd610270cd7ea2505549758bf75c05a994a6d034f65f8f0e6fdcaeab1a34d4a6b4b636e070a38bce737"
	hmacHexV, err := callCryptoExtraBuiltin(t, "_crypto_hmacsha512", nil,
		&eval.StringValue{Value: "what do ya want for nothing?"},
		&eval.StringValue{Value: "Jefe"},
	)
	if err != nil {
		t.Fatalf("_crypto_hmacsha512: %v", err)
	}
	if got := hmacHexV.(*eval.StringValue).Value; got != wantRFC4231Case2 {
		t.Errorf("hmacSha512 RFC4231-2 = %s, want %s", got, wantRFC4231Case2)
	}

	hmacBytesV, err := callCryptoExtraBuiltin(t, "_crypto_hmacsha512bytes", nil,
		&eval.BytesValue{Value: []byte("what do ya want for nothing?")},
		&eval.BytesValue{Value: []byte("Jefe")},
	)
	if err != nil {
		t.Fatalf("_crypto_hmacsha512bytes: %v", err)
	}
	if got := hex.EncodeToString(hmacBytesV.(*eval.BytesValue).Value); got != wantRFC4231Case2 {
		t.Errorf("hmacSha512Bytes RFC4231-2 = %s, want %s", got, wantRFC4231Case2)
	}
}

func TestCryptoExtra_AesGcm(t *testing.T) {
	nonce := cryptoMustDecodeHex(t, "000102030405060708090a0b")
	aad := []byte("header-aad")
	plaintext := []byte("hello secret world")

	for _, keyLen := range []int{16, 24, 32} {
		key := bytes.Repeat([]byte{0x42}, keyLen)

		encV, err := callCryptoExtraBuiltin(t, "_crypto_aes_gcm_encrypt", nil,
			&eval.BytesValue{Value: key},
			&eval.BytesValue{Value: nonce},
			&eval.BytesValue{Value: plaintext},
			&eval.BytesValue{Value: aad},
		)
		if err != nil {
			t.Fatalf("encrypt keyLen=%d: %v", keyLen, err)
		}
		ct := cryptoExpectOkBytes(t, encV)
		if len(ct) != len(plaintext)+16 {
			t.Fatalf("keyLen=%d ciphertext len = %d, want %d", keyLen, len(ct), len(plaintext)+16)
		}

		// Deterministic: same inputs produce identical ciphertext.
		encV2, _ := callCryptoExtraBuiltin(t, "_crypto_aes_gcm_encrypt", nil,
			&eval.BytesValue{Value: key},
			&eval.BytesValue{Value: nonce},
			&eval.BytesValue{Value: plaintext},
			&eval.BytesValue{Value: aad},
		)
		if !bytes.Equal(ct, cryptoExpectOkBytes(t, encV2)) {
			t.Fatalf("keyLen=%d encrypt was non-deterministic", keyLen)
		}

		decV, err := callCryptoExtraBuiltin(t, "_crypto_aes_gcm_decrypt", nil,
			&eval.BytesValue{Value: key},
			&eval.BytesValue{Value: nonce},
			&eval.BytesValue{Value: ct},
			&eval.BytesValue{Value: aad},
		)
		if err != nil {
			t.Fatalf("decrypt keyLen=%d: %v", keyLen, err)
		}
		if got := cryptoExpectOkBytes(t, decV); !bytes.Equal(got, plaintext) {
			t.Fatalf("keyLen=%d roundtrip mismatch: got %q, want %q", keyLen, got, plaintext)
		}

		// Tampered ciphertext must fail authentication.
		badCt := append([]byte(nil), ct...)
		badCt[0] ^= 0xff
		badV, _ := callCryptoExtraBuiltin(t, "_crypto_aes_gcm_decrypt", nil,
			&eval.BytesValue{Value: key},
			&eval.BytesValue{Value: nonce},
			&eval.BytesValue{Value: badCt},
			&eval.BytesValue{Value: aad},
		)
		if msg := cryptoExpectErrString(t, badV); msg == "" {
			t.Fatalf("keyLen=%d tampered ciphertext returned empty error", keyLen)
		}

		// Wrong AAD must fail authentication.
		badAadV, _ := callCryptoExtraBuiltin(t, "_crypto_aes_gcm_decrypt", nil,
			&eval.BytesValue{Value: key},
			&eval.BytesValue{Value: nonce},
			&eval.BytesValue{Value: ct},
			&eval.BytesValue{Value: []byte("wrong-aad")},
		)
		cryptoExpectErrString(t, badAadV)
	}

	// Empty plaintext round-trip returns non-nil empty slice.
	key := bytes.Repeat([]byte{0x11}, 32)
	encEmpty, _ := callCryptoExtraBuiltin(t, "_crypto_aes_gcm_encrypt", nil,
		&eval.BytesValue{Value: key},
		&eval.BytesValue{Value: nonce},
		&eval.BytesValue{Value: []byte{}},
		&eval.BytesValue{Value: []byte{}},
	)
	ctEmpty := cryptoExpectOkBytes(t, encEmpty)
	decEmpty, _ := callCryptoExtraBuiltin(t, "_crypto_aes_gcm_decrypt", nil,
		&eval.BytesValue{Value: key},
		&eval.BytesValue{Value: nonce},
		&eval.BytesValue{Value: ctEmpty},
		&eval.BytesValue{Value: []byte{}},
	)
	if pt := cryptoExpectOkBytes(t, decEmpty); len(pt) != 0 {
		t.Fatalf("empty plaintext decrypt len = %d, want 0", len(pt))
	}

	// Invalid key length, nonce length, and short ciphertext return Err.
	cryptoExpectErrString(t, cryptoMustCall(t, "_crypto_aes_gcm_encrypt",
		&eval.BytesValue{Value: make([]byte, 15)},
		&eval.BytesValue{Value: nonce},
		&eval.BytesValue{Value: plaintext},
		&eval.BytesValue{Value: aad}))
	cryptoExpectErrString(t, cryptoMustCall(t, "_crypto_aes_gcm_encrypt",
		&eval.BytesValue{Value: key},
		&eval.BytesValue{Value: make([]byte, 11)},
		&eval.BytesValue{Value: plaintext},
		&eval.BytesValue{Value: aad}))
	cryptoExpectErrString(t, cryptoMustCall(t, "_crypto_aes_gcm_decrypt",
		&eval.BytesValue{Value: key},
		&eval.BytesValue{Value: nonce},
		&eval.BytesValue{Value: make([]byte, 15)},
		&eval.BytesValue{Value: aad}))
}

func cryptoMustCall(t *testing.T, name string, args ...eval.Value) eval.Value {
	t.Helper()
	v, err := callCryptoExtraBuiltin(t, name, nil, args...)
	if err != nil {
		t.Fatalf("%s returned unexpected Go error: %v", name, err)
	}
	return v
}

func TestCryptoExtra_Ed25519(t *testing.T) {
	// RFC 8032 §7.1 TEST 1 (empty message)
	seed := cryptoMustDecodeHex(t, "9d61b19deffd5a60ba844af492ec2cc44449c5697b326919703bac031cae7f60")
	wantPub := cryptoMustDecodeHex(t, "d75a980182b10ab7d54bfed3c964073a0ee172f3daa62325af021a68f707511a")
	wantSig := cryptoMustDecodeHex(t, "e5564300c360ac729086e2cc806e828a84877f1eb8e5d974d873e065224901555fb8821590a33bacc61e39701cf9b46bd25bf5f0595bbe24655141438e7a100b")

	kpV := cryptoMustCall(t, "_crypto_ed25519_from_seed", &eval.BytesValue{Value: seed})
	tv := kpV.(*eval.TaggedValue)
	if tv.CtorName != "Ok" {
		t.Fatalf("ed25519FromSeed failed: %#v", kpV)
	}
	rec := tv.Fields[0].(*eval.RecordValue)
	pub := rec.Fields["publicKey"].(*eval.BytesValue).Value
	priv := rec.Fields["privateKey"].(*eval.BytesValue).Value

	if !bytes.Equal(pub, wantPub) {
		t.Fatalf("pub = %x, want %x", pub, wantPub)
	}
	if len(priv) != ed25519.PrivateKeySize {
		t.Fatalf("priv len = %d, want %d", len(priv), ed25519.PrivateKeySize)
	}

	sig := cryptoExpectOkBytes(t, cryptoMustCall(t, "_crypto_ed25519_sign",
		&eval.BytesValue{Value: priv},
		&eval.BytesValue{Value: []byte{}},
	))
	if !bytes.Equal(sig, wantSig) {
		t.Fatalf("sig = %x, want %x", sig, wantSig)
	}

	okV := cryptoMustCall(t, "_crypto_ed25519_verify",
		&eval.BytesValue{Value: pub},
		&eval.BytesValue{Value: []byte{}},
		&eval.BytesValue{Value: sig},
	)
	if !okV.(*eval.BoolValue).Value {
		t.Fatal("ed25519Verify rejected valid RFC 8032 signature")
	}

	// Wrong message -> false.
	badMsg := cryptoMustCall(t, "_crypto_ed25519_verify",
		&eval.BytesValue{Value: pub},
		&eval.BytesValue{Value: []byte("tampered")},
		&eval.BytesValue{Value: sig},
	)
	if badMsg.(*eval.BoolValue).Value {
		t.Fatal("ed25519Verify accepted tampered message")
	}

	// Malformed key/sig lengths -> false (no panic).
	badLen := cryptoMustCall(t, "_crypto_ed25519_verify",
		&eval.BytesValue{Value: []byte{1, 2, 3}},
		&eval.BytesValue{Value: []byte{}},
		&eval.BytesValue{Value: []byte{4, 5}},
	)
	if badLen.(*eval.BoolValue).Value {
		t.Fatal("ed25519Verify accepted malformed lengths")
	}

	// Invalid seed and private key lengths -> Err.
	cryptoExpectErrString(t, cryptoMustCall(t, "_crypto_ed25519_from_seed", &eval.BytesValue{Value: make([]byte, 31)}))
	cryptoExpectErrString(t, cryptoMustCall(t, "_crypto_ed25519_sign", &eval.BytesValue{Value: make([]byte, 32)}, &eval.BytesValue{Value: []byte("m")}))
}

func TestCryptoExtra_Kdf(t *testing.T) {
	// RFC 5869 Test Case 1 (HKDF-SHA256)
	ikm := bytes.Repeat([]byte{0x0b}, 22)
	salt := cryptoMustDecodeHex(t, "000102030405060708090a0b0c")
	info := cryptoMustDecodeHex(t, "f0f1f2f3f4f5f6f7f8f9")
	wantOKM := cryptoMustDecodeHex(t, "3cb25f25faacd57a90434f64d0362f2a2d2d0a90cf1a5a4c5db02d56ecc4c5bf34007208d5b887185865")

	okm := cryptoExpectOkBytes(t, cryptoMustCall(t, "_crypto_hkdf_sha256",
		&eval.BytesValue{Value: ikm},
		&eval.BytesValue{Value: salt},
		&eval.BytesValue{Value: info},
		&eval.IntValue{Value: 42},
	))
	if !bytes.Equal(okm, wantOKM) {
		t.Fatalf("hkdfSha256 RFC5869-1 = %x, want %x", okm, wantOKM)
	}

	// Length bounds.
	zeroOKM := cryptoExpectOkBytes(t, cryptoMustCall(t, "_crypto_hkdf_sha256",
		&eval.BytesValue{Value: ikm},
		&eval.BytesValue{Value: salt},
		&eval.BytesValue{Value: info},
		&eval.IntValue{Value: 0},
	))
	if len(zeroOKM) != 0 {
		t.Fatalf("hkdfSha256(length=0) len = %d, want 0", len(zeroOKM))
	}
	cryptoExpectErrString(t, cryptoMustCall(t, "_crypto_hkdf_sha256",
		&eval.BytesValue{Value: ikm},
		&eval.BytesValue{Value: salt},
		&eval.BytesValue{Value: info},
		&eval.IntValue{Value: -1},
	))
	cryptoExpectErrString(t, cryptoMustCall(t, "_crypto_hkdf_sha256",
		&eval.BytesValue{Value: ikm},
		&eval.BytesValue{Value: salt},
		&eval.BytesValue{Value: info},
		&eval.IntValue{Value: MaxHKDFSha256Len + 1},
	))

	// RFC 7914 §11 PBKDF2-HMAC-SHA256 vector: password="password", salt="salt", c=1, dkLen=32
	wantPBKDF2 := cryptoMustDecodeHex(t, "120fb6cffcf8b32c43e7225256c4f837a86548c92ccc35480805987cb70be17b")
	dk := cryptoExpectOkBytes(t, cryptoMustCall(t, "_crypto_pbkdf2_sha256",
		&eval.BytesValue{Value: []byte("password")},
		&eval.BytesValue{Value: []byte("salt")},
		&eval.IntValue{Value: 1},
		&eval.IntValue{Value: 32},
	))
	if !bytes.Equal(dk, wantPBKDF2) {
		t.Fatalf("pbkdf2Sha256 = %x, want %x", dk, wantPBKDF2)
	}

	// Bounds validation.
	cryptoExpectErrString(t, cryptoMustCall(t, "_crypto_pbkdf2_sha256",
		&eval.BytesValue{Value: []byte("password")},
		&eval.BytesValue{Value: []byte("salt")},
		&eval.IntValue{Value: 0},
		&eval.IntValue{Value: 32},
	))
	cryptoExpectErrString(t, cryptoMustCall(t, "_crypto_pbkdf2_sha256",
		&eval.BytesValue{Value: []byte("password")},
		&eval.BytesValue{Value: []byte("salt")},
		&eval.IntValue{Value: MaxPBKDF2Iterations + 1},
		&eval.IntValue{Value: 32},
	))
	cryptoExpectErrString(t, cryptoMustCall(t, "_crypto_pbkdf2_sha256",
		&eval.BytesValue{Value: []byte("password")},
		&eval.BytesValue{Value: []byte("salt")},
		&eval.IntValue{Value: 1},
		&eval.IntValue{Value: 0},
	))
	cryptoExpectErrString(t, cryptoMustCall(t, "_crypto_pbkdf2_sha256",
		&eval.BytesValue{Value: []byte("password")},
		&eval.BytesValue{Value: []byte("salt")},
		&eval.IntValue{Value: 1},
		&eval.IntValue{Value: MaxPBKDF2KeyLen + 1},
	))
}

func TestCryptoExtra_RandBytesBuiltin(t *testing.T) {
	// Missing Rand capability fails loudly.
	noCap := effects.NewEffContext([]string{})
	if _, err := callCryptoExtraBuiltin(t, "_rand_bytes", noCap, &eval.IntValue{Value: 16}); err == nil {
		t.Fatal("expected capability error without Rand")
	}

	// With Rand capability in seeded mode without seed -> *SeededModeError.
	seededNoSeed := effects.NewEffContext([]string{})
	seededNoSeed.Grant(effects.NewCapability("Rand"))
	seededNoSeed.PushRandMode("seeded")
	_, err := callCryptoExtraBuiltin(t, "_rand_bytes", seededNoSeed, &eval.IntValue{Value: 16})
	var sme *effects.SeededModeError
	if !errors.As(err, &sme) {
		t.Fatalf("expected *SeededModeError, got %T: %v", err, err)
	}

	// With Rand capability in seeded mode with seed -> deterministic bytes.
	draw := func(seed int64) []byte {
		ctx := effects.NewEffContext([]string{})
		ctx.Grant(effects.NewCapability("Rand"))
		ctx.SetSeededModeSeed(seed)
		ctx.PushRandMode("seeded")
		v, err := callCryptoExtraBuiltin(t, "_rand_bytes", ctx, &eval.IntValue{Value: 32})
		if err != nil {
			t.Fatalf("_rand_bytes seeded: %v", err)
		}
		return cryptoExpectOkBytes(t, v)
	}
	if !bytes.Equal(draw(7), draw(7)) {
		t.Fatal("seeded _rand_bytes not deterministic")
	}

	// Negative length returns Result.Err rather than a Go error.
	ctx := effects.NewEffContext([]string{})
	ctx.Grant(effects.NewCapability("Rand"))
	v, err := callCryptoExtraBuiltin(t, "_rand_bytes", ctx, &eval.IntValue{Value: -5})
	if err != nil {
		t.Fatalf("unexpected Go error for negative n: %v", err)
	}
	cryptoExpectErrString(t, v)

	// Default os mode returns requested number of CSPRNG bytes.
	v, err = callCryptoExtraBuiltin(t, "_rand_bytes", ctx, &eval.IntValue{Value: 32})
	if err != nil {
		t.Fatalf("_rand_bytes os mode: %v", err)
	}
	if got := cryptoExpectOkBytes(t, v); len(got) != 32 {
		t.Fatalf("_rand_bytes(32) len = %d, want 32", len(got))
	}
}
