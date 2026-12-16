package vm

import (
	"bytes"
	"encoding/hex"
	"testing"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/runtime/argdecode"
	"github.com/sunholo-data/ailang/internal/types"
)

func findAdaptedBuiltin(t *testing.T, ir string) BuiltinFunc {
	t.Helper()
	for i, name := range bytecode.AdaptedBuiltinNames {
		if name == ir {
			return BuiltinTable[nativeBuiltinCount+i]
		}
	}
	t.Fatalf("adapted builtin %s not found in bytecode.AdaptedBuiltinNames", ir)
	return nil
}

func TestVMCryptoBytesAdaptedParity(t *testing.T) {
	sha256Raw := findAdaptedBuiltin(t, "__crypto_sha256raw")
	hmacBytes := findAdaptedBuiltin(t, "__crypto_hmacsha256bytes")
	toHex := findAdaptedBuiltin(t, "__bytes_to_hex")

	// sha256Raw("hello") -> 32 bytes -> toHex -> known SHA-256 hex digest.
	rawHash, err := sha256Raw([]bytecode.Value{
		bytecode.NewBytes(&bytecode.BytesObj{B: []byte("hello")}),
	})
	if err != nil {
		t.Fatalf("__crypto_sha256raw failed: %v", err)
	}
	if len(rawHash.AsBytes().B) != 32 {
		t.Fatalf("sha256Raw length = %d, want 32", len(rawHash.AsBytes().B))
	}
	hexHash, err := toHex([]bytecode.Value{rawHash})
	if err != nil {
		t.Fatalf("__bytes_to_hex failed: %v", err)
	}
	const wantHelloSha = "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824"
	if got := hexHash.AsString(); got != wantHelloSha {
		t.Errorf("toHex(sha256Raw(hello)) = %s, want %s", got, wantHelloSha)
	}

	// RFC 4231 Case 3 (binary key & message >= 0x80).
	macVal, err := hmacBytes([]bytecode.Value{
		bytecode.NewBytes(&bytecode.BytesObj{B: bytes.Repeat([]byte{0xdd}, 50)}),
		bytecode.NewBytes(&bytecode.BytesObj{B: bytes.Repeat([]byte{0xaa}, 20)}),
	})
	if err != nil {
		t.Fatalf("__crypto_hmacsha256bytes failed: %v", err)
	}
	const wantRFC3 = "773ea91e36800e46854db8ebd09181a72959098b3ef8c122d9635514ced565fe"
	if got := hex.EncodeToString(macVal.AsBytes().B); got != wantRFC3 {
		t.Errorf("RFC 4231 Case 3 = %s, want %s", got, wantRFC3)
	}

	// AWS SigV4 4-step key derivation chain on VM adapted builtins.
	hmacStep := func(msg string, key bytecode.Value) bytecode.Value {
		res, err := hmacBytes([]bytecode.Value{
			bytecode.NewBytes(&bytecode.BytesObj{B: []byte(msg)}),
			key,
		})
		if err != nil {
			t.Fatalf("hmacStep(%q) failed: %v", msg, err)
		}
		return res
	}
	kDate := hmacStep("20150830", bytecode.NewBytes(&bytecode.BytesObj{B: []byte("AWS4wJalrXUtnFEMI/K7MDENG+bPxRfiCYEXAMPLEKEY")}))
	kRegion := hmacStep("us-east-1", kDate)
	kService := hmacStep("iam", kRegion)
	kSigning := hmacStep("aws4_request", kService)

	sigHex, err := toHex([]bytecode.Value{kSigning})
	if err != nil {
		t.Fatalf("toHex(kSigning) failed: %v", err)
	}
	const wantSigV4 = "c4afb1cc5771d871763a393e44b703571b55cc28424d1a5e86da6ed3c154a4b9"
	if got := sigHex.AsString(); got != wantSigV4 {
		t.Errorf("AWS SigV4 kSigning = %s, want %s", got, wantSigV4)
	}
}

func TestArgdecodeJsonBridgesToBytecodeVM(t *testing.T) {
	jsonCon := &types.TCon{Module: "std/json", Name: "Json"}

	// Top-level Json -> EvalToBytecode -> builtinJsonEncode round-trip.
	evTop, err := argdecode.DecodeJSON(`{"z": 1, "": [true, null, 2.5, "hi"]}`, jsonCon)
	if err != nil {
		t.Fatalf("DecodeJSON top-level Json: %v", err)
	}
	vmTop, err := EvalToBytecode(evTop)
	if err != nil {
		t.Fatalf("EvalToBytecode top-level Json: %v", err)
	}
	enc, err := builtinJsonEncode([]bytecode.Value{vmTop})
	if err != nil {
		t.Fatalf("builtinJsonEncode(vmTop): %v", err)
	}
	if got, want := enc.AsString(), `{"z":1,"":[true,null,2.5,"hi"]}`; got != want {
		t.Errorf("encoded top-level Json = %s, want %s", got, want)
	}

	// Nested Json inside a record -> EvalToBytecode.
	recType := &types.TRecord{
		Fields: map[string]types.Type{
			"cfg": jsonCon,
			"id":  &types.TCon{Name: "int"},
		},
	}
	evRec, err := argdecode.DecodeJSON(`{"cfg": {"b": 2, "a": 1}, "id": 9}`, recType)
	if err != nil {
		t.Fatalf("DecodeJSON record with Json: %v", err)
	}
	vmRec, err := EvalToBytecode(evRec)
	if err != nil {
		t.Fatalf("EvalToBytecode record with Json: %v", err)
	}
	var cfgVal bytecode.Value
	for _, f := range vmRec.AsRecord() {
		if f.Name == "cfg" {
			cfgVal = f.Value
		}
	}
	encNested, err := builtinJsonEncode([]bytecode.Value{cfgVal})
	if err != nil {
		t.Fatalf("builtinJsonEncode(cfgVal): %v", err)
	}
	if got, want := encNested.AsString(), `{"a":1,"b":2}`; got != want {
		t.Errorf("encoded nested Json = %s, want %s", got, want)
	}
}
