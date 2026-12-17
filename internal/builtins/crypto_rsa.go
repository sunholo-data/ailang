package builtins

import (
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"fmt"
	"math"
	"math/big"

	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/types"
)

func init() {
	registerRSAVerifyPKCS1v15()
	registerRSAVerifyJWK()
}

// registerRSAVerifyPKCS1v15 registers _crypto_rsa_verify_pkcs1v15:
// (bytes, bytes, string) -> Result[bool, string]
//
// Verifies an RSA PKCS#1 v1.5 signature with SHA-256.
// Args: message (bytes), signature (bytes), publicKeyPEM (string)
// The PEM can be:
//   - PKCS#8 public key ("BEGIN PUBLIC KEY")
//   - PKCS#1 public key ("BEGIN RSA PUBLIC KEY")
//   - X.509 certificate ("BEGIN CERTIFICATE") — extracts RSA public key
//
// Returns Ok(true) if valid, Ok(false) if invalid sig, Err(msg) if key parsing fails.
func registerRSAVerifyPKCS1v15() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/crypto",
		Name:    "_crypto_rsa_verify_pkcs1v15",
		NumArgs: 3,
		IsPure:  true,
		Effect:  "",
		Type:    makeRSAVerifyType,
		Impl:    rsaVerifyImpl,
		Metadata: &BuiltinMetadata{
			Description: "RSA PKCS#1 v1.5 signature verification with SHA-256",
			LongDesc:    "Verifies that the given signature is a valid RSA-SHA256 signature of the message using the provided PEM-encoded public key or X.509 certificate. Returns Ok(true) for valid signatures, Ok(false) for invalid signatures, and Err(message) for key parsing failures.",
			Params: []ParamDoc{
				{Name: "message", Description: "The original message bytes that were signed"},
				{Name: "signature", Description: "The RSA signature bytes to verify"},
				{Name: "publicKeyPEM", Description: "PEM-encoded RSA public key or X.509 certificate"},
			},
			Returns: "Result[bool, string]: Ok(true) if valid, Ok(false) if invalid, Err if key error",
			Examples: []Example{
				{Code: `_crypto_rsa_verify_pkcs1v15(msg, sig, pem)`, Description: "Verify RSA-SHA256 signature"},
			},
			Since:     "v0.9.5",
			Stability: StabilityStable,
			Tags:      []string{"crypto", "rsa", "signature", "verification", "jwt", "security"},
			Category:  "crypto",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _crypto_rsa_verify_pkcs1v15: %v", err))
	}
}

func makeRSAVerifyType() types.Type {
	T := types.NewBuilder()
	return T.Func(T.Bytes(), T.Bytes(), T.String()).
		Returns(T.App("Result", T.Bool(), T.String())).Build()
}

func rsaVerifyImpl(_ *effects.EffContext, args []eval.Value) (eval.Value, error) {
	msgVal, ok := args[0].(*eval.BytesValue)
	if !ok {
		return nil, fmt.Errorf("_crypto_rsa_verify_pkcs1v15: expected Bytes for message, got %T", args[0])
	}
	sigVal, ok := args[1].(*eval.BytesValue)
	if !ok {
		return nil, fmt.Errorf("_crypto_rsa_verify_pkcs1v15: expected Bytes for signature, got %T", args[1])
	}
	pemVal, ok := args[2].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("_crypto_rsa_verify_pkcs1v15: expected String for publicKeyPEM, got %T", args[2])
	}

	pubKey, err := parseRSAPublicKey(pemVal.Value)
	if err != nil {
		return rsaWrapErr(err.Error()), nil
	}

	hashed := sha256.Sum256(msgVal.Value)
	err = rsa.VerifyPKCS1v15(pubKey, crypto.SHA256, hashed[:], sigVal.Value)
	if err != nil {
		// Invalid signature is a normal outcome, not an error
		return rsaWrapOk(false), nil
	}
	return rsaWrapOk(true), nil
}

