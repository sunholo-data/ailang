package pipeline

import (
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// The package being compiled (its manifest, module_prefix map and name) used
// to live in package-level variables set by tryLoadPackageResolver. Two
// compiles in one process (serve-api, the LSP, parallel tests) overwrote each
// other's, so one package's [effects].max could be checked against another's
// manifest. The nightly race job found it (2026-12-09, 12 race reports). Each
// run now carries its own packageContext.

const concurrentPkgSrc = `module m

import std/io (println)

export func hello() -> () ! {IO} = println("hi")
`

// writeCeilingPkg writes a one-file package whose [effects].max is maxEffects
// and returns its directory.
func writeCeilingPkg(t *testing.T, name, maxEffects string) string {
	t.Helper()
	dir := t.TempDir()
	mustWrite(t, dir, "ailang.toml", fmt.Sprintf("[package]\nname = %q\nversion = \"0.1.0\"\nedition = \"1\"\n\n[effects]\nmax = %s\n", name, maxEffects))
	mustWrite(t, dir, "m.ail", concurrentPkgSrc)
	return dir
}

func checkPkgAt(dir string) error {
	_, err := Run(Config{Mode: ModeCheck, RelaxModules: true, NoCache: true, PackageDir: dir}, Source{Filename: filepath.Join(dir, "m.ail")})
	return err
}

func TestPackageContext_ConcurrentCompilesKeepTheirOwnCeiling(t *testing.T) {
	allowed := writeCeilingPkg(t, "t/allowed", `["IO"]`)
	denied := writeCeilingPkg(t, "t/denied", `["Clock"]`)

	// Controls, sequentially: the fixtures mean what the concurrent run assumes.
	if err := checkPkgAt(allowed); err != nil {
		t.Fatalf("control: a package whose ceiling allows IO must pass; got %v", err)
	}
	if err := checkPkgAt(denied); err == nil || !strings.Contains(err.Error(), "IO") {
		t.Fatalf("control: a package whose ceiling forbids IO must fail naming IO; got %v", err)
	}

	const rounds = 8
	var wg sync.WaitGroup
	errs := make(chan string, 2*rounds)
	for i := 0; i < rounds; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			if err := checkPkgAt(allowed); err != nil {
				errs <- fmt.Sprintf("t/allowed (max IO) failed while t/denied compiled: %v", err)
			}
		}()
		go func() {
			defer wg.Done()
			if err := checkPkgAt(denied); err == nil {
				errs <- "t/denied (max Clock) passed while t/allowed compiled: its ceiling was read from the other package"
			}
		}()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Error(e)
	}
}
