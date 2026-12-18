package builtins

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"testing"

	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
)

func TestCryptoSha256Hex(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"hello", "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824"},
		{"", "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"},
		{"abc", "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"},
		{"The quick brown fox jumps over the lazy dog", "d7a8fbb307d7809469ca9abcb0082e4f8d5651e46d3cdb762d02d0bf37c9e592"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result, err := sha256HexImpl(nil, []eval.Value{
				&eval.StringValue{Value: tt.input},
			})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			got := result.(*eval.StringValue).Value
			if got != tt.expected {
				t.Errorf("sha256Hex(%q) = %q, want %q", tt.input, got, tt.expected)
			}
		})
	}
}

func TestCryptoSha256Bytes(t *testing.T) {
	input := []byte("hello")
	expected := sha256.Sum256(input)
	expectedHex := hex.EncodeToString(expected[:])

	result, err := sha256BytesImpl(nil, []eval.Value{
		&eval.BytesValue{Value: input},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	got := result.(*eval.StringValue).Value
	if got != expectedHex {
		t.Errorf("sha256Bytes(hello) = %q, want %q", got, expectedHex)
	}
}

func TestCryptoHmacSha256(t *testing.T) {
	tests := []struct {
		message string
		key     string
	}{
		{"message", "secret"},
		{"", "key"},
		{"data", ""},
		{"The quick brown fox jumps over the lazy dog", "key"},
	}

	for _, tt := range tests {
		t.Run(tt.message+"_"+tt.key, func(t *testing.T) {
			// Compute expected HMAC using Go stdlib directly
			mac := hmac.New(sha256.New, []byte(tt.key))
			mac.Write([]byte(tt.message))
			expected := hex.EncodeToString(mac.Sum(nil))

			result, err := hmacSha256Impl(nil, []eval.Value{
				&eval.StringValue{Value: tt.message},
				&eval.StringValue{Value: tt.key},
			})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			got := result.(*eval.StringValue).Value
			if got != expected {
				t.Errorf("hmacSha256(%q, %q) = %q, want %q", tt.message, tt.key, got, expected)
			}
		})
	}
}

func TestCryptoConstantTimeEqual(t *testing.T) {
	tests := []struct {
		a, b     string
		expected bool
	}{
		{"abc", "abc", true},
		{"abc", "def", false},
		{"", "", true},
		{"a", "", false},
		{"", "a", false},
		{"hello world", "hello world", true},
		{"hello world", "hello worlD", false},
	}

	for _, tt := range tests {
		t.Run(tt.a+"_vs_"+tt.b, func(t *testing.T) {
			result, err := constantTimeEqualImpl(nil, []eval.Value{
				&eval.StringValue{Value: tt.a},
				&eval.StringValue{Value: tt.b},
			})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			got := result.(*eval.BoolValue).Value
			if got != tt.expected {
				t.Errorf("constantTimeEqual(%q, %q) = %v, want %v", tt.a, tt.b, got, tt.expected)
			}
		})
	}
}

func TestCryptoSha256Deterministic(t *testing.T) {
	// Run 20 times to catch any nondeterminism (per milestone checklist)
	for i := 0; i < 20; i++ {
		result, err := sha256HexImpl(nil, []eval.Value{
			&eval.StringValue{Value: "determinism test"},
		})
		if err != nil {
			t.Fatalf("run %d: unexpected error: %v", i, err)
		}
		got := result.(*eval.StringValue).Value
		expected := "ae08fdbbe31ef075d8d2452dae93cac75efdd967b87b7f73574d918d393f8f45"
		if got != expected {
			t.Errorf("run %d: sha256Hex('determinism test') = %q, want %q", i, got, expected)
		}
	}
}

// Verify nil EffContext is fine for pure builtins (no capability check)
func TestCryptoPureNoEffectContext(t *testing.T) {
	var nilCtx *effects.EffContext

	_, err := sha256HexImpl(nilCtx, []eval.Value{&eval.StringValue{Value: "test"}})
	if err != nil {
		t.Errorf("sha256Hex should work with nil EffContext: %v", err)
	}

	_, err = hmacSha256Impl(nilCtx, []eval.Value{
		&eval.StringValue{Value: "msg"},
		&eval.StringValue{Value: "key"},
	})
	if err != nil {
		t.Errorf("hmacSha256 should work with nil EffContext: %v", err)
	}

	_, err = constantTimeEqualImpl(nilCtx, []eval.Value{
		&eval.StringValue{Value: "a"},
		&eval.StringValue{Value: "b"},
	})
	if err != nil {
		t.Errorf("constantTimeEqual should work with nil EffContext: %v", err)
	}

	_, err = sha256RawImpl(nilCtx, []eval.Value{&eval.BytesValue{Value: []byte("test")}})
	if err != nil {
		t.Errorf("sha256Raw should work with nil EffContext: %v", err)
	}

	_, err = hmacSha256BytesImpl(nilCtx, []eval.Value{
		&eval.BytesValue{Value: []byte("msg")},
		&eval.BytesValue{Value: []byte("key")},
	})
	if err != nil {
		t.Errorf("hmacSha256Bytes should work with nil EffContext: %v", err)
	}
}

func TestCryptoSha256Raw(t *testing.T) {
	tests := []struct {
		name  string
		input []byte
		hex   string
	}{
		{"hello", []byte("hello"), "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824"},
		{"empty", []byte{}, "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"},
		{"abc", []byte("abc"), "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"},
		{"binary", []byte{0x00, 0x80, 0xfe, 0xff}, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			expected := sha256.Sum256(tt.input)
			if tt.hex != "" && hex.EncodeToString(expected[:]) != tt.hex {
				t.Fatalf("vector mismatch for %s", tt.name)
			}

			result, err := sha256RawImpl(nil, []eval.Value{&eval.BytesValue{Value: tt.input}})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			got := result.(*eval.BytesValue).Value
			if len(got) != 32 {
				t.Fatalf("len(sha256Raw) = %d, want 32", len(got))
			}
			if !bytes.Equal(got, expected[:]) {
				t.Errorf("sha256Raw(%x) = %x, want %x", tt.input, got, expected[:])
			}
		})
	}

	if _, err := sha256RawImpl(nil, []eval.Value{&eval.StringValue{Value: "not bytes"}}); err == nil {
		t.Fatal("expected error for non-Bytes argument")
	}
}

func TestCryptoHmacSha256Bytes_RFC4231(t *testing.T) {
	mustHex := func(s string) []byte {
		b, err := hex.DecodeString(s)
		if err != nil {
			t.Fatalf("bad hex %q: %v", s, err)
		}
		return b
	}

	// RFC 4231 Section 4.2-4.5 Test Cases 1-4.
	// Note AILANG parameter order is (message, key) to match std/crypto.hmacSha256.
	cases := []struct {
		name    string
		key     []byte
		message []byte
		wantHex string
	}{
		{
			name:    "RFC4231 Case 1",
			key:     bytes.Repeat([]byte{0x0b}, 20),
			message: []byte("Hi There"),
			wantHex: "b0344c61d8db38535ca8afceaf0bf12b881dc200c9833da726e9376c2e32cff7",
		},
		{
			name:    "RFC4231 Case 2",
			key:     []byte("Jefe"),
			message: []byte("what do ya want for nothing?"),
			wantHex: "5bdcc146bf60754e6a042426089575c75a003f089d2739839dec58b964ec3843",
		},
		{
			name:    "RFC4231 Case 3 (binary >= 0x80)",
			key:     bytes.Repeat([]byte{0xaa}, 20),
			message: bytes.Repeat([]byte{0xdd}, 50),
			wantHex: "773ea91e36800e46854db8ebd09181a72959098b3ef8c122d9635514ced565fe",
		},
		{
			name:    "RFC4231 Case 4",
			key:     mustHex("0102030405060708090a0b0c0d0e0f10111213141516171819"),
			message: bytes.Repeat([]byte{0xcd}, 50),
			wantHex: "82558a389a443c0ea4cc819899f2083a85f0faa3e578f8077a2e3ff46729665b",
		},
		{
			name:    "null-byte binary key",
			key:     []byte{0x00, 0x01, 0x80, 0xff, 0x00},
			message: []byte{0x00, 0xff, 0xfe},
			wantHex: "",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result, err := hmacSha256BytesImpl(nil, []eval.Value{
				&eval.BytesValue{Value: tc.message},
				&eval.BytesValue{Value: tc.key},
			})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			got := result.(*eval.BytesValue).Value
			if len(got) != 32 {
				t.Fatalf("len(hmacSha256Bytes) = %d, want 32", len(got))
			}

			mac := hmac.New(sha256.New, tc.key)
			mac.Write(tc.message)
			want := mac.Sum(nil)
			if !bytes.Equal(got, want) {
				t.Errorf("got %x, want %x", got, want)
			}
			if tc.wantHex != "" && hex.EncodeToString(got) != tc.wantHex {
				t.Errorf("hex got %s, want %s", hex.EncodeToString(got), tc.wantHex)
			}
		})
	}

	if _, err := hmacSha256BytesImpl(nil, []eval.Value{&eval.StringValue{Value: "msg"}, &eval.BytesValue{Value: []byte("k")}}); err == nil {
		t.Fatal("expected error for non-Bytes message")
	}
	if _, err := hmacSha256BytesImpl(nil, []eval.Value{&eval.BytesValue{Value: []byte("msg")}, &eval.StringValue{Value: "k"}}); err == nil {
		t.Fatal("expected error for non-Bytes key")
	}
}

