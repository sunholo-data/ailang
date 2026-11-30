package runner

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/policy"
)

// The v1.0 caps contract (design_docs/implemented/v1_0_0/m-v1-caps-explicit-grant-authoritative.md):
// an explicit --caps list typed by a person is authoritative (one stderr note,
// runtime enforcement at first use); grants nobody chose here — auto, [bin]
// shims (--package-dir), --policy workers, the empty grant — keep the
// E_CAPS_MISSING pre-flight. Test Matrix rows are cited per case.
func TestCapsContract_ExplicitGrantAuthoritative(t *testing.T) {
	root := repoRootForM4Test(t)
	dir := t.TempDir()

	// Declares {IO, FS}. The FS op runs only when an argument asks for it, so one
	// entry exercises both "pure-IO path succeeds" and "first FS use fails".
	src := filepath.Join(dir, "multimode.ail")
	if err := os.WriteFile(src, []byte(`module multimode
import std/io (println)
import std/fs (fileExists)
export func main(mode: string) -> () ! {IO, FS} {
  println("IO_RAN");
  if mode == "fs" then {
    let _ = fileExists("nope.txt");
    println("FS_RAN")
  } else ()
}
`), 0o600); err != nil {
		t.Fatal(err)
	}
	run := func(mode, caps string, mut func(*Options)) (int, string, string) {
		return captureRunStreams(t, func() int {
			o := Options{
				Filename: src, Entry: "main", ArgsJSON: `"` + mode + `"`, Caps: caps,
				Quiet: true, Print: true, RelaxModules: true, StdlibPath: filepath.Join(root, "std"),
			}
			if mut != nil {
				mut(&o)
			}
			return Run(context.Background(), o)
		})
	}
	noteFor := func(stderr string) int { return strings.Count(stderr, "declares effects --caps does not grant: FS") }

	t.Run("row1 explicit narrow, pure-IO path runs with one note", func(t *testing.T) {
		rc, stdout, stderr := run("io", "IO", nil)
		if rc != 0 || !strings.Contains(stdout, "IO_RAN") {
			t.Fatalf("explicit --caps IO must run the IO path: rc=%d stdout=%q stderr=%q", rc, stdout, stderr)
		}
		if strings.Contains(stderr, "E_CAPS_MISSING") || noteFor(stderr) != 1 {
			t.Fatalf("want exactly one note naming FS and no E_CAPS_MISSING, got %q", stderr)
		}
	})
	t.Run("row1 explicit narrow, first FS use fails at runtime", func(t *testing.T) {
		rc, stdout, stderr := run("fs", "IO", nil)
		if rc == 0 {
			t.Fatalf("ungranted FS must fail at first use, got rc=0 stdout=%q", stdout)
		}
		if !strings.Contains(stdout, "IO_RAN") || strings.Contains(stdout, "FS_RAN") {
			t.Fatalf("IO before the FS op runs, nothing after it: stdout=%q stderr=%q", stdout, stderr)
		}
	})
	t.Run("row2 explicit --quiet suppresses the note", func(t *testing.T) {
		rc, _, stderr := run("io", "IO", func(o *Options) { o.ExplicitQuiet = true })
		if rc != 0 || noteFor(stderr) != 0 {
			t.Fatalf("rc=%d, note must be suppressed by explicit --quiet: %q", rc, stderr)
		}
	})
	t.Run("full explicit grant: no note", func(t *testing.T) {
		rc, _, stderr := run("fs", "IO,FS", nil)
		if rc != 0 || strings.Contains(stderr, "Note") {
			t.Fatalf("rc=%d stderr=%q", rc, stderr)
		}
	})
	t.Run("row5 shim-shaped narrow grant refused before any code runs", func(t *testing.T) {
		rc, stdout, stderr := run("io", "IO", func(o *Options) { o.PackageDir = dir })
		if rc == 0 || stdout != "" || !strings.Contains(stderr, "E_CAPS_MISSING") {
			t.Fatalf("shim must stay pre-flighted: rc=%d stdout=%q stderr=%q", rc, stdout, stderr)
		}
	})
	t.Run("row6 shim with the full row runs, no note", func(t *testing.T) {
		rc, _, stderr := run("io", "FS,IO", func(o *Options) { o.PackageDir = dir })
		if rc != 0 || strings.Contains(stderr, "Note") {
			t.Fatalf("rc=%d stderr=%q", rc, stderr)
		}
	})
	t.Run("row7 empty grant still refused", func(t *testing.T) {
		rc, stdout, stderr := run("io", "", nil)
		if rc == 0 || stdout != "" || !strings.Contains(stderr, "E_CAPS_MISSING") {
			t.Fatalf("empty grant must keep the refusal: rc=%d stdout=%q stderr=%q", rc, stdout, stderr)
		}
	})
	t.Run("policy worker grant stays pre-flighted", func(t *testing.T) {
		rc, stdout, stderr := run("io", "IO", func(o *Options) { o.Policy = &policy.Resolved{} })
		if rc == 0 || stdout != "" || !strings.Contains(stderr, "E_CAPS_MISSING") {
			t.Fatalf("a --policy grant is not chosen at the command line: rc=%d stdout=%q stderr=%q", rc, stdout, stderr)
		}
	})
}

func TestCapsContract_GrantChosenExplicitly(t *testing.T) {
	cases := []struct {
		name              string
		caps              string
		usedAuto, unchose bool
		want              bool
	}{
		{"explicit list", "IO", false, false, true},
		{"auto-resolved list", "FS,IO", true, false, false},
		{"shim or policy", "IO", false, true, false},
		{"empty", "", false, false, false},
		{"blank", "  ", false, false, false},
	}
	for _, tc := range cases {
		if got := grantChosenExplicitly(tc.caps, tc.usedAuto, tc.unchose); got != tc.want {
			t.Errorf("%s: grantChosenExplicitly(%q, auto=%v, unchosen=%v) = %v, want %v", tc.name, tc.caps, tc.usedAuto, tc.unchose, got, tc.want)
		}
	}
}
