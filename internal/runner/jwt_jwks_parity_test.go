package runner

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"testing"
)

func signTestJWT(t *testing.T, key *rsa.PrivateKey, header, payload map[string]any) string {
	t.Helper()
	hBytes, err := json.Marshal(header)
	if err != nil {
		t.Fatalf("marshal header: %v", err)
	}
	pBytes, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	hB64 := base64.RawURLEncoding.EncodeToString(hBytes)
	pB64 := base64.RawURLEncoding.EncodeToString(pBytes)
	signingInput := hB64 + "." + pB64
	digest := sha256.Sum256([]byte(signingInput))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		t.Fatalf("sign JWT: %v", err)
	}
	return signingInput + "." + base64.RawURLEncoding.EncodeToString(sig)
}

func makeRSAJWK(kid, alg, use string, pub *rsa.PublicKey) map[string]any {
	jwk := map[string]any{
		"kty": "RSA",
		"n":   base64.RawURLEncoding.EncodeToString(pub.N.Bytes()),
		"e":   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(pub.E)).Bytes()),
	}
	if kid != "" {
		jwk["kid"] = kid
	}
	if alg != "" {
		jwk["alg"] = alg
	}
	if use != "" {
		jwk["use"] = use
	}
	return jwk
}

func TestJWTVerifyWithJWKS_RFC7517VectorParity(t *testing.T) {
	t.Chdir(t.TempDir())
	// RFC 7515 Appendix A.2.1 / RFC 7517 RSA JWK + RS256 JWS (no kid in header, single key in JWKS).
	const (
		rfcN   = "ofgWCuLjybRlzo0tZWJjNiuSfb4p4fAkd_wWJcyQoTbji9k0l8W26mPddxHmfHQp-Vaw-4qPCJrcS2mJPMEzP1Pt0Bm4d4QlL-yRT-SFd2lZS-pCgNMsD1W_YpRPEwOWvG6b32690r2jZ47soMZo9wGzjb_7OMg0LOL-bSf63kpaSHSXndS5z5rexMdbBYUsLA9e-KXBdQOS-UTo7WTBEMa2R2CapHg665xsmtdVMTBQY4uDZlxvb3qCo5ZwKh9kG4LT6_I5IhlJH7aGhyxXFvUK-DWNmoudF8NAco9_h9iaGNj8q2ethFkMLs91kzk2PAcDTW9gb54h4FRWyuXpoQ"
		rfcE   = "AQAB"
		rfcJWT = "eyJhbGciOiJSUzI1NiJ9.eyJpc3MiOiJqb2UiLA0KICJleHAiOjEzMDA4MTkzODAsDQogImh0dHA6Ly9leGFtcGxlLmNvbS9pc19yb290Ijp0cnVlfQ.cC4hiUPoj9Eetdgtv3hF80EGrhuB__dzERat0XF9g2VtQgr9PJbu3XOiZj5RZmh7AAuHIm4Bh-0Qc_lF5YKt_O8W2Fp5jujGbds9uJdbF9CUAr7t1dnZcAcQjbKBYNX4BAynRFdiuB--f_nZLgrnbyTyWzO75vRK5h6xBArLIARNPvkSjtQBMHlb1L07Qe7K0GarZRmB_eSN9383LcOLn6_dO--xi12jzDwusC-eOkHWEsqtFZESc6BfI7noOPqvhJ1phCnvWh6IeYI2w9QOYEUipUTI8np6LbgGY9Fs98rqVt5AXLIhWkWywlVmtVrBp0igcN_IoypGlUPQGe77Rw"
	)

	argsObj := map[string]any{
		"token": rfcJWT,
		"jwks": map[string]any{
			"keys": []any{
				map[string]any{
					"kty": "RSA",
					"kid": "2011-04-29",
					"alg": "RS256",
					"n":   rfcN,
					"e":   rfcE,
				},
			},
		},
	}
	argsJSON, err := json.Marshal(argsObj)
	if err != nil {
		t.Fatalf("marshal args: %v", err)
	}

	source := `module jwt_jwks_rfc7517
import std/io (println)
import std/json (Json, getString)
import std/jwt (verifyWithJWKS)
import std/result (Ok, Err)
import std/option (Some, None)

export func main(req: { token: string, jwks: Json }) -> () ! {IO} {
  match verifyWithJWKS(req.token, req.jwks) {
    Ok(claims) => match getString(claims, "iss") {
      Some(iss) => println("OK:${iss}"),
      None => println("MISSING_ISS")
    },
    Err(e) => println("ERR:${e}")
  }
}
`
	const want = "OK:joe\n"
	for _, engine := range allEngines {
		t.Run(engine, func(t *testing.T) {
			if got := runOnEngineWithArgs(t, "jwt_jwks_rfc7517.ail", source, string(argsJSON), engine); got != want {
				t.Fatalf("%s stdout = %q, want %q", engine, got, want)
			}
		})
	}
}

