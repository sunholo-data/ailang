package runner

import (
	"bytes"
	"strings"
	"testing"
)

func runOnEngineWithArgs(t *testing.T, file, source, argsJSON, engine string) string {
	t.Helper()
	var out bytes.Buffer
	rt, res := terminalFixtureRuntime(t, file, source, strings.NewReader(""), &out)
	params := ModuleExecParams{
		Filename: file, Iface: res.Interface, Modules: res.Modules, Entry: "main",
		ArgsJSON: argsJSON, NoPrint: true, Quiet: true, PipelineResult: &res,
		BytecodeMode:   engine != "eval",
		StrictBytecode: engine == "strict",
	}
	if err := ExecuteModuleEntrypoint(rt, params); err != nil {
		t.Fatalf("%s: %v", engine, err)
	}
	return out.String()
}

func TestArgsJSON_StdJsonTopLevelParity(t *testing.T) {
	t.Chdir(t.TempDir())
	source := `module args_json_top
import std/io (println)
import std/json (Json, encode)

export func main(cfg: Json) -> () ! {IO} {
  println(encode(cfg))
}
`
	argsJSON := `{"z":1,"":[true,null,2.5,"hi"]}`
	want := `{"z":1,"":[true,null,2.5,"hi"]}` + "\n"
	for _, engine := range allEngines {
		t.Run(engine, func(t *testing.T) {
			if got := runOnEngineWithArgs(t, "args_json_top.ail", source, argsJSON, engine); got != want {
				t.Fatalf("%s stdout = %q, want %q", engine, got, want)
			}
		})
	}
}

func TestArgsJSON_StdJsonNestedParity(t *testing.T) {
	t.Chdir(t.TempDir())
	source := `module args_json_nested
import std/io (println)
import std/json (Json, encode)

export func main(req: { cfg: Json, tag: string }) -> () ! {IO} {
  println("${req.tag}:${encode(req.cfg)}")
}
`
	argsJSON := `{"tag":"v1","cfg":{"b":42,"a":42.5}}`
	want := `v1:{"a":42.5,"b":42}` + "\n"
	for _, engine := range allEngines {
		t.Run(engine, func(t *testing.T) {
			if got := runOnEngineWithArgs(t, "args_json_nested.ail", source, argsJSON, engine); got != want {
				t.Fatalf("%s stdout = %q, want %q", engine, got, want)
			}
		})
	}
}

func TestCryptoHmacBytesAndBytesToHexParity(t *testing.T) {
	t.Chdir(t.TempDir())
	source := `module crypto_sigv4_parity
import std/io (println)
import std/bytes (fromString, toHex, length)
import std/crypto (sha256Raw, hmacSha256Bytes)

export func main() -> () ! {IO} {
  let rawHash = sha256Raw(fromString("hello")) in
  let kDate = hmacSha256Bytes(fromString("20150830"), fromString("AWS4wJalrXUtnFEMI/K7MDENG+bPxRfiCYEXAMPLEKEY")) in
  let kRegion = hmacSha256Bytes(fromString("us-east-1"), kDate) in
  let kService = hmacSha256Bytes(fromString("iam"), kRegion) in
  let kSigning = hmacSha256Bytes(fromString("aws4_request"), kService) in
  println("${show(length(rawHash))}:${toHex(rawHash)}:${toHex(kSigning)}")
}
`
	const want = "32:2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824:c4afb1cc5771d871763a393e44b703571b55cc28424d1a5e86da6ed3c154a4b9\n"
	for _, engine := range allEngines {
		t.Run(engine, func(t *testing.T) {
			if got := runOnEngine(t, "crypto_sigv4_parity.ail", source, engine); got != want {
				t.Fatalf("%s stdout = %q, want %q", engine, got, want)
			}
		})
	}
}
