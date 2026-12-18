package main

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var updateSurfaceGolden = flag.Bool("update-surface-golden", false, "rewrite .surface-golden/error_codes.json from the registry")

// TestErrorCodeSurfaceGolden keeps .surface-golden/error_codes.json equal to
// the registry the published dist/error_codes.json is generated from.
func TestErrorCodeSurfaceGolden(t *testing.T) {
	records, err := parseErrorCodes(filepath.Join("..", "..", "internal", "errors", "codes.go"))
	if err != nil {
		t.Fatal(err)
	}
	want, err := renderErrorCodeSurface(records)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join("..", "..", errorCodeSurfacePath)
	if *updateSurfaceGolden {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, want, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v\nRun 'make freeze-surface' to generate it.", errorCodeSurfacePath, err)
	}
	if strings.ReplaceAll(string(got), "\r\n", "\n") != string(want) {
		t.Errorf("%s is stale: the error-code registry changed.\nRun 'make freeze-surface' and commit the result; "+
			"make check-stable-surface then says whether the change removes or recategorises a code.", errorCodeSurfacePath)
	}
}
