package runner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/iface"
	"github.com/sunholo-data/ailang/internal/pipeline"
	"github.com/sunholo-data/ailang/internal/types"
)

func TestCheckBatchEntrypoint(t *testing.T) {
	mkIface := func(entry string, params []types.Type) *iface.Iface {
		return &iface.Iface{
			Module: "m",
			Exports: map[string]*iface.IfaceItem{
				entry: {
					Name: entry,
					Type: &types.Scheme{
						Type: &types.TFunc2{Params: params, Return: types.TUnit},
					},
				},
			},
		}
	}

	if err := checkBatchEntrypoint(mkIface("main", nil), "main"); err != nil {
		t.Fatalf("0-arg entry should be allowed: %v", err)
	}
	if err := checkBatchEntrypoint(mkIface("main", []types.Type{types.TUnit}), "main"); err != nil {
		t.Fatalf("unit-param (surface 0-arg) entry should be allowed: %v", err)
	}
	if err := checkBatchEntrypoint(mkIface("main", nil), ""); err != nil {
		t.Fatalf("empty entry (defaults to main) should be allowed: %v", err)
	}

	err := checkBatchEntrypoint(mkIface("main", []types.Type{types.TString}), "main")
	if err == nil {
		t.Fatal("1-arg entry should be rejected under --batch")
	}
	for _, want := range []string{"--batch", "getArgs()", "entry 'main'", "found 1"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q missing %q", err.Error(), want)
		}
	}

	err = checkBatchEntrypoint(mkIface("process", []types.Type{types.TString, types.TInt}), "process")
	if err == nil {
		t.Fatal("2-arg entry should be rejected under --batch")
	}
	for _, want := range []string{"entry 'process'", "found 2", "getArgs()"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q missing %q", err.Error(), want)
		}
	}
}

func TestExecuteBatchItem_RejectsParameterisedEntry(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "param_batch.ail")
	code := "module param_batch\nimport std/io (println)\nexport func main(input: string) -> () ! {IO} = println(input)\n"
	if err := os.WriteFile(src, []byte(code), 0o644); err != nil {
		t.Fatal(err)
	}
	result, err := pipeline.Run(pipeline.Config{Mode: pipeline.ModeCheck, RelaxModules: true}, pipeline.Source{Filename: src})
	if err != nil || len(result.Errors) > 0 {
		t.Fatalf("compile: %v %v", err, result.Errors)
	}

	opts := Options{
		Filename: src,
		Entry:    "main",
		ArgsJSON: "null",
		Caps:     "IO",
		Batch:    true,
		Quiet:    true,
	}
	err = ExecuteBatchItem(t.Context(), result, "hello", opts, nil, nil)
	if err == nil {
		t.Fatal("expected ExecuteBatchItem to reject parameterised entry")
	}
	msg := err.Error()
	if !strings.Contains(msg, "getArgs()") || !strings.Contains(msg, "no parameters") || !strings.Contains(msg, "found 1") {
		t.Fatalf("unexpected error message: %q", msg)
	}
	if strings.Contains(msg, "ARG_DECODE_MISMATCH") {
		t.Fatalf("should not leak ARG_DECODE_MISMATCH: %q", msg)
	}
}
