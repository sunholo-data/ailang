package vm

import (
	"encoding/base64"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/bytecode"
)

func TestVMRSAJWKAdaptedParity(t *testing.T) {
	verifyJWK := findAdaptedBuiltin(t, "__crypto_rsa_verify_jwk")

	// RFC 7515 Appendix A.2.1 / RFC 7517 RSA JWK test vector.
	const (
		rfcN     = "ofgWCuLjybRlzo0tZWJjNiuSfb4p4fAkd_wWJcyQoTbji9k0l8W26mPddxHmfHQp-Vaw-4qPCJrcS2mJPMEzP1Pt0Bm4d4QlL-yRT-SFd2lZS-pCgNMsD1W_YpRPEwOWvG6b32690r2jZ47soMZo9wGzjb_7OMg0LOL-bSf63kpaSHSXndS5z5rexMdbBYUsLA9e-KXBdQOS-UTo7WTBEMa2R2CapHg665xsmtdVMTBQY4uDZlxvb3qCo5ZwKh9kG4LT6_I5IhlJH7aGhyxXFvUK-DWNmoudF8NAco9_h9iaGNj8q2ethFkMLs91kzk2PAcDTW9gb54h4FRWyuXpoQ"
		rfcE     = "AQAB"
		rfcInput = "eyJhbGciOiJSUzI1NiJ9.eyJpc3MiOiJqb2UiLA0KICJleHAiOjEzMDA4MTkzODAsDQogImh0dHA6Ly9leGFtcGxlLmNvbS9pc19yb290Ijp0cnVlfQ"
		rfcSig   = "cC4hiUPoj9Eetdgtv3hF80EGrhuB__dzERat0XF9g2VtQgr9PJbu3XOiZj5RZmh7AAuHIm4Bh-0Qc_lF5YKt_O8W2Fp5jujGbds9uJdbF9CUAr7t1dnZcAcQjbKBYNX4BAynRFdiuB--f_nZLgrnbyTyWzO75vRK5h6xBArLIARNPvkSjtQBMHlb1L07Qe7K0GarZRmB_eSN9383LcOLn6_dO--xi12jzDwusC-eOkHWEsqtFZESc6BfI7noOPqvhJ1phCnvWh6IeYI2w9QOYEUipUTI8np6LbgGY9Fs98rqVt5AXLIhWkWywlVmtVrBp0igcN_IoypGlUPQGe77Rw"
	)

	sigBytes, err := base64.RawURLEncoding.DecodeString(rfcSig)
	if err != nil {
		t.Fatalf("decode RFC sig: %v", err)
	}

	// Valid signature -> Ok(true) (Result Ok = tag 0, Err = tag 1).
	res, err := verifyJWK([]bytecode.Value{
		bytecode.NewBytes(&bytecode.BytesObj{B: []byte(rfcInput)}),
		bytecode.NewBytes(&bytecode.BytesObj{B: sigBytes}),
		bytecode.NewString(rfcN),
		bytecode.NewString(rfcE),
	})
	if err != nil {
		t.Fatalf("__crypto_rsa_verify_jwk failed: %v", err)
	}
	adt := res.AsADT()
	if adt.Tag != 0 || !adt.Fields[0].Bool {
		t.Fatalf("expected Ok(true), got tag=%d fields=%v", adt.Tag, adt.Fields)
	}

	// Tampered signature -> Ok(false).
	badSig := append([]byte(nil), sigBytes...)
	badSig[0] ^= 0xff
	resBad, err := verifyJWK([]bytecode.Value{
		bytecode.NewBytes(&bytecode.BytesObj{B: []byte(rfcInput)}),
		bytecode.NewBytes(&bytecode.BytesObj{B: badSig}),
		bytecode.NewString(rfcN),
		bytecode.NewString(rfcE),
	})
	if err != nil {
		t.Fatalf("__crypto_rsa_verify_jwk bad sig failed: %v", err)
	}
	adtBad := resBad.AsADT()
	if adtBad.Tag != 0 || adtBad.Fields[0].Bool {
		t.Fatalf("expected Ok(false), got tag=%d fields=%v", adtBad.Tag, adtBad.Fields)
	}

	// Invalid key -> Err(...).
	resErr, err := verifyJWK([]bytecode.Value{
		bytecode.NewBytes(&bytecode.BytesObj{B: []byte(rfcInput)}),
		bytecode.NewBytes(&bytecode.BytesObj{B: sigBytes}),
		bytecode.NewString("AQAB"),
		bytecode.NewString(rfcE),
	})
	if err != nil {
		t.Fatalf("__crypto_rsa_verify_jwk invalid key failed: %v", err)
	}
	adtErr := resErr.AsADT()
	if adtErr.Tag != 1 || !strings.Contains(adtErr.Fields[0].AsString(), "below minimum 2048") {
		t.Fatalf("expected Err containing 'below minimum 2048', got tag=%d fields=%v", adtErr.Tag, adtErr.Fields)
	}
}
