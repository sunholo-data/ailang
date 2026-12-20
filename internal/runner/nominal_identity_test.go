package runner

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/pipeline"
	"github.com/sunholo-data/ailang/internal/runtime"
)

// M-V1-NOMINAL-TYPE-IDENTITY M2, run time: programs that use two same-named
// ADTs from different modules correctly must run on the evaluator and on the
// strict bytecode VM. h2 used to fail on the evaluator only ("ambiguous
// constructor T.A found in multiple modules") because both modules' factories
// were named make_T_A; they are now make_T_A@<module>.
func TestNominalIdentity_RunsOnBothEngines(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		entry string
		want  string
		// strict: the strict VM runs it (including h7-shaped programs with two
		// same-named ADTs of DIFFERENT constructors, #2260).
		strict bool
	}{
		{
			name: "v15 disjoint use", entry: "v15/main.ail", want: "a.B\nb.A hi\n", strict: true,
			files: map[string]string{
				"v15/a.ail": "module v15/a\nexport type T = A(int) | B\nexport pure func mk() -> T = B\n" +
					"export pure func desc(t: T) -> string = match t { A(n) => \"a.A ${show(n)}\", B => \"a.B\" }\n",
				"v15/b.ail": "module v15/b\nexport type T = B | C(string) | A(string)\nexport pure func mk() -> T = A(\"hi\")\n" +
					"export pure func desc(t: T) -> string = match t { B => \"b.B\", C(s) => \"b.C\", A(s) => \"b.A ${s}\" }\n",
				"v15/main.ail": "module v15/main\nimport std/io (println)\nimport v15/a as Ma (mk, desc)\nimport v15/b as Mb (mk, desc)\n" +
					"export func main() -> () ! {IO} { println(Ma.desc(Ma.mk())); println(Mb.desc(Mb.mk())) }\n",
			},
		},
		{
			name: "h2 qualified constructor next to an auto-imported twin", entry: "h2/main.ail", want: "7\n", strict: true,
			files: map[string]string{
				"h2/a.ail":    "module h2/a\nexport type T = A(int)\nexport pure func get(t: T) -> int = match t { A(n) => n }\n",
				"h2/b.ail":    "module h2/b\nexport type T = A(string)\nexport pure func getb(t: T) -> string = match t { A(s) => s }\n",
				"h2/main.ail": "module h2/main\nimport std/io (println)\nimport h2/b (getb)\nimport h2/a (A, get)\nexport func main() -> () ! {IO} = println(show(get(A(7))))\n",
			},
		},
		{
			name: "h7 different constructors", entry: "h7/main.ail", want: "a 1\nb x\n", strict: true,
			files: map[string]string{
				"h7/a.ail":    "module h7/a\nexport type T = A(int)\nexport pure func mk() -> T = A(1)\nexport pure func desc(t: T) -> string = match t { A(n) => \"a ${show(n)}\" }\n",
				"h7/b.ail":    "module h7/b\nexport type T = B(string)\nexport pure func mk() -> T = B(\"x\")\nexport pure func desc(t: T) -> string = match t { B(s) => \"b ${s}\" }\n",
				"h7/main.ail": "module h7/main\nimport std/io (println)\nimport h7/a as Ma (mk, desc)\nimport h7/b as Mb (mk, desc)\nexport func main() -> () ! {IO} { println(Ma.desc(Ma.mk())); println(Mb.desc(Mb.mk())) }\n",
			},
		},
		{
			name: "issue2260 nested tag eq across colliding adts", entry: "q/main.ail", want: "1,x,2\n", strict: true,
			files: map[string]string{
				"q/a.ail":    "module q/a\nexport type T = A(int)\nexport pure func mk() -> T = A(1)\nexport pure func mkN(n: int) -> T = A(n)\nexport pure func get(t: T) -> int = match t { A(n) => n }\nexport pure func getNested(xs: [T]) -> int = match xs { [A(n)] => n, _ => 0 }\n",
				"q/b.ail":    "module q/b\nexport type T = B(string)\nexport pure func mk() -> T = B(\"x\")\nexport pure func get(t: T) -> string = match t { B(s) => s }\n",
				"q/main.ail": "module q/main\nimport std/io (println)\nimport q/a as A\nimport q/b as B\nexport func main() -> () ! {IO} = println(\"${show(A.get(A.mk()))},${B.get(B.mk())},${show(A.getNested([A.mkN(2)]))}\")\n",
			},
		},
		{
			name: "issue2379 underscore boundary collision A_B.C vs A.B_C", entry: "lib/main.ail", want: "3:p4\n", strict: true,
			files: map[string]string{
				"lib/k.ail": "module lib/k\n" +
					"export type A_B = C({x: int, y: int}) | Z1\n" +
					"export type A = B_C({p: string}) | Z2\n" +
					"export pure func mk1(i: int) -> A_B = C({x: i, y: i + 1})\n" +
					"export pure func mk2(i: int) -> A = B_C({p: \"p${show(i)}\"})\n" +
					"export pure func d1(v: A_B) -> int = match v { C(r) => r.x + r.y, Z1 => 0 }\n" +
					"export pure func d2(v: A) -> string = match v { B_C(r) => r.p, Z2 => \"z\" }\n",
				"lib/main.ail": "module lib/main\n" +
					"import std/io (println)\n" +
					"import lib/k (mk1, mk2, d1, d2)\n" +
					"export func main() -> () ! {IO} = println(\"${show(d1(mk1(1)))}:${d2(mk2(4))}\")\n",
			},
		},
		{
			name: "issue2379 underscore in type name T0_0", entry: "probe.ail", want: "[4, 0]\n", strict: true,
			files: map[string]string{
				"probe.ail": "module probe\n" +
					"import std/io (println)\n" +
					"type T0_0 = Ka(int) | Kb\n" +
					"pure func f(t: T0_0) -> int = match t { Ka(n) => n, Kb => 0 }\n" +
					"export pure func summary() -> string = show([f(Ka(4)), f(Kb)])\n" +
					"export func main() -> () ! {IO} = println(summary())\n",
			},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			t.Chdir(root)
			for rel, src := range c.files {
				if err := os.MkdirAll(filepath.Dir(rel), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(rel, []byte(src), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			engines := []string{"eval"}
			if c.strict {
				engines = append(engines, "strict-bytecode")
			}
			runOnEngines(t, filepath.Join(root, c.entry), c.want, engines)
		})
	}
}

// runOnEngines compiles entry and runs its main on each engine ("eval",
// "strict-bytecode"), requiring stdout == want on every one.
func runOnEngines(t *testing.T, entry, want string, engines []string) {
	t.Helper()
	res, err := pipeline.Run(pipeline.Config{Mode: pipeline.ModeCheck, NoCache: true}, pipeline.Source{Filename: entry})
	if err != nil || len(res.Errors) > 0 {
		t.Fatalf("compile: %v %v", err, res.Errors)
	}
	for _, engine := range engines {
		var out bytes.Buffer
		rt := runtime.NewModuleRuntime(".")
		if res.DictReg != nil {
			rt.GetEvaluator().SetDictionaryRegistry(res.DictReg)
		}
		ctx := effects.NewEffContext(nil)
		ctx.Grant(effects.Capability{Name: "IO"})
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
		if out.String() != want {
			t.Fatalf("%s: stdout = %q, want %q", engine, out.String(), want)
		}
	}
}
