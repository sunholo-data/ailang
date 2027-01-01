package types_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/lexer"
	"github.com/sunholo-data/ailang/internal/parser"
	"github.com/sunholo-data/ailang/internal/types"
)

func stdSinkSig(paramNames ...string) *types.ImportedIFCSig {
	sig := types.EmptyIFCSummary()
	for _, p := range paramNames {
		sig.Params = append(sig.Params, types.IFCParam{
			Name:      p,
			Label:     types.EncodeIFCLabel(types.LabelBottom()),
			Forbidden: []string{},
			Applied:   types.EncodeIFCLabel(types.LabelBottom()),
		})
	}
	return sig
}

func TestIFCEgressPolicy_BlocksRegisteredStdlibSinks(t *testing.T) {
	cases := []struct {
		name      string
		local     string
		canonical string
		params    []string
		call      string
	}{
		{"std/fs.writeFile content", "writeFile", "std/fs.writeFile", []string{"path", "content"}, `writeFile("/tmp/out", getKey())`},
		{"std/fs.writeFile path (all-params)", "writeFile", "std/fs.writeFile", []string{"path", "content"}, `writeFile(getKey(), "ok")`},
		{"std/net.httpPost body", "httpPost", "std/net.httpPost", []string{"url", "body"}, `httpPost("https://example.com", getKey())`},
		{"std/ai.call prompt", "call", "std/ai.call", []string{"input"}, `call(getKey())`},
		{"std/ai/transport.postJson body", "postJson", "std/ai/transport.postJson", []string{"route", "path", "bodyJson", "headers"}, `postJson("", "/responses", getKey(), [])`},
		{"std/io.println", "println", "std/io.println", []string{"s"}, `println(getKey())`},
		{"std/debug.log", "log", "std/debug.log", []string{"msg"}, `log(getKey())`},
		{"std/stream.transmit", "transmit", "std/stream.transmit", []string{"conn", "msg"}, `transmit(0, getKey())`},
		{"std/process.exec", "exec", "std/process.exec", []string{"cmd", "args"}, `exec("echo", [getKey()])`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			src := "module test/egress\n" +
				"func getKey() -> string<apikey> ! {} { \"k\" }\n" +
				"export func leak() -> () ! {IO} { " + tc.call + " }\n"
			file := parseIFC(t, src)

			// Without policy: zero violations (opt-in isolation).
			noPolicy := types.IFCImports{}
			noPolicy.Add(tc.local, tc.canonical, stdSinkSig(tc.params...))
			if errs := types.CheckModuleIFCWithImports(file, noPolicy); len(errs) != 0 {
				t.Fatalf("without egress_forbid expected 0 errs, got %v", errs)
			}

			// With policy: SinkRefinementError naming [ifc] egress_forbid.
			withPolicy := types.IFCImports{EgressForbid: []string{"apikey"}}
			withPolicy.Add(tc.local, tc.canonical, stdSinkSig(tc.params...))
			errs := types.CheckModuleIFCWithImports(file, withPolicy)
			if len(errs) != 1 {
				t.Fatalf("with egress_forbid expected 1 err, got %d: %v", len(errs), errs)
			}
			if errs[0].Kind != types.SinkRefinementError {
				t.Errorf("expected SinkRefinementError, got %q", errs[0].Kind)
			}
			if !strings.Contains(errs[0].Message, "[ifc] egress_forbid") {
				t.Errorf("expected message to mention [ifc] egress_forbid, got: %s", errs[0].Message)
			}
			if !strings.Contains(errs[0].Message, tc.canonical) {
				t.Errorf("expected message to mention %s, got: %s", tc.canonical, errs[0].Message)
			}
		})
	}
}

func TestIFCEgressPolicy_DeclassifyAllowsEgress(t *testing.T) {
	src := `module test/egress_ok
func getKey() -> string<apikey> ! {} { "sk-123" }
func redact(s: string<apikey>) -> string ! {Declassify} { "[redacted]" }
export func ok() -> () ! {FS, Declassify} { writeFile("/tmp/out", redact(getKey())) }
`
	imp := types.IFCImports{EgressForbid: []string{"apikey"}}
	imp.Add("writeFile", "std/fs.writeFile", stdSinkSig("path", "content"))
	if errs := types.CheckModuleIFCWithImports(parseIFC(t, src), imp); len(errs) != 0 {
		t.Fatalf("expected 0 violations after Declassify, got %v", errs)
	}
}

