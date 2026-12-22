package runner

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/pipeline"
	"github.com/sunholo-data/ailang/internal/runtime"
)

func TestStdZip_StrictBytecodeParity(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)

	textZip := filepath.Join(root, "text.zip")
	binZip := filepath.Join(root, "bin.zip")
	binB64 := base64.StdEncoding.EncodeToString([]byte{0x01, 0x02, 0x7f, 0xfe})

	src := fmt.Sprintf(`module zip_strict
import std/io (println)
import std/result (Result, Ok, Err)
import std/zip (listEntries, readEntry, readEntryBytes, createArchive, createArchiveWithBytes)

export func main() -> () ! {IO, FS} {
  let c1 = createArchive(%q, [{ name: "a.txt", content: "alpha" }, { name: "b.txt", content: "beta" }]);
  let c2 = createArchiveWithBytes(%q, [{ name: "x.bin", data: %q }]);
  let entries = match listEntries(%q) {
    Ok(xs) => show(xs),
    Err(e) => "ERR:${e}"
  };
  let txt = match readEntry(%q, "b.txt") {
    Ok(s) => s,
    Err(e) => "ERR:${e}"
  };
  let bin = match readEntryBytes(%q, "x.bin") {
    Ok(s) => s,
    Err(e) => "ERR:${e}"
  };
  let r1 = match c1 { Ok(_) => "ok", Err(e) => "ERR:${e}" };
  let r2 = match c2 { Ok(_) => "ok", Err(e) => "ERR:${e}" };
  println("${r1}|${r2}|${entries}|${txt}|${bin}")
}
`, textZip, binZip, binB64, textZip, textZip, binZip)

	entry := filepath.Join(root, "zip_strict.ail")
	if err := os.WriteFile(entry, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := pipeline.Run(pipeline.Config{Mode: pipeline.ModeCheck, NoCache: true}, pipeline.Source{Filename: entry})
	if err != nil || len(res.Errors) > 0 {
		t.Fatalf("compile: %v %v", err, res.Errors)
	}
	evalOnly, err := StrictBytecodeReport(res)
	if err != nil {
		t.Fatalf("StrictBytecodeReport: %v", err)
	}
	if len(evalOnly) > 0 {
		t.Fatalf("expected zero BC001 evaluator-only entries for std/zip, got %+v", evalOnly)
	}

	want := fmt.Sprintf("ok|ok|[\"a.txt\", \"b.txt\"]|beta|%s\n", binB64)
	outputs := make(map[string]string, 2)
	for _, engine := range []string{"eval", "strict-bytecode"} {
		_ = os.Remove(textZip)
		_ = os.Remove(binZip)
		var out bytes.Buffer
		rt := runtime.NewModuleRuntime(".")
		if res.DictReg != nil {
			rt.GetEvaluator().SetDictionaryRegistry(res.DictReg)
		}
		ctx := effects.NewEffContext(nil)
		ctx.Grant(effects.Capability{Name: "IO"})
		ctx.Grant(effects.Capability{Name: "FS"})
		ctx.IOWriter = &out
		rt.GetEvaluator().SetEffContext(ctx)
		ctx.FnCaller = rt.GetEvaluator().CallValue
		ctx.FnCallerN = rt.GetEvaluator().CallValueN
		err := ExecuteModuleEntrypoint(rt, ModuleExecParams{
			Filename: entry, Iface: res.Interface, Modules: res.Modules, Entry: "main", ArgsJSON: "null",
			NoPrint: true, Quiet: true, PipelineResult: &res,
			BytecodeMode: engine != "eval", StrictBytecode: engine != "eval",
		})
		if err != nil {
			t.Fatalf("%s: %v", engine, err)
		}
		outputs[engine] = out.String()
	}
	if outputs["eval"] != outputs["strict-bytecode"] {
		t.Fatalf("eval vs strict-bytecode mismatch:\n  eval: %q\n  vm:   %q", outputs["eval"], outputs["strict-bytecode"])
	}
	if outputs["strict-bytecode"] != want {
		t.Fatalf("stdout = %q, want %q", outputs["strict-bytecode"], want)
	}
}
