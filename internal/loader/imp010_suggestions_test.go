package loader

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/errors"
	"github.com/sunholo-data/ailang/internal/importhint"
)

func TestLoaderIMP010_StdJsonAbbreviationShowsTypedJint(t *testing.T) {
	ml := NewModuleLoader(t.TempDir())
	_, err := ml.GetExport("std/json", "ji")
	if err == nil {
		t.Fatal("expected IMP010 error for std/json (ji), got nil")
	}
	msg := err.Error()
	if !strings.Contains(msg, "IMP010") {
		t.Fatalf("expected IMP010 error, got: %s", msg)
	}
	if !strings.Contains(msg, "did you mean 'jint'?") {
		t.Errorf("expected top suggestion 'jint', got: %s", msg)
	}
	if !strings.Contains(msg, "jint: int -> Json") {
		t.Errorf("expected jint signature in message, got: %s", msg)
	}

	report, ok := errors.AsReport(err)
	if !ok {
		t.Fatalf("expected wrapped *errors.Report, got %T", err)
	}
	raw, ok := report.Data["suggestions"]
	if !ok {
		t.Fatalf("expected Data[\"suggestions\"] to be populated, Data=%v", report.Data)
	}
	sugs, ok := raw.([]importhint.Candidate)
	if !ok || len(sugs) == 0 || sugs[0].Name != "jint" {
		t.Fatalf("expected suggestions starting with jint, got %#v", raw)
	}
}

func TestLoaderIMP010_UserModuleTypedSuggestions(t *testing.T) {
	dir := t.TempDir()
	src := `module mylib
export type Box = Wrap(int) | Empty
export pure func widget(x: int) -> int = x + 1
export pure func wobble(x: int) -> int = x + 2
`
	if err := os.WriteFile(filepath.Join(dir, "mylib.ail"), []byte(src), 0644); err != nil {
		t.Fatal(err)
	}

	ml := NewModuleLoader(dir)

	_, err := ml.GetExport("mylib", "widg")
	if err == nil {
		t.Fatal("expected IMP010 for mylib (widg)")
	}
	if !strings.Contains(err.Error(), "did you mean 'widget'?") || !strings.Contains(err.Error(), "widget: int -> int") {
		t.Errorf("expected typed suggestion for widget, got: %s", err.Error())
	}

	_, err = ml.GetExport("mylib", "Wra")
	if err == nil {
		t.Fatal("expected IMP010 for mylib (Wra)")
	}
	if !strings.Contains(err.Error(), "did you mean 'Wrap'?") || !strings.Contains(err.Error(), "Wrap: int -> Box") {
		t.Errorf("expected typed constructor suggestion for Wrap, got: %s", err.Error())
	}
}
