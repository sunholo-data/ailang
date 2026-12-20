package repl

import (
	"bytes"
	"strings"
	"testing"
)

func TestNativeREPLImportStdListAndCall(t *testing.T) {
	r := New()
	var buf bytes.Buffer
	r.HandleCommand(":import std/prelude", &buf)
	buf.Reset()

	r.HandleCommand(":import std/list", &buf)
	out := buf.String()
	if strings.Contains(out, "Unknown module") || strings.Contains(out, "Error:") {
		t.Fatalf("native :import std/list failed: %s", out)
	}
	if !strings.Contains(out, "std/list") {
		t.Fatalf("expected confirmation mentioning std/list, got: %s", out)
	}

	cases := []struct {
		expr string
		want string
	}{
		{`length([1, 2, 3])`, "3"},
		{`map(\x. x + 1, [1, 2, 3])`, "[2, 3, 4]"},
		{`filter(\x. x > 1, [1, 2, 3])`, "[2, 3]"},
		{`flatMap(\x. [x, x], [1, 2])`, "[1, 1, 2, 2]"},
		{`head([10, 20])`, "Some(10)"},
	}
	for _, tc := range cases {
		buf.Reset()
		r.ProcessExpression(tc.expr, &buf)
		got := buf.String()
		if !strings.Contains(got, tc.want) {
			t.Errorf("%s => %q, want substring %q", tc.expr, got, tc.want)
		}
	}
}

func TestNativeREPLImportStdString(t *testing.T) {
	r := New()
	var buf bytes.Buffer
	r.HandleCommand(":import std/prelude", &buf)
	buf.Reset()

	r.HandleCommand(":import std/string", &buf)
	if strings.Contains(buf.String(), "Error:") || strings.Contains(buf.String(), "Unknown module") {
		t.Fatalf("native :import std/string failed: %s", buf.String())
	}

	buf.Reset()
	r.ProcessExpression(`toUpper("hi")`, &buf)
	if !strings.Contains(buf.String(), "HI") {
		t.Fatalf(`toUpper("hi") => %q, want HI`, buf.String())
	}
}

func TestREPLImportStdOptionAfterStdListDoesNotShadow(t *testing.T) {
	r := New()
	var buf bytes.Buffer
	r.HandleCommand(":import std/prelude", &buf)
	buf.Reset()

	r.HandleCommand(":import std/list", &buf)
	if strings.Contains(buf.String(), "Error:") {
		t.Fatalf(":import std/list failed: %s", buf.String())
	}

	buf.Reset()
	r.HandleCommand(":import std/option", &buf)
	optOut := buf.String()
	if strings.Contains(optOut, "Error:") {
		t.Fatalf(":import std/option failed: %s", optOut)
	}
	for _, sym := range []string{"map", "filter", "flatMap"} {
		if !strings.Contains(optOut, sym+" (kept from std/list)") {
			t.Errorf("expected note keeping %s from std/list, got: %s", sym, optOut)
		}
	}

	// std/list names must NOT be shadowed by std/option.
	cases := []struct {
		expr string
		want string
	}{
		{`map(\x. x * 2, [1, 2, 3])`, "[2, 4, 6]"},
		{`filter(\x. x > 1, [1, 2, 3])`, "[2, 3]"},
		{`flatMap(\x. [x, x], [1, 2])`, "[1, 1, 2, 2]"},
		{`isSome(head([1, 2]))`, "true"},
		{`isNone(head([]))`, "true"},
	}
	for _, tc := range cases {
		buf.Reset()
		r.ProcessExpression(tc.expr, &buf)
		got := buf.String()
		if !strings.Contains(got, tc.want) {
			t.Errorf("%s => %q, want substring %q", tc.expr, got, tc.want)
		}
	}
}

func TestWASMStyleRegistryImportOrderPreservesStdList(t *testing.T) {
	reg := NewModuleRegistry()
	if _, err := LoadEmbeddedStdlibModule(reg, "std/list"); err != nil {
		t.Fatalf("LoadEmbeddedStdlibModule(std/list): %v", err)
	}
	if _, err := LoadEmbeddedStdlibModule(reg, "std/option"); err != nil {
		t.Fatalf("LoadEmbeddedStdlibModule(std/option): %v", err)
	}

	r := New()
	r.SetRegistry(reg)
	var buf bytes.Buffer
	r.HandleCommand(":import std/prelude", &buf)
	r.HandleCommand(":import std/list", &buf)
	r.HandleCommand(":import std/option", &buf)

	buf.Reset()
	r.ProcessExpression(`map(\x. x + 10, [1, 2])`, &buf)
	if !strings.Contains(buf.String(), "[11, 12]") {
		t.Fatalf("map after std/option import => %q, want [11, 12]", buf.String())
	}

	buf.Reset()
	r.ProcessExpression(`isSome(head([42]))`, &buf)
	if !strings.Contains(buf.String(), "true") {
		t.Fatalf("isSome(head([42])) => %q, want true", buf.String())
	}
}

func TestREPLSelectiveImportAndOverride(t *testing.T) {
	r := New()
	var buf bytes.Buffer
	r.HandleCommand(":import std/prelude", &buf)
	r.HandleCommand(":import std/list", &buf)

	// Selective non-colliding import succeeds without touching std/list.map.
	buf.Reset()
	r.HandleCommand(":import std/option (isSome)", &buf)
	if strings.Contains(buf.String(), "Error:") {
		t.Fatalf("selective import failed: %s", buf.String())
	}
	buf.Reset()
	r.ProcessExpression(`map(\x. x + 1, [1, 2])`, &buf)
	if !strings.Contains(buf.String(), "[2, 3]") {
		t.Fatalf("map should still be std/list.map, got: %s", buf.String())
	}

	// Explicit selective import of a colliding name overrides intentionally.
	buf.Reset()
	r.HandleCommand(":import std/option (map)", &buf)
	if strings.Contains(buf.String(), "Error:") {
		t.Fatalf("explicit override import failed: %s", buf.String())
	}
	buf.Reset()
	r.ProcessExpression(`isSome(map(\x. x + 1, head([5])))`, &buf)
	if !strings.Contains(buf.String(), "true") {
		t.Fatalf("explicitly overridden map should be std/option.map, got: %s", buf.String())
	}
}

func TestREPLImportUnknownStdlibReportsError(t *testing.T) {
	r := New()
	var buf bytes.Buffer
	r.HandleCommand(":import std/does_not_exist", &buf)
	if !strings.Contains(buf.String(), "Error:") {
		t.Fatalf("expected error for unknown stdlib module, got: %s", buf.String())
	}
}
