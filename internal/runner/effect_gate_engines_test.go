package runner

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const effectGateProgram = `module effectgate
import std/zip (readEntry, createArchive)
import std/debug (log)

func rd() -> string ! {FS} = match readEntry("z.zip", "h.txt") { Ok(s) => s, Err(e) => "err ${e}" }

export func read(n: int) -> string ! {FS} = rd()
export func write(n: int) -> bool ! {FS} = match createArchive("new.zip", [{name: "a", content: "b"}]) { Ok(_) => true, Err(_) => false }
export func readTwice(n: int) -> string ! {FS @limit=1} { let a = rd(); let b = rd(); "${a}${b}" }
export func logOnce(n: int) -> int ! {Debug @limit=1} { log("noted"); n }
`

// The VM used to run a zip builtin without the FS capability and without a
// charge, and to charge Debug twice. internal/vm/effect_gate_test.go checks
// every builtin; this is the same through a whole run.
func TestEnginesEnforceCapabilitiesAndBudgetsAlike(t *testing.T) {
	t.Chdir(t.TempDir())
	f, err := os.Create("z.zip")
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	entry, err := zw.Create("h.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := entry.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	file, err := filepath.Abs("effectgate.ail")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(effectGateProgram), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		entry, caps, out, errOut string
	}{
		{entry: "read", caps: "FS", out: "hello\n"},
		{entry: "read", caps: "IO", errOut: "effect 'FS' requires capability"},
		{entry: "write", caps: "IO", errOut: "effect 'FS' requires capability"},
		{entry: "readTwice", caps: "FS", errOut: "effect 'FS' budget exhausted: semantic limit=1, used=1"},
		{entry: "logOnce", caps: "IO", out: "3\n"},
	} {
		var events []string
		for _, engine := range []Options{{}, {BytecodeMode: true, StrictBytecode: true}, {Evaluator: true}} {
			name := SelectEngine(engine, true).Reason
			opts := engine
			opts.Filename, opts.Entry, opts.Caps, opts.Quiet = file, tc.entry, tc.caps, true
			r := runWithDefault(t, true, opts)
			if r.out != tc.out || !strings.Contains(r.errOut, tc.errOut) || (r.code > 0) != (tc.errOut != "") {
				t.Errorf("%s --caps %s, %s: %+v, want output %q and error %q", tc.entry, tc.caps, name, r, tc.out, tc.errOut)
			}
			opts.EmitTrace = "jsonl"
			events = append(events, traceNoise.ReplaceAllString(runWithDefault(t, true, opts).out, ""))
		}
		if events[0] == "" || events[0] != events[1] || events[1] != events[2] {
			t.Errorf("%s --caps %s: the traces differ:\n%s", tc.entry, tc.caps, strings.Join(events, "\n--\n"))
		}
	}
	if _, err := os.Stat("new.zip"); !os.IsNotExist(err) {
		t.Errorf("a run without FS created new.zip (%v)", err)
	}
}