// parseRSAPublicKey extracts an RSA public key from a PEM string.
// Supports CERTIFICATE, PUBLIC KEY (PKCS#8), and RSA PUBLIC KEY (PKCS#1).
func parseRSAPublicKey(pemStr string) (*rsa.PublicKey, error) {
	block, _ := pem.Decode([]byte(pemStr))
	if block == nil {
		return nil, fmt.Errorf("invalid PEM: no PEM block found")
	}

	switch block.Type {
	case "CERTIFICATE":
		cert, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			return nil, fmt.Errorf("invalid certificate: %v", err)
		}
		rsaKey, ok := cert.PublicKey.(*rsa.PublicKey)
		if !ok {
			return nil, fmt.Errorf("certificate does not contain RSA public key")
		}
		return rsaKey, nil

	case "PUBLIC KEY":
		parsed, err := x509.ParsePKIXPublicKey(block.Bytes)
		if err != nil {
			return nil, fmt.Errorf("invalid public key: %v", err)
		}
		rsaKey, ok := parsed.(*rsa.PublicKey)
		if !ok {
			return nil, fmt.Errorf("key is not RSA")
		}
		return rsaKey, nil

	case "RSA PUBLIC KEY":
		parsed, err := x509.ParsePKCS1PublicKey(block.Bytes)
		if err != nil {
			return nil, fmt.Errorf("invalid PKCS#1 public key: %v", err)
		}
		return parsed, nil

	default:
		return nil, fmt.Errorf("unsupported PEM type: %s", block.Type)
	}
}

// rsaWrapOk wraps a bool in Ok(bool) for Result[bool, string].
func rsaWrapOk(val bool) eval.Value {
	return &eval.TaggedValue{
		ModulePath: "std/result",
		TypeName:   "Result",
		CtorName:   "Ok",
		Fields:     []eval.Value{&eval.BoolValue{Value: val}},
	}
}

// rsaWrapErr wraps a string in Err(string) for Result[bool, string].
func rsaWrapErr(msg string) eval.Value {
	return &eval.TaggedValue{
		ModulePath: "std/result",
		TypeName:   "Result",
		CtorName:   "Err",
		Fields:     []eval.Value{&eval.StringValue{Value: msg}},
	}
}

const (
	minRSAModulusBits = 2048
	maxRSAModulusBits = 16384
)

// registerRSAVerifyJWK registers _crypto_rsa_verify_jwk:
// (bytes, bytes, string, string) -> Result[bool, string]
//
// Verifies an RSA PKCS#1 v1.5 signature with SHA-256 using raw JWK parameters
// (base64url-encoded modulus n and public exponent e, per RFC 7518 §6.3.1).
// Returns Ok(true) if valid, Ok(false) if invalid sig, Err(msg) if JWK key validation fails.
func registerRSAVerifyJWK() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/crypto",
		Name:    "_crypto_rsa_verify_jwk",
		NumArgs: 4,
		IsPure:  true,
		Effect:  "",
		Type:    makeRSAVerifyJWKType,
		Impl:    rsaVerifyJWKImpl,
		Metadata: &BuiltinMetadata{
			Description: "RSA PKCS#1 v1.5 signature verification with SHA-256 using JWK (n, e)",
			LongDesc:    "Verifies that the given signature is a valid RSA-SHA256 signature of the message using a JWK RSA public key specified by unpadded base64url modulus n and exponent e. Enforces strict key validation (>= 2048-bit odd modulus, odd exponent >= 3). Returns Ok(true) for valid signatures, Ok(false) for invalid signatures, and Err(message) for JWK key parsing/validation failures.",
			Params: []ParamDoc{
				{Name: "message", Description: "The original message bytes that were signed"},
				{Name: "signature", Description: "The RSA signature bytes to verify"},
				{Name: "nB64Url", Description: "Unpadded base64url-encoded RSA modulus (JWK 'n')"},
				{Name: "eB64Url", Description: "Unpadded base64url-encoded RSA public exponent (JWK 'e')"},
			},
			Returns: "Result[bool, string]: Ok(true) if valid, Ok(false) if invalid, Err if key error",
			Examples: []Example{
				{Code: `_crypto_rsa_verify_jwk(msg, sig, n, e)`, Description: "Verify RSA-SHA256 signature with JWK n and e"},
			},
			Since:     "v1.1.0",
			Stability: StabilityStable,
			Tags:      []string{"crypto", "rsa", "jwk", "jwks", "signature", "verification", "jwt", "security"},
			Category:  "crypto",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _crypto_rsa_verify_jwk: %v", err))
	}
}

