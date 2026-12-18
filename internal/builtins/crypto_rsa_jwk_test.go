package builtins

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"math/big"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/eval"
)

// RFC 7515 Appendix A.2.1 / RFC 7517 2048-bit RSA JWK and RS256 JWS test vector.
const (
	rfc7517N = "ofgWCuLjybRlzo0tZWJjNiuSfb4p4fAkd_wWJcyQoTbji9k0l8W26mPddxHmfHQp-Vaw-4qPCJrcS2mJPMEzP1Pt0Bm4d4QlL-yRT-SFd2lZS-pCgNMsD1W_YpRPEwOWvG6b32690r2jZ47soMZo9wGzjb_7OMg0LOL-bSf63kpaSHSXndS5z5rexMdbBYUsLA9e-KXBdQOS-UTo7WTBEMa2R2CapHg665xsmtdVMTBQY4uDZlxvb3qCo5ZwKh9kG4LT6_I5IhlJH7aGhyxXFvUK-DWNmoudF8NAco9_h9iaGNj8q2ethFkMLs91kzk2PAcDTW9gb54h4FRWyuXpoQ"
	rfc7517E = "AQAB"
	// RFC 7515 Appendix A.2.1 signing input: base64url(header) + "." + base64url(payload)
	rfc7515SigningInput = "eyJhbGciOiJSUzI1NiJ9.eyJpc3MiOiJqb2UiLA0KICJleHAiOjEzMDA4MTkzODAsDQogImh0dHA6Ly9leGFtcGxlLmNvbS9pc19yb290Ijp0cnVlfQ"
	rfc7515Signature    = "cC4hiUPoj9Eetdgtv3hF80EGrhuB__dzERat0XF9g2VtQgr9PJbu3XOiZj5RZmh7AAuHIm4Bh-0Qc_lF5YKt_O8W2Fp5jujGbds9uJdbF9CUAr7t1dnZcAcQjbKBYNX4BAynRFdiuB--f_nZLgrnbyTyWzO75vRK5h6xBArLIARNPvkSjtQBMHlb1L07Qe7K0GarZRmB_eSN9383LcOLn6_dO--xi12jzDwusC-eOkHWEsqtFZESc6BfI7noOPqvhJ1phCnvWh6IeYI2w9QOYEUipUTI8np6LbgGY9Fs98rqVt5AXLIhWkWywlVmtVrBp0igcN_IoypGlUPQGe77Rw"
)

func rsaPublicKeyToJWK(pub *rsa.PublicKey) (string, string) {
	nB64 := base64.RawURLEncoding.EncodeToString(pub.N.Bytes())
	eBytes := big.NewInt(int64(pub.E)).Bytes()
	eB64 := base64.RawURLEncoding.EncodeToString(eBytes)
	return nB64, eB64
}

