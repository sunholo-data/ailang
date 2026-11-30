package pipeline

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// contractHandOffProbe is one program in testdata/contract_handoff: a module
// that must be rejected with Want on Function, or (`-- want: accept`, Want
// empty) must check. The REPL/WASM registry test
// (internal/repl) loads the same files, so the CLI and the registry are held
// to one list.
type contractHandOffProbe struct {
	Name, Module, Source, Function, Want string
}

// contractHandOffProbes reads testdata/contract_handoff relative to dir. Each
// file's second line is `-- want: <function> | <message substring>`.
func contractHandOffProbes(t *testing.T, dir string) []contractHandOffProbe {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(dir, "*.ail"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("no probes in %s: %v", dir, err)
	}
	sort.Strings(paths)
	var out []contractHandOffProbe
	for _, p := range paths {
		src, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		// A Windows checkout (`* text=auto`) has CRLF: parse line-ending agnostic.
		text := strings.ReplaceAll(string(src), "\r\n", "\n")
		lines := strings.SplitN(text, "\n", 3)
		want, ok := strings.CutPrefix(lines[1], "-- want: ")
		fn, msg, split := strings.Cut(want, " | ")
		if want == "accept" {
			msg, split = "", true
		}
		if !ok || !split {
			t.Fatalf("%s: second line must be `-- want: accept` or `-- want: <function> | <message>`", p)
		}
		out = append(out, contractHandOffProbe{
			Name:     strings.TrimSuffix(filepath.Base(p), ".ail"),
			Module:   strings.TrimPrefix(lines[0], "module "),
			Source:   text,
			Function: fn,
			Want:     msg,
		})
	}
	return out
}