func TestJWTVerifyWithJWKS_CasesParity(t *testing.T) {
	t.Chdir(t.TempDir())
	key1, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate key1: %v", err)
	}
	key2, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate key2: %v", err)
	}

	validTok := signTestJWT(t, key1,
		map[string]any{"alg": "RS256", "typ": "JWT", "kid": "k1"},
		map[string]any{"sub": "user-42", "iss": "https://auth.example"},
	)

	// Tampered payload: swap payload segment with a different base64url JSON payload.
	tamperedPayload := base64.RawURLEncoding.EncodeToString([]byte(`{"sub":"admin","iss":"https://auth.example"}`))
	validParts := split3(t, validTok)
	tamperedTok := validParts[0] + "." + tamperedPayload + "." + validParts[2]

	wrongKidTok := signTestJWT(t, key1,
		map[string]any{"alg": "RS256", "kid": "does-not-exist"},
		map[string]any{"sub": "user-42"},
	)
	ecKidTok := signTestJWT(t, key1,
		map[string]any{"alg": "RS256", "kid": "ec-key"},
		map[string]any{"sub": "user-42"},
	)
	wrongAlgKeyTok := signTestJWT(t, key1,
		map[string]any{"alg": "RS256", "kid": "k-rs384"},
		map[string]any{"sub": "user-42"},
	)
	wrongUseKeyTok := signTestJWT(t, key1,
		map[string]any{"alg": "RS256", "kid": "k-enc"},
		map[string]any{"sub": "user-42"},
	)
	noKidTok := signTestJWT(t, key1,
		map[string]any{"alg": "RS256"},
		map[string]any{"sub": "user-42"},
	)

	jwks := map[string]any{
		"keys": []any{
			makeRSAJWK("k1", "RS256", "sig", &key1.PublicKey),
			makeRSAJWK("k2", "RS256", "sig", &key2.PublicKey),
			map[string]any{"kty": "EC", "kid": "ec-key", "crv": "P-256", "x": "abc", "y": "def"},
			makeRSAJWK("k-rs384", "RS384", "sig", &key1.PublicKey),
			makeRSAJWK("k-enc", "RS256", "enc", &key1.PublicKey),
		},
	}

	source := `module jwt_jwks_cases
import std/io (println)
import std/json (Json, getString)
import std/jwt (verifyWithJWKS)
import std/result (Ok, Err)
import std/option (Some, None)

export func main(req: { token: string, jwks: Json }) -> () ! {IO} {
  match verifyWithJWKS(req.token, req.jwks) {
    Ok(claims) => match getString(claims, "sub") {
      Some(sub) => println("OK:${sub}"),
      None => println("OK:no-sub")
    },
    Err(e) => println("ERR:${e}")
  }
}
`

	cases := []struct {
		name  string
		token string
		want  string
	}{
		{"valid_signature", validTok, "OK:user-42\n"},
		{"tampered_payload", tamperedTok, "ERR:invalid signature\n"},
		{"wrong_kid", wrongKidTok, "ERR:unknown kid: does-not-exist\n"},
		{"non_rsa_kty", ecKidTok, "ERR:unsupported JWK key type: EC (expected RSA)\n"},
		{"wrong_jwk_alg", wrongAlgKeyTok, "ERR:unsupported JWK alg: RS384 (expected RS256)\n"},
		{"wrong_jwk_use", wrongUseKeyTok, "ERR:unsupported JWK use: enc (expected sig)\n"},
		{"missing_kid_multi_jwks", noKidTok, "ERR:missing 'kid' in JWT header (JWKS has multiple keys)\n"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			argsJSON, err := json.Marshal(map[string]any{
				"token": tc.token,
				"jwks":  jwks,
			})
			if err != nil {
				t.Fatalf("marshal args: %v", err)
			}
			for _, engine := range allEngines {
				t.Run(engine, func(t *testing.T) {
					if got := runOnEngineWithArgs(t, "jwt_jwks_cases.ail", source, string(argsJSON), engine); got != tc.want {
						t.Fatalf("%s stdout = %q, want %q", engine, got, tc.want)
					}
				})
			}
		})
	}
}

func split3(t *testing.T, tok string) [3]string {
	t.Helper()
	var parts [3]string
	idx := 0
	start := 0
	for i := 0; i < len(tok); i++ {
		if tok[i] == '.' {
			parts[idx] = tok[start:i]
			idx++
			start = i + 1
		}
	}
	parts[idx] = tok[start:]
	if idx != 2 {
		t.Fatalf("expected 3 JWT segments, got %d", idx+1)
	}
	return parts
}