func TestIFCEgressPolicy_BarePreludePrintlnBlocked(t *testing.T) {
	src := `module test/bare_println
func getKey() -> string<apikey> ! {} { "sk-123" }
export func leak() -> () ! {IO} { println(getKey()) }
`
	file := parseIFC(t, src)
	if errs := types.CheckModuleIFCWithImports(file, types.IFCImports{}); len(errs) != 0 {
		t.Fatalf("without policy expected 0 errs, got %v", errs)
	}
	errs := types.CheckModuleIFCWithImports(file, types.IFCImports{EgressForbid: []string{"apikey"}})
	if len(errs) != 1 {
		t.Fatalf("bare println with egress_forbid expected 1 err, got %d: %v", len(errs), errs)
	}
	if errs[0].Kind != types.SinkRefinementError || !strings.Contains(errs[0].Message, "[ifc] egress_forbid") {
		t.Errorf("unexpected error: %v", errs[0])
	}
}

func TestIFCEgressPolicy_AliasAndWrapperPropagation(t *testing.T) {
	src := `module test/egress_wrap
func getKey() -> string<apikey> ! {} { "sk-123" }
export func save(s: string) -> () ! {FS} { writeFile("/tmp/out", s) }
export func leakViaWrapper() -> () ! {FS} { save(getKey()) }
export func leakViaAlias() -> () ! {FS} { let w = writeFile in w("/tmp/out", getKey()) }
`
	file := parseIFC(t, src)
	imp := types.IFCImports{EgressForbid: []string{"apikey"}}
	imp.Add("writeFile", "std/fs.writeFile", stdSinkSig("path", "content"))

	errs := types.CheckModuleIFCWithImports(file, imp)
	if len(errs) != 2 {
		t.Fatalf("expected 2 violations (wrapper + alias), got %d: %v", len(errs), errs)
	}

	// Export summary of `save` must publish inferred forbid `"apikey"` (#2187).
	sigs, err := types.AnalyzeModuleIFCWithImports(file, imp)
	if err != nil {
		t.Fatalf("AnalyzeModuleIFCWithImports failed: %v", err)
	}
	saveSig := sigs["save"]
	if saveSig == nil || len(saveSig.Params) != 1 {
		t.Fatalf("missing summary for save: %+v", saveSig)
	}
	if len(saveSig.Params[0].Forbidden) != 1 || saveSig.Params[0].Forbidden[0] != "apikey" {
		t.Fatalf("expected save.s to publish inferred forbid [apikey], got %v", saveSig.Params[0].Forbidden)
	}
}

func TestIFCEgressPolicy_ValidateRejectsMalformed(t *testing.T) {
	file := parseIFC(t, `module test/bad_policy
export func f() -> int ! {} { 1 }
`)
	for _, bad := range [][]string{
		{""},
		{"*"},
		{"bad-label"},
		{"pii", "pii"},
	} {
		errs := types.CheckModuleIFCWithImports(file, types.IFCImports{EgressForbid: bad})
		if len(errs) != 1 || errs[0].Kind != types.IFCAnalysisLimitError {
			t.Errorf("EgressForbid=%v: expected 1 IFCAnalysisLimitError, got %v", bad, errs)
		}
	}
}

// TestIFCEgressSinks_AllExistInStdlib is the maintenance guard preventing silent
// table rot when stdlib exports are renamed or removed.
func TestIFCEgressSinks_AllExistInStdlib(t *testing.T) {
	stdRoot := filepath.Join("..", "..", "std")
	exportsByMod := map[string]map[string]bool{}
	loadMod := func(mod string) map[string]bool {
		if m, ok := exportsByMod[mod]; ok {
			return m
		}
		rel := strings.TrimPrefix(mod, "std/") + ".ail"
		path := filepath.Join(stdRoot, filepath.FromSlash(rel))
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("cannot read stdlib module %s (%s): %v", mod, path, err)
		}
		p := parser.New(lexer.New(string(data), path))
		f := p.ParseFile()
		if len(p.Errors()) > 0 || f == nil {
			t.Fatalf("parse %s failed: %v", path, p.Errors())
		}
		m := map[string]bool{}
		for _, fn := range f.Funcs {
			if fn != nil && fn.IsExport {
				m[fn.Name] = true
			}
		}
		exportsByMod[mod] = m
		return m
	}

	sinks := types.IFCEgressSinkNames()
	if len(sinks) == 0 {
		t.Fatal("IFCEgressSinkNames returned empty list")
	}
	for _, canonical := range sinks {
		dot := strings.LastIndexByte(canonical, '.')
		if dot <= 0 || dot+1 >= len(canonical) {
			t.Fatalf("malformed canonical sink name %q", canonical)
		}
		mod, sym := canonical[:dot], canonical[dot+1:]
		exports := loadMod(mod)
		if !exports[sym] {
			t.Errorf("IFC egress sink %q is not an exported func in %s", canonical, mod)
		}
	}
}

