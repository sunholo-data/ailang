package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/pkg"
	"github.com/sunholo-data/ailang/internal/testutil"
)

// Both package scaffolds propose a licence the author can see, carry its text,
// and leave the sources open.
func TestInitScaffoldsStartWithALicence(t *testing.T) {
	bin := buildAilang(t)
	for kind, args := range map[string][]string{
		"package":          {"init", "package", "--name", "test/fresh-pkg"},
		"motoko-extension": {"init", "motoko-extension", "--name", "test/motoko_ext_fresh", "--output-dir", "."},
	} {
		for requested, want := range map[string]string{"": "Apache-2.0 (a starting choice)", "mit": "MIT"} {
			t.Run(kind+" "+requested, func(t *testing.T) {
				dir := t.TempDir()
				run := append([]string{}, args...)
				if kind == "motoko-extension" {
					run[len(run)-1] = "ext"
				}
				if requested != "" {
					run = append(run, "--license", requested)
				}
				out, stderr, exit := testutil.RunBounded(t, dir, 30*time.Second, bin, run...)
				if exit != 0 {
					t.Fatalf("exit %d\n%s\n%s", exit, out, stderr)
				}
				if !strings.Contains(out, "License: "+want) {
					t.Errorf("output does not name the licence %q:\n%s", want, out)
				}
				if kind == "motoko-extension" {
					dir = filepath.Join(dir, "ext")
				}
				_, err := os.Stat(filepath.Join(dir, "LICENSE"))
				if wrote := err == nil; wrote != (requested == "") {
					t.Errorf("LICENSE written = %v", wrote)
				}
				manifest, err := os.ReadFile(filepath.Join(dir, pkg.ManifestFile))
				if err != nil {
					t.Fatal(err)
				}
				if !strings.Contains(string(manifest), "# [attribution]") || strings.Contains(string(manifest), "\nsources") {
					t.Errorf("want [attribution] as a comment:\n%s", manifest)
				}

				// The scaffold is seen as the registry would see it.
				report, stderr, _ := testutil.RunBounded(t, dir, 60*time.Second, bin, "pkg", "quality", "--json", "--no-run", ".")
				var r pkg.QualityReport
				if err := json.Unmarshal([]byte(report), &r); err != nil {
					t.Fatalf("pkg quality: %v\n%s\n%s", err, report, stderr)
				}
				var codes []string
				for _, f := range append(r.Badges, r.Gates...) {
					if f.Code >= "PUB033" && f.Code <= "PUB039" {
						codes = append(codes, f.Code)
					}
				}
				expect := "PUB035"
				if requested != "" {
					expect = "PUB034 PUB035"
				}
				if got := strings.Join(codes, " "); got != expect {
					t.Errorf("licence findings %q, want %q", got, expect)
				}
			})
		}
	}
}

func TestInitRefusesABadLicenceAndWritesNothing(t *testing.T) {
	bin := buildAilang(t)
	for _, bad := range []string{"", "Apache 2"} {
		dir := t.TempDir()
		_, stderr, exit := testutil.RunBounded(t, dir, 30*time.Second, bin, "init", "package", "--name", "test/x", "--license", bad)
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		if exit == 0 || !strings.Contains(stderr, "--license") || len(entries) != 0 {
			t.Errorf("--license %q: exit %d, %d files left, %s", bad, exit, len(entries), stderr)
		}
	}
}

// `init <type> --help` printed the general help, which names no option.
func TestInitTypeHelpNamesItsOptions(t *testing.T) {
	bin := buildAilang(t)
	for _, kind := range []string{"package", "motoko-extension"} {
		dir := t.TempDir()
		out, stderr, exit := testutil.RunBounded(t, dir, 30*time.Second, bin, "init", kind, "--help")
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		if exit != 0 || !strings.Contains(out, "--license") || len(entries) != 0 {
			t.Errorf("init %s --help: exit %d, %d files left\n%s\n%s", kind, exit, len(entries), out, stderr)
		}
	}
}