func makeRSAVerifyJWKType() types.Type {
	T := types.NewBuilder()
	return T.Func(T.Bytes(), T.Bytes(), T.String(), T.String()).
		Returns(T.App("Result", T.Bool(), T.String())).Build()
}

func rsaVerifyJWKImpl(_ *effects.EffContext, args []eval.Value) (eval.Value, error) {
	msgVal, ok := args[0].(*eval.BytesValue)
	if !ok {
		return nil, fmt.Errorf("_crypto_rsa_verify_jwk: expected Bytes for message, got %T", args[0])
	}
	sigVal, ok := args[1].(*eval.BytesValue)
	if !ok {
		return nil, fmt.Errorf("_crypto_rsa_verify_jwk: expected Bytes for signature, got %T", args[1])
	}
	nVal, ok := args[2].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("_crypto_rsa_verify_jwk: expected String for nB64Url, got %T", args[2])
	}
	eVal, ok := args[3].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("_crypto_rsa_verify_jwk: expected String for eB64Url, got %T", args[3])
	}

	pubKey, err := parseRSAPublicKeyFromJWK(nVal.Value, eVal.Value)
	if err != nil {
		return rsaWrapErr(err.Error()), nil
	}

	hashed := sha256.Sum256(msgVal.Value)
	if err := rsa.VerifyPKCS1v15(pubKey, crypto.SHA256, hashed[:], sigVal.Value); err != nil {
		return rsaWrapOk(false), nil
	}
	return rsaWrapOk(true), nil
}

// parseRSAPublicKeyFromJWK constructs and strictly validates an *rsa.PublicKey
// from unpadded base64url-encoded modulus n and exponent e (RFC 7518 §6.3.1).
func parseRSAPublicKeyFromJWK(nB64Url, eB64Url string) (*rsa.PublicKey, error) {
	if nB64Url == "" {
		return nil, fmt.Errorf("invalid JWK modulus 'n': empty")
	}
	nBytes, err := base64.RawURLEncoding.DecodeString(nB64Url)
	if err != nil {
		return nil, fmt.Errorf("invalid JWK modulus 'n': invalid base64url: %v", err)
	}
	if len(nBytes) == 0 {
		return nil, fmt.Errorf("invalid JWK modulus 'n': empty decoded bytes")
	}
	n := new(big.Int).SetBytes(nBytes)
	if n.Sign() <= 0 {
		return nil, fmt.Errorf("invalid JWK modulus 'n': must be positive")
	}
	bitLen := n.BitLen()
	if bitLen < minRSAModulusBits {
		return nil, fmt.Errorf("invalid JWK modulus 'n': key size %d bits is below minimum %d bits", bitLen, minRSAModulusBits)
	}
	if bitLen > maxRSAModulusBits {
		return nil, fmt.Errorf("invalid JWK modulus 'n': key size %d bits exceeds maximum %d bits", bitLen, maxRSAModulusBits)
	}
	if n.Bit(0) == 0 {
		return nil, fmt.Errorf("invalid JWK modulus 'n': modulus must be odd")
	}

	if eB64Url == "" {
		return nil, fmt.Errorf("invalid JWK exponent 'e': empty")
	}
	eBytes, err := base64.RawURLEncoding.DecodeString(eB64Url)
	if err != nil {
		return nil, fmt.Errorf("invalid JWK exponent 'e': invalid base64url: %v", err)
	}
	if len(eBytes) == 0 {
		return nil, fmt.Errorf("invalid JWK exponent 'e': empty decoded bytes")
	}
	eBig := new(big.Int).SetBytes(eBytes)
	if !eBig.IsInt64() {
		return nil, fmt.Errorf("invalid JWK exponent 'e': exponent too large")
	}
	e64 := eBig.Int64()
	if e64 < 3 {
		return nil, fmt.Errorf("invalid JWK exponent 'e': exponent %d must be >= 3", e64)
	}
	if e64 > math.MaxInt32 {
		return nil, fmt.Errorf("invalid JWK exponent 'e': exponent %d exceeds maximum", e64)
	}
	if e64%2 == 0 {
		return nil, fmt.Errorf("invalid JWK exponent 'e': exponent %d must be odd", e64)
	}

	return &rsa.PublicKey{
		N: n,
		E: int(e64),
	}, nil
}
