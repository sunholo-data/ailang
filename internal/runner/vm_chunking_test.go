package runner

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Issue #2315: 45 lets plus a 45-part string interpolation must compile and
// execute under `--bytecode --strict-bytecode` matching the evaluator.
func TestVMStringInterpolation45Parts_Parity(t *testing.T) {
	var b strings.Builder
	b.WriteString("module m/main\n")
	b.WriteString("import std/io (println)\n")
	b.WriteString("func build(base: int) -> string {\n")
	for i := 1; i <= 45; i++ {
		fmt.Fprintf(&b, "  let v%d = base + %d;\n", i, i)
	}
	b.WriteString("  \"")
	var wantParts []string
	for i := 1; i <= 45; i++ {
		if i > 1 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, "k%d=${v%d}", i, i)
		wantParts = append(wantParts, fmt.Sprintf("k%d=%d", i, 100+i))
	}
	b.WriteString("\"\n}\n")
	b.WriteString("export func main() -> () ! {IO} = println(build(100))\n")

	want := strings.Join(wantParts, ",") + "\n"

	root := t.TempDir()
	t.Chdir(root)
	if err := os.MkdirAll("m", 0o755); err != nil {
		t.Fatal(err)
	}
	entry := filepath.Join(root, "m", "main.ail")
	if err := os.WriteFile(entry, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	runOnEngines(t, entry, want, []string{"eval", "strict-bytecode"})
}

// Issue #2310: a 65-element list literal of nested function calls must compile
// and execute under `--bytecode --strict-bytecode` matching the evaluator.
func TestVMListLit65NestedCalls_Parity(t *testing.T) {
	var b strings.Builder
	b.WriteString("module m/main\n")
	b.WriteString("import std/io (println)\n")
	b.WriteString("func add2(a: int, b: int) -> int = a + b\n")
	b.WriteString("func wrap(x: int, y: int) -> int = add2(x, add2(y, 1))\n")
	b.WriteString("func buildList(base: int) -> [int] = [\n")
	var wantElems []string
	for i := 1; i <= 65; i++ {
		if i > 1 {
			b.WriteString(",\n")
		}
		fmt.Fprintf(&b, "  wrap(add2(base, %d), add2(%d, %d))", i, i, i*2)
		wantElems = append(wantElems, fmt.Sprintf("%d", (10+i)+(i+i*2)+1))
	}
	b.WriteString("\n]\n")
	b.WriteString("export func main() -> () ! {IO} = println(show(buildList(10)))\n")

	want := "[" + strings.Join(wantElems, ", ") + "]\n"

	root := t.TempDir()
	t.Chdir(root)
	if err := os.MkdirAll("m", 0o755); err != nil {
		t.Fatal(err)
	}
	entry := filepath.Join(root, "m", "main.ail")
	if err := os.WriteFile(entry, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	runOnEngines(t, entry, want, []string{"eval", "strict-bytecode"})
}

// Verify that chunked list literals (> listLitChunk) still evaluate element
// expressions strictly left-to-right when elements perform IO effects.
func TestVMListLitChunkedEvalOrder_Parity(t *testing.T) {
	var b strings.Builder
	b.WriteString("module m/main\n")
	b.WriteString("import std/io (println)\n")
	b.WriteString("func emit(n: int) -> int ! {IO} { println(show(n)); n }\n")
	b.WriteString("export func main() -> () ! {IO} {\n")
	b.WriteString("  let xs = [\n")
	var wantLines []string
	var wantElems []string
	for i := 1; i <= 25; i++ {
		if i > 1 {
			b.WriteString(",\n")
		}
		fmt.Fprintf(&b, "    emit(%d)", i)
		wantLines = append(wantLines, fmt.Sprintf("%d", i))
		wantElems = append(wantElems, fmt.Sprintf("%d", i))
	}
	b.WriteString("\n  ];\n")
	b.WriteString("  println(show(xs))\n")
	b.WriteString("}\n")

	want := strings.Join(wantLines, "\n") + "\n[" + strings.Join(wantElems, ", ") + "]\n"

	root := t.TempDir()
	t.Chdir(root)
	if err := os.MkdirAll("m", 0o755); err != nil {
		t.Fatal(err)
	}
	entry := filepath.Join(root, "m", "main.ail")
	if err := os.WriteFile(entry, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	runOnEngines(t, entry, want, []string{"eval", "strict-bytecode"})
}
