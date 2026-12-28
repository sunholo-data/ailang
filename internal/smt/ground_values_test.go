package smt_test

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/pipeline"
	"github.com/sunholo-data/ailang/internal/runner"
	"github.com/sunholo-data/ailang/internal/smt"
	"github.com/sunholo-data/ailang/internal/verification"
)

// Ground-value agreement (M-VERIFY-RUNTIME-AGREEMENT M2). A proof is about the
// encoder's idea of an operation, so that idea has to be the runtime's. Each row
// of groundRows runs an operation on concrete inputs on the bytecode VM, then
// asks the verifier to prove that the result is the VM's answer. This is testing:
// it finds disagreements, and cannot show there are none.

// groundImports are the modules the rows use: whole under an alias, or by name.
var groundImports = []struct{ module, alias, names string }{
	{"std/string", "S", "substring startsWith endsWith charAt charCode toUpper toLower trim replace repeat stringToInt split chars join intToStr"},
	{"std/list", "L", "take drop nthOr headOr lastOr nth head last reverse foldl any all findIndex"},
	{"std/math", "M", "bitwiseOr shiftRightLogical floor ceil round absInt absFloat sqrt exp log sin cos pow PI E"},
	{"std/option", "", "getOrElse isSome isNone"},
	{"std/json", "", "encode decode js"},
	{"std/crypto", "", "sha256Hex"},
	{"std/xml", "", "escapeXml"},
}

// withImports is a module with the imports that code uses; every one costs
// compile time.
func withImports(module, code string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "module %s\n", module)
	for _, imp := range groundImports {
		if imp.alias != "" && regexp.MustCompile(`\b`+imp.alias+`\.`).MatchString(code) {
			fmt.Fprintf(&b, "import %s as %s\n", imp.module, imp.alias)
		}
		used := slices.DeleteFunc(strings.Fields(imp.names), func(n string) bool {
			return !regexp.MustCompile(`(^|[^.\w])` + n + `\(`).MatchString(code)
		})
		if len(used) > 0 {
			fmt.Fprintf(&b, "import %s (%s)\n", imp.module, strings.Join(used, ", "))
		}
	}
	return b.String() + "\n" + code
}

func (r groundRow) name() string { return r.op + " on " + strings.Join(r.params, ", ") }

func (r groundRow) signature() string {
	params := make([]string, len(r.params))
	for i, p := range r.params {
		params[i] = fmt.Sprintf("%c: %s", 'a'+i, p)
	}
	return fmt.Sprintf("(%s) -> %s", strings.Join(params, ", "), r.result)
}

// function is the operation as a function whose inputs are fixed to c.
func (r groundRow) function(name string, c []string, ensures string) string {
	requires := make([]string, len(c))
	for i, v := range c {
		requires[i] = fmt.Sprintf("%c == %s", 'a'+i, v)
	}
	return fmt.Sprintf("export pure func %s%s\n  requires { %s }\n  ensures { %s }\n{ %s }\n", name, r.signature(), strings.Join(requires, ", "), ensures, r.op)
}

func (r groundRow) cases() [][]string {
	out := [][]string{nil}
	for _, values := range r.in {
		var next [][]string
		for _, c := range out {
			for _, v := range values {
				next = append(next, append(slices.Clone(c), v))
			}
		}
		out = next
	}
	return out
}

// vmAnswers returns the VM's answer to each case as a literal, "" where the
// run stops with an error or the answer (NaN, an infinity) has no literal.
func (r groundRow) vmAnswers(t *testing.T, cases [][]string) []string {
	t.Helper()
	show := "show(op(%s))"
	if r.result == "string" {
		show = "encode(js(op(%s)))" // show leaves a string unquoted
	}
	out := make([]string, len(cases))
	for from := 0; from < len(cases); {
		prints := make([]string, 0, len(cases)-from)
		for _, c := range cases[from:] {
			prints = append(prints, fmt.Sprintf("  println("+show+")", strings.Join(c, ", ")))
		}
		src := fmt.Sprintf("pure func op%s { %s }\nexport func main() -> () ! {IO} {\n%s\n}\n", r.signature(), r.op, strings.Join(prints, ";\n"))
		code, stdout, stderr := runOnVM(t, withImports("run", src))
		if code != 0 && !strings.Contains(stderr, "execution failed") {
			t.Fatalf("%s did not run: %s", r.name(), stderr)
		}
		var lines []string
		if stdout != "" {
			lines = strings.Split(strings.TrimSuffix(stdout, "\n"), "\n")
		}
		if code == 0 && len(lines) != len(cases)-from || len(lines) > len(cases)-from {
			t.Fatalf("%s: %d answers to %d cases", r.name(), len(lines), len(cases)-from)
		}
		copy(out[from:], lines)
		from += len(lines) + code // past the case that stopped the run
	}
	for i, v := range out {
		switch {
		case r.result == "float" && strings.ContainsAny(v, "NI"):
			out[i] = ""
		case v == "-9223372036854775808":
			out[i] = minInt
		}
	}
	return out
}