func TestCryptoHmacSha256Bytes_AWSSigV4(t *testing.T) {
	// Official AWS Signature Version 4 key derivation test vector:
	// https://docs.aws.amazon.com/general/latest/gr/signature-v4-examples.html
	// Secret: "wJalrXUtnFEMI/K7MDENG+bPxRfiCYEXAMPLEKEY", Date: "20150830",
	// Region: "us-east-1", Service: "iam", Terminal: "aws4_request".
	step := func(msg string, key []byte) []byte {
		res, err := hmacSha256BytesImpl(nil, []eval.Value{
			&eval.BytesValue{Value: []byte(msg)},
			&eval.BytesValue{Value: key},
		})
		if err != nil {
			t.Fatalf("hmacSha256Bytes(%q, ...) failed: %v", msg, err)
		}
		return res.(*eval.BytesValue).Value
	}

	kDate := step("20150830", []byte("AWS4wJalrXUtnFEMI/K7MDENG+bPxRfiCYEXAMPLEKEY"))
	kRegion := step("us-east-1", kDate)
	kService := step("iam", kRegion)
	kSigning := step("aws4_request", kService)

	hexVal, err := bytesToHexImpl(nil, []eval.Value{&eval.BytesValue{Value: kSigning}})
	if err != nil {
		t.Fatalf("bytesToHex failed: %v", err)
	}
	const wantKSigningHex = "c4afb1cc5771d871763a393e44b703571b55cc28424d1a5e86da6ed3c154a4b9"
	if got := hexVal.(*eval.StringValue).Value; got != wantKSigningHex {
		t.Errorf("AWS SigV4 kSigning = %s, want %s", got, wantKSigningHex)
	}
}