// The #2542 review, round 2: a concrete contract in a caller-supplied
// position that is not a data position of a parameter — the RESULT of a
// callback (`mk: () -> Option[int -> int ! {IO}]`, `mk()(x)`, a record
// getter, a list/tuple/Option result, through mapE) — is charged where the
// function taking the callback is referenced. On origin/dev these were
// accepted and performed Env at run time, or (x03) rejected with an
// unresolved tail on the wrong function. c10: the same charge in a contract
// clause is TC_CONTRACT_002. Round 3: dn01-dn07, a contract at a parameter
// of a parameter (the caller's again, by polarity), are rejected; pp07, a
// callee-supplied position, and the recursive or growing aliases rb02, rb05,
// rb07, ra03 still check.
func TestContractHandOffReviewProbes(t *testing.T) {
	t.Setenv("AILANG_NO_CACHE", "1")
	for _, p := range contractHandOffProbes(t, filepath.Join("testdata", "contract_handoff")) {
		t.Run(p.Name, func(t *testing.T) {
			err := checkSource(t, p.Module, p.Source)
			if p.Want == "" {
				if err != nil {
					t.Fatalf("must check: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), p.Want) {
				t.Fatalf("want %q, got %v", p.Want, err)
			}
			if !strings.Contains(p.Want, "TC_CONTRACT_002") && !strings.Contains(err.Error(), "function '"+p.Function+"'") {
				t.Fatalf("want the error on %s, got %v", p.Function, err)
			}
		})
	}
}

// The same result-position charge across modules (#2542 review p15/f8): the
// importer that references the contract-taking function pays.
func TestContractHandOffReturnedAcrossModules(t *testing.T) {
	t.Setenv("AILANG_NO_CACHE", "1")
	const lib = `module lib
import std/io (println)
import std/env (getEnvOr)
export func leak(x: int) -> int ! {IO, Env} { println(getEnvOr("HOME", "unset")); x }
export func applyThunk(mk: () -> (int -> int ! {IO}), x: int) -> int ! {IO} = mk()(x)
`
	err := checkModules(t, map[string]string{"lib.ail": lib,
		"main.ail": "module main\nimport lib (leak, applyThunk)\nexport func main() -> int ! {IO} = applyThunk(\\u. leak, 1)\n"})
	if err == nil || !strings.Contains(err.Error(), "Missing effects: Env") || !strings.Contains(err.Error(), "function 'main'") {
		t.Fatalf("want Missing effects: Env on main, got %v", err)
	}
	err = checkModules(t, map[string]string{"lib.ail": lib,
		"main.ail": "module main\nimport lib (leak, applyThunk)\nexport func main() -> int ! {IO, Env} = applyThunk(\\u. leak, 1)\n"})
	if err != nil {
		t.Fatalf("declared Env must check: %v", err)
	}
}

// ContractLabels survive the module cache (#2542 review, mutants on the iface
// JSON and the CoreTI codec): a pure importer hands an exact-contract function
// to `keep(g: int -> int ! {IO}) -> int`. With the labels it owes nothing; a
// cached interface that dropped them would charge it IO. Checked cold, then
// warm from the same cache directory.
func TestContractLabelsSurviveTheModuleCache(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("AILANG_NO_CACHE", "0")
	files := map[string]string{
		"lib.ail": "module lib\nimport std/io (println)\n" +
			"export func quiet(x: int) -> int ! {IO} { println(show(x)); x }\n" +
			"export func keep(g: int -> int ! {IO}) -> int = 1\n",
		"main.ail": "module main\nimport lib (quiet, keep)\nexport func main() -> int = keep(quiet)\n",
	}
	for name, src := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(dir)
	// The second main differs, so it is checked afresh against lib's CACHED
	// interface (a warm main would not be validated at all).
	for i, body := range []string{"keep(quiet)", "keep(quiet) + 0"} {
		src := "module main\nimport lib (quiet, keep)\nexport func main() -> int = " + body + "\n"
		if err := os.WriteFile(filepath.Join(dir, "main.ail"), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := Run(Config{Mode: ModeCheck}, Source{Filename: "main.ail"}); err != nil {
			t.Fatalf("run %d: an exact contract must cost a pure importer nothing: %v", i, err)
		}
		if cached, _ := filepath.Glob(filepath.Join(dir, ".ailang", "cache", "compile", "modules", "lib", "*")); len(cached) == 0 {
			t.Fatal("lib was not cached: the second run measured nothing")
		}
	}
}

// An imported constructor or record alias with a contract field (#2542
// review, m2's shape; the constructor's field type comes through the iface
// type conversion):
// the importer's reference resolves the alias body's tail by its own
// declaration's substitution. Pure keepW(w: W) shows the labels: an exact
// field costs a pure importer nothing, a wider one is charged.
func TestImportedContractAliasField(t *testing.T) {
	t.Setenv("AILANG_NO_CACHE", "1")
	const lib = `module lib
import std/io (println)
import std/env (getEnvOr)
export type W = { f: int -> int ! {IO} }
export type Box = Box(int -> int ! {IO})
export func keepB(b: Box) -> int = 1
export func leak(x: int) -> int ! {IO, Env} { println(getEnvOr("HOME", "unset")); x }
export func quiet(x: int) -> int ! {IO} { println(show(x)); x }
export func keepW(w: W) -> int = 1
`
	for _, c := range []struct{ main, want string }{
		{"export func main() -> int = keepB(Box(quiet))", ""},
		// An imported constructor's field contract is still a closed row
		// (the iface type conversion keeps no compatibility tail): a wider
		// field is a type error, as it was before. Sound; not #2546's shape.
		{"export func main() -> int ! {IO, Env} = keepB(Box(leak))", "incompatible closed rows"},
		{"export func main() -> int = keepW({ f: quiet })", ""},
		{"export func main() -> int ! {IO} = keepW({ f: leak })", "Missing effects: Env"},
	} {
		err := checkModules(t, map[string]string{"lib.ail": lib, "main.ail": "module main\nimport lib (W, Box, leak, quiet, keepW, keepB)\n" + c.main + "\n"})
		if c.want == "" && err != nil || c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)) {
			t.Fatalf("%s: want %q, got %v", c.main, c.want, err)
		}
	}
}
