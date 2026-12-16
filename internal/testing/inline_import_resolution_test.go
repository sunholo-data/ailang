package testing

import (
	"os"
	"path/filepath"
	"testing"
)

// Regression tests for inbox_1796924455122_a0:
// 1. Inline tests[...] rows referencing imported stdlib and sibling module functions
//    (e.g. std/json's jo/kv/js, sibling makeBox, aliased imports, both input and expected).
// 2. Top-level test "..." { ... } blocks resolving sibling module imports relative to
//    the project/package root (both inside a package with ailang.toml and outside one).

func TestInlineTestsResolveImportedStdlibAndSiblingFunctions(t *testing.T) {
	for _, withManifest := range []bool{false, true} {
		name := "no_manifest"
		if withManifest {
			name = "with_manifest"
		}
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			if withManifest {
				manifest := "[package]\nname = \"sunholo/repro_pkg\"\nversion = \"0.1.0\"\nedition = \"1\"\n"
				if err := os.WriteFile(filepath.Join(root, "ailang.toml"), []byte(manifest), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			reproDir := filepath.Join(root, "repro")
			if err := os.MkdirAll(reproDir, 0o755); err != nil {
				t.Fatal(err)
			}

			subSrc := `module repro/sub

export type Box = { x: int } deriving (Eq)

export pure func makeBox(n: int) -> Box = { x: n }
`
			if err := os.WriteFile(filepath.Join(reproDir, "sub.ail"), []byte(subSrc), 0o644); err != nil {
				t.Fatal(err)
			}

			mainSrc := `module repro/main_test_gaps

import std/json (Json, jo, kv, js, getString)
import std/option (getOrElse)
import repro/sub (Box, makeBox)

pure func defaultEmpty(s: string) -> string = s

export pure func extractName(j: Json) -> string tests [
  (jo([kv("name", js("beam"))]), "beam")
] {
  getOrElse(getString(j, "name"), "")
}

export pure func extractNameCluster(j: Json) -> string tests [
  (jo([kv("name", js("beam"))]), "beam")
] {
  defaultEmpty(getOrElse(getString(j, "name"), ""))
}

export pure func bumpBox(b: Box) -> Box tests [
  (makeBox(41), makeBox(42))
] {
  { x: b.x + 1 }
}

test "sibling module import in top-level test block" {
  makeBox(42) == { x: 42 }
}
`
			mainPath := filepath.Join(reproDir, "main_test_gaps.ail")
			if err := os.WriteFile(mainPath, []byte(mainSrc), 0o644); err != nil {
				t.Fatal(err)
			}

			t.Chdir(root)
			result := runTestsOnFile(t, filepath.Join("repro", "main_test_gaps.ail"), mainSrc)
			if result.FailedTests > 0 || result.PassedTests != 4 {
				t.Fatalf("expected 4 passed / 0 failed, got %d passed / %d failed; first error: %s",
					result.PassedTests, result.FailedTests, firstFailureError(result))
			}
		})
	}
}

func TestInlineTestsResolveAliasedImportedFunctions(t *testing.T) {
	dir := t.TempDir()
	src := `module aliased_inline

import std/json (Json, jo as makeObj, kv as pair, js as jstr, getString)
import std/option (getOrElse)

export pure func extractKey(j: Json) -> string tests [
  (makeObj([pair("k", jstr("ok"))]), "ok")
] {
  getOrElse(getString(j, "k"), "")
}
`
	path := filepath.Join(dir, "aliased_inline.ail")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	result := runTestsOnFile(t, "aliased_inline.ail", src)
	if result.FailedTests > 0 || result.PassedTests != 1 {
		t.Fatalf("expected 1 passed / 0 failed, got %d passed / %d failed; first error: %s",
			result.PassedTests, result.FailedTests, firstFailureError(result))
	}
}