func runOnVM(t *testing.T, src string) (code int, stdout, stderr string) {
	t.Helper()
	if err := os.WriteFile("run.ail", []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	outFile, errFile := createTemp(t, "stdout"), createTemp(t, "stderr")
	origOut, origErr := os.Stdout, os.Stderr
	func() {
		os.Stdout, os.Stderr = outFile, errFile
		defer func() { os.Stdout, os.Stderr = origOut, origErr }()
		code = runner.Run(t.Context(), runner.Options{Filename: "run.ail", Entry: "main", Caps: "IO", ArgsJSON: "null",
			Quiet: true, MaxRecursionDepth: 1000, BytecodeMode: true, StrictBytecode: true})
	}()
	read := func(f *os.File) string {
		defer f.Close()
		data, err := os.ReadFile(f.Name())
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	return code, read(outFile), read(errFile)
}

func createTemp(t *testing.T, name string) *os.File {
	t.Helper()
	f, err := os.Create(filepath.Join(t.TempDir(), name))
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func compileFunctions(t *testing.T, functions string) pipeline.Result {
	t.Helper()
	src := withImports("agree", functions)
	if err := os.WriteFile("agree.ail", []byte(src), 0o600); err != nil { // the loader reads it by module name
		t.Fatal(err)
	}
	return compileForVerify(t, "agree.ail", src)
}

func verifyFunctions(t *testing.T, functions []string, intModel string) map[string]smt.VerifyResult {
	t.Helper()
	out := make(map[string]smt.VerifyResult, len(functions))
	if len(functions) == 0 {
		return out
	}
	compiled := compileFunctions(t, strings.Join(functions, ""))
	for _, r := range verifyCompiled(t, compiled, smt.VerifyOptions{RecursiveDepth: 2, IntModel: intModel}).Results {
		out[r.Function] = r
	}
	return out
}

// check compares the verifier with the VM on every case and returns what is
// wrong, naming the operation and the input.
func (r groundRow) check(t *testing.T) (problems []string) {
	t.Helper()
	cases := r.cases()
	answers := r.vmAnswers(t, cases)
	other := map[string]string{"int": "0", "float": "0.0", "bool": "true", "string": `""`}[r.result]
	var functions []string
	for i, c := range cases {
		if v := answers[i]; v != "" {
			functions = append(functions, r.function(fmt.Sprintf("t%d", i), c, "result == "+v))
			continue
		}
		if other == "" {
			t.Fatalf("%s: a run on %v stops, and %s has no probe value", r.name(), c, r.result)
		}
		// An encoding that gives this case any value proves one of the two.
		functions = append(functions,
			r.function(fmt.Sprintf("is%d", i), c, "result == "+other),
			r.function(fmt.Sprintf("not%d", i), c, "result != "+other))
	}
	results := verifyFunctions(t, functions, "")
	report := func(i int, format string, args ...any) {
		problems = append(problems, fmt.Sprintf("%s: input (%s): ", r.name(), strings.Join(cases[i], ", "))+fmt.Sprintf(format, args...))
	}

	var disagree, undecided []int
	pastErrors := false
	for i := range cases {
		if answers[i] == "" {
			if results[fmt.Sprintf("is%d", i)].Status == "verified" || results[fmt.Sprintf("not%d", i)].Status == "verified" {
				pastErrors = true
				if !r.partial {
					report(i, "the VM gives no value, the verifier proves one")
				}
			}
			continue
		}
		switch res := results[fmt.Sprintf("t%d", i)]; res.Status {
		case "verified":
		case "counterexample":
			disagree = append(disagree, i)
		case "inconclusive", "skipped":
			undecided = append(undecided, i)
		default:
			report(i, "the VM gives %s, the verifier reports %q (%s)", answers[i], res.Status, res.Reason)
		}
	}
	if r.partial && !pastErrors {
		problems = append(problems, r.name()+": the encoding no longer gives a value where the VM stops; drop provesPastErrors")
	}
	if len(disagree) != r.overflow+r.rounding {
		for _, i := range disagree {
			report(i, "the VM gives %s, the verifier disagrees (counterexample)", answers[i])
		}
		problems = append(problems, fmt.Sprintf("%s: %d disagreements, want %d", r.name(), len(disagree), r.overflow+r.rounding))
	} else if r.overflow > 0 {
		// The model's own answer must come with the overflow warning, and must
		// not be provable once overflow counts as a violation.
		var negated []string
		for _, i := range disagree {
			negated = append(negated, r.function(fmt.Sprintf("t%d", i), cases[i], "result != "+answers[i]))
		}
		unbounded, int64Model := verifyFunctions(t, negated, ""), verifyFunctions(t, negated, verification.IntModelInt64)
		for _, i := range disagree {
			name := fmt.Sprintf("t%d", i)
			warned := slices.ContainsFunc(unbounded[name].Caveats, func(c smt.Caveat) bool { return c.Kind == smt.CaveatIntOverflow })
			if !warned {
				report(i, "the VM gives %s, the verifier proves it does not, with no overflow warning", answers[i])
			}
			if int64Model[name].Status == "verified" {
				report(i, "the VM gives %s, the verifier proves it does not under the int64 model", answers[i])
			}
		}
	}
	if len(undecided) > r.undecided {
		first := undecided[0]
		problems = append(problems, fmt.Sprintf("%s: %d undecided cases, want at most %d; the first is (%s): %s", r.name(), len(undecided), r.undecided,
			strings.Join(cases[first], ", "), results[fmt.Sprintf("t%d", first)].Reason))
	} else if len(undecided) < r.undecided {
		t.Logf("%s: only %d undecided cases, the row allows %d", r.name(), len(undecided), r.undecided)
	}
	return problems
}

// TST-VRA-01, TST-VRA-05
func TestVerifierAgreesWithVM(t *testing.T) {
	if !smt.Z3Available() {
		t.Skip("Z3 unavailable")
	}
	t.Chdir(t.TempDir())
	cases := 0
	for _, r := range groundRows {
		cases += len(r.cases())
		for _, p := range r.check(t) {
			t.Error(p)
		}
	}
	t.Logf("%d operations, %d inputs", len(groundRows), cases)
}

// TST-VRA-03: every encoder entry has a row that depends on it, shown by
// removing the entry, or a reason why not.
func TestEveryEncodedOperationHasAGroundRow(t *testing.T) {
	if !smt.Z3Available() {
		t.Skip("Z3 unavailable")
	}
	t.Chdir(t.TempDir())
	serial := regexp.MustCompile(`_\d+`) // generated names count up across runs
	covered := map[string]bool{}
	for _, r := range groundRows {
		var candidates []string
		for _, entry := range smt.EncodedOperations() {
			_, name, _ := strings.Cut(entry, ":")
			spelled := regexp.MustCompile(`(^|\W)` + regexp.QuoteMeta(name) + `\(`).MatchString(r.op)
			if !covered[entry] && (spelled || slices.Contains(r.covers, entry)) {
				candidates = append(candidates, entry)
			}
		}
		if len(candidates) == 0 {
			continue
		}
		cases := r.cases()
		compiled := compileFunctions(t, r.function("t", cases[len(cases)-1], "result == result"))
		outcome := func() string {
			res := verifyCompiled(t, compiled, smt.VerifyOptions{RecursiveDepth: 2, Verbose: true}).Results[0]
			return res.Status + res.Reason + serial.ReplaceAllString(res.SMTLib, "")
		}
		with := outcome()
		for _, entry := range candidates {
			table, name, _ := strings.Cut(entry, ":")
			smt.WithoutEncodedOperation(table, name, func() { covered[entry] = outcome() != with })
			if !covered[entry] && slices.Contains(r.covers, entry) {
				t.Errorf("%s says it covers %s, but gives the same result without it", r.name(), entry)
			}
		}
	}
	for _, entry := range smt.EncodedOperations() {
		switch reason := uncoveredOperations[entry]; {
		case !covered[entry] && reason == "":
			t.Errorf("%s is encoded, but no row of groundRows depends on it: add one, or a reason to uncoveredOperations", entry)
		case covered[entry] && reason != "":
			t.Errorf("%s has a row; remove it from uncoveredOperations", entry)
		}
	}
	for entry := range uncoveredOperations {
		if !slices.Contains(smt.EncodedOperations(), entry) {
			t.Errorf("uncoveredOperations names %s, which is not encoded", entry)
		}
	}
}

// TST-VRA-04: the check fails, naming operation and input, when an encoding is wrong.
func TestGroundCheckCatchesAWrongEncoding(t *testing.T) {
	if !smt.Z3Available() {
		t.Skip("Z3 unavailable")
	}
	t.Chdir(t.TempDir())
	startsWith, floatToInt, le := smt.StringBuiltinSpecial["_str_startsWith"], smt.NumericBuiltinSpecial["_float_to_int"], smt.BuiltinToSMTOp["le_Int"]
	defer func() {
		smt.StringBuiltinSpecial["_str_startsWith"], smt.NumericBuiltinSpecial["_float_to_int"], smt.BuiltinToSMTOp["le_Int"] = startsWith, floatToInt, le
	}()
	smt.StringBuiltinSpecial["_str_startsWith"] = smt.StringBuiltinSpec{Op: "str.prefixof"}
	smt.NumericBuiltinSpecial["_float_to_int"] = smt.NumericBuiltinSpec{Op: "to_int", Unary: true}
	smt.BuiltinToSMTOp["le_Int"] = "<"
	for _, tc := range []struct {
		row  groundRow
		want string
	}{
		{row("startsWith(a, b)", "string string", "bool", []string{`"abc"`}, []string{`"a"`}),
			`startsWith(a, b) on string, string: input ("abc", "a"): the VM gives true, the verifier disagrees`},
		{row("M.floatToInt(a)", "float", "int", []string{"-2.5"}), "input (-2.5): the VM gives -2, the verifier disagrees"},
		{row("le_Int(a, b)", "int int", "bool", []string{"1"}, []string{"1"}), "input (1, 1): the VM gives true, the verifier disagrees"},
	} {
		if got := strings.Join(tc.row.check(t), "\n"); !strings.Contains(got, tc.want) {
			t.Errorf("got %q, want it to contain %q", got, tc.want)
		}
	}
}