func TestRSAVerifyJWK_RFC7517Vector(t *testing.T) {
	sigBytes, err := base64.RawURLEncoding.DecodeString(rfc7515Signature)
	if err != nil {
		t.Fatalf("decode RFC signature: %v", err)
	}

	res, err := rsaVerifyJWKImpl(nil, []eval.Value{
		&eval.BytesValue{Value: []byte(rfc7515SigningInput)},
		&eval.BytesValue{Value: sigBytes},
		&eval.StringValue{Value: rfc7517N},
		&eval.StringValue{Value: rfc7517E},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	tv := res.(*eval.TaggedValue)
	if tv.CtorName != "Ok" {
		t.Fatalf("expected Ok(true), got %s(%v)", tv.CtorName, tv.Fields)
	}
	if !tv.Fields[0].(*eval.BoolValue).Value {
		t.Fatal("expected Ok(true) for RFC 7517/7515 RS256 vector")
	}

	// Tamper with a byte of the signing input -> Ok(false).
	tamperedMsg := []byte(rfc7515SigningInput)
	tamperedMsg[len(tamperedMsg)-1] ^= 0x01
	res2, err := rsaVerifyJWKImpl(nil, []eval.Value{
		&eval.BytesValue{Value: tamperedMsg},
		&eval.BytesValue{Value: sigBytes},
		&eval.StringValue{Value: rfc7517N},
		&eval.StringValue{Value: rfc7517E},
	})
	if err != nil {
		t.Fatalf("unexpected error on tampered message: %v", err)
	}
	tv2 := res2.(*eval.TaggedValue)
	if tv2.CtorName != "Ok" || tv2.Fields[0].(*eval.BoolValue).Value {
		t.Fatalf("expected Ok(false) for tampered message, got %s(%v)", tv2.CtorName, tv2.Fields)
	}
}

func TestRSAVerifyJWK_GeneratedKey(t *testing.T) {
	key, _ := testRSAKeyPair(t)
	nB64, eB64 := rsaPublicKeyToJWK(&key.PublicKey)
	msg := []byte("header.payload")
	sig := signMessage(t, key, msg)

	res, err := rsaVerifyJWKImpl(nil, []eval.Value{
		&eval.BytesValue{Value: msg},
		&eval.BytesValue{Value: sig},
		&eval.StringValue{Value: nB64},
		&eval.StringValue{Value: eB64},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	tv := res.(*eval.TaggedValue)
	if tv.CtorName != "Ok" || !tv.Fields[0].(*eval.BoolValue).Value {
		t.Fatalf("expected Ok(true), got %s(%v)", tv.CtorName, tv.Fields)
	}

	// Wrong key -> Ok(false).
	otherKey, _ := testRSAKeyPair(t)
	otherN, otherE := rsaPublicKeyToJWK(&otherKey.PublicKey)
	resWrong, err := rsaVerifyJWKImpl(nil, []eval.Value{
		&eval.BytesValue{Value: msg},
		&eval.BytesValue{Value: sig},
		&eval.StringValue{Value: otherN},
		&eval.StringValue{Value: otherE},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	tvWrong := resWrong.(*eval.TaggedValue)
	if tvWrong.CtorName != "Ok" || tvWrong.Fields[0].(*eval.BoolValue).Value {
		t.Fatalf("expected Ok(false) for wrong key, got %s(%v)", tvWrong.CtorName, tvWrong.Fields)
	}
}

func TestRSAVerifyJWK_ValidationErrors(t *testing.T) {
	smallKey, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		t.Fatalf("generate 1024-bit RSA key: %v", err)
	}
	smallN, smallE := rsaPublicKeyToJWK(&smallKey.PublicKey)

	// Construct a 2048-bit even modulus.
	evenMod := new(big.Int).Lsh(big.NewInt(1), 2047)
	evenNB64 := base64.RawURLEncoding.EncodeToString(evenMod.Bytes())

	// Exponent > MaxInt32 (2^31 + 1).
	hugeE := base64.RawURLEncoding.EncodeToString(big.NewInt(1<<31 + 1).Bytes())

	cases := []struct {
		name    string
		n       string
		e       string
		wantSub string
	}{
		{"empty_n", "", rfc7517E, "empty"},
		{"invalid_b64_n", "!!!not-base64!!!", rfc7517E, "invalid base64url"},
		{"padded_n", rfc7517N + "=", rfc7517E, "invalid base64url"},
		{"zero_n", base64.RawURLEncoding.EncodeToString([]byte{0, 0, 0}), rfc7517E, "must be positive"},
		{"small_1024bit_n", smallN, smallE, "below minimum 2048"},
		{"even_n", evenNB64, rfc7517E, "must be odd"},
		{"empty_e", rfc7517N, "", "empty"},
		{"invalid_b64_e", rfc7517N, "AQAB==", "invalid base64url"},
		{"zero_e", rfc7517N, base64.RawURLEncoding.EncodeToString([]byte{0}), "must be >= 3"},
		{"one_e", rfc7517N, base64.RawURLEncoding.EncodeToString([]byte{1}), "must be >= 3"},
		{"two_e", rfc7517N, base64.RawURLEncoding.EncodeToString([]byte{2}), "must be >= 3"},
		{"even_e", rfc7517N, base64.RawURLEncoding.EncodeToString([]byte{4}), "must be odd"},
		{"huge_e", rfc7517N, hugeE, "exceeds maximum"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res, err := rsaVerifyJWKImpl(nil, []eval.Value{
				&eval.BytesValue{Value: []byte("msg")},
				&eval.BytesValue{Value: []byte("sig")},
				&eval.StringValue{Value: tc.n},
				&eval.StringValue{Value: tc.e},
			})
			if err != nil {
				t.Fatalf("unexpected Go error: %v", err)
			}
			tv := res.(*eval.TaggedValue)
			if tv.CtorName != "Err" {
				t.Fatalf("expected Err, got %s(%v)", tv.CtorName, tv.Fields)
			}
			errMsg := tv.Fields[0].(*eval.StringValue).Value
			if !strings.Contains(errMsg, tc.wantSub) {
				t.Errorf("Err(%q) does not contain %q", errMsg, tc.wantSub)
			}
		})
	}
}