func TestIFC_ImplicitFlow_IfConditionAndHandOff(t *testing.T) {
	src := `module test/implicit_if
func getFlag() -> bool<structure> ! {} { true }
func sink(s: string{not structure}) -> string ! {} { s }

export func leakExpr() -> string ! {} {
  let c = getFlag() in
  let v = if c then "a" else "b" in
  sink(v)
}

export func leakTypedLet() -> string ! {} {
  let c = getFlag() in
  let v: string = if c then "a" else "b" in
  sink(v)
}

export func cleanBranch() -> string ! {} {
  let v = if true then "a" else "b" in
  sink(v)
}
`
	errs := types.CheckModuleIFC(parseIFC(t, src))
	if len(errs) != 2 {
		t.Fatalf("expected 2 implicit-flow violations (leakExpr + leakTypedLet, cleanBranch ok), got %d: %v", len(errs), errs)
	}
	for _, e := range errs {
		if e.Kind != types.SinkRefinementError || !strings.Contains(e.Message, "<structure>") {
			t.Errorf("unexpected error: %v", e)
		}
	}
}

func TestIFC_ImplicitFlow_IfRecordFieldSink(t *testing.T) {
	src := `module test/implicit_if_rec
type Pair = { a: string, b: string }
func getFlag() -> bool<structure> ! {} { true }
func sinkRec(r: { a: string{not structure}, b: string }) -> string ! {} { r.a }

export func leakRec() -> string ! {} {
  let c = getFlag() in
  let r: Pair = if c then { a: "x", b: "y" } else { a: "z", b: "w" } in
  sinkRec(r)
}
`
	errs := types.CheckModuleIFC(parseIFC(t, src))
	if len(errs) != 1 {
		t.Fatalf("expected 1 implicit-flow violation on record selected by labelled if, got %d: %v", len(errs), errs)
	}
}

func TestIFC_ImplicitFlow_MatchGuard(t *testing.T) {
	src := `module test/implicit_guard
func isSecret(n: int) -> bool<secret> ! {} { n > 0 }
func sink(s: string{not secret}) -> string ! {} { s }

export func leakGuard(n: int) -> string ! {} {
  let out = match n {
    x if isSecret(x) => "yes",
    _ => "no"
  } in
  sink(out)
}

export func cleanGuard(n: int) -> string ! {} {
  let out = match n {
    x if x > 0 => "yes",
    _ => "no"
  } in
  sink(out)
}
`
	errs := types.CheckModuleIFC(parseIFC(t, src))
	if len(errs) != 1 {
		t.Fatalf("expected 1 implicit-flow violation for match guard (cleanGuard ok), got %d: %v", len(errs), errs)
	}
	if errs[0].Kind != types.SinkRefinementError || !strings.Contains(errs[0].Message, "<secret>") {
		t.Errorf("unexpected error: %v", errs[0])
	}
}

// TestIFC_ImplicitFlow_IfAndFilterEParity pins D-TRIAGE-60 = A: `if` and
// `filterE` both propagate the condition/predicate label into the selected
// value, failing identically with the joined label `<client> ⊔ <structure>`.
func TestIFC_ImplicitFlow_IfAndFilterEParity(t *testing.T) {
	src := `module test/parity
func getClient() -> string<client> ! {} { "c" }
func isStruct(s: string) -> bool<structure> ! {} { s == "c" }
func sink(s: string{not structure}) -> string ! {} { s }

export func viaIf() -> string ! {} {
  let c = getClient() in
  let picked = if isStruct(c) then c else "" in
  sink(picked)
}

export func viaFilterE() -> string ! {} {
  let c = getClient() in
  let picked = filterE(\x. isStruct(x), [c]) in
  sink(picked)
}
`
	imp := types.IFCImports{}
	imp.Add("filterE", "std/list.filterE", stdSinkSig("pred", "xs"))
	errs := types.CheckModuleIFCWithImports(parseIFC(t, src), imp)
	if len(errs) != 2 {
		t.Fatalf("expected 2 violations (viaIf + viaFilterE parity), got %d: %v", len(errs), errs)
	}
	for i, e := range errs {
		if e.Kind != types.SinkRefinementError {
			t.Errorf("err[%d]: expected SinkRefinementError, got %q", i, e.Kind)
		}
		if !strings.Contains(e.Message, "client") || !strings.Contains(e.Message, "structure") {
			t.Errorf("err[%d]: expected joined <client> and <structure>, got: %s", i, e.Message)
		}
	}
}
