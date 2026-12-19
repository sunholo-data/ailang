package pkg

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/testutil"
)

// Regression tests for #2442: direct root path dependencies are authoritative
// and must never be silently replaced by a transitive registry pin regardless
// of alphabetical / map iteration order.
func TestResolveDependencies_DirectPathOverridesTransitiveRegistry(t *testing.T) {
	cases := []struct {
		name          string
		registryPkg   string // direct registry dep A
		directPathPkg string // direct path dep B (also pinned transitively by A)
	}{
		{
			// Exact ordering from #2442: registry dep sorts before path dep.
			name:          "registry_before_path",
			registryPkg:   "sunholo/crew_core",
			directPathPkg: "sunholo/social_dynamics",
		},
		{
			// Reversed ordering: path dep sorts before registry dep.
			name:          "path_before_registry",
			registryPkg:   "sunholo/zeta_core",
			directPathPkg: "sunholo/alpha_dynamics",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()

			// Registry copy of B (0.4.0) with distinct source content.
			regBSrc := filepath.Join(root, "reg_b_src")
			writeManifest(t, regBSrc, `
[package]
name = "`+tc.directPathPkg+`"
version = "0.4.0"
edition = "1"
`)
			if err := os.WriteFile(filepath.Join(regBSrc, "lib.ail"), []byte("module reg/b\nexport func from() -> string = \"registry\"\n"), 0644); err != nil {
				t.Fatal(err)
			}
			regBTarball, err := CreateTarball(regBSrc)
			if err != nil {
				t.Fatalf("CreateTarball(reg B): %v", err)
			}

			// Registry package A (0.6.0) transitively pinning B = "0.4.0".
			regASrc := filepath.Join(root, "reg_a_src")
			writeManifest(t, regASrc, `
[package]
name = "`+tc.registryPkg+`"
version = "0.6.0"
edition = "1"

[dependencies]
"`+tc.directPathPkg+`" = "0.4.0"
`)
			if err := os.WriteFile(filepath.Join(regASrc, "core.ail"), []byte("module reg/a\n"), 0644); err != nil {
				t.Fatal(err)
			}
			regATarball, err := CreateTarball(regASrc)
			if err != nil {
				t.Fatalf("CreateTarball(reg A): %v", err)
			}

			// Local path copy of B (0.4.0) with DIFFERENT content than registry tarball.
			localBDir := filepath.Join(root, "packages", "social-dynamics")
			writeManifest(t, localBDir, `
[package]
name = "`+tc.directPathPkg+`"
version = "0.4.0"
edition = "1"
`)
			if err := os.WriteFile(filepath.Join(localBDir, "lib.ail"), []byte("module local/b\nexport func from() -> string = \"local\"\n"), 0644); err != nil {
				t.Fatal(err)
			}
			localBHash, err := ContentHash(localBDir)
			if err != nil {
				t.Fatalf("ContentHash(local B): %v", err)
			}

			indexJSON, _ := json.Marshal(RegistryIndex{
				Schema: "ailang.registry/v1",
				Packages: []IndexEntry{
					{Name: tc.registryPkg, Latest: "0.6.0", Versions: []string{"0.6.0"}},
					{Name: tc.directPathPkg, Latest: "0.4.0", Versions: []string{"0.4.0"}},
				},
			})
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/index.json":
					w.Header().Set("Content-Type", "application/json")
					_, _ = w.Write(indexJSON)
				case "/packages/" + tc.registryPkg + "/0.6.0/package.tar.gz":
					w.Header().Set("Content-Type", "application/gzip")
					_, _ = w.Write(regATarball)
				case "/packages/" + tc.directPathPkg + "/0.4.0/package.tar.gz":
					t.Errorf("registry tarball for %s was fetched even though root declares a direct path dep", tc.directPathPkg)
					w.Header().Set("Content-Type", "application/gzip")
					_, _ = w.Write(regBTarball)
				default:
					http.NotFound(w, r)
				}
			}))
			defer server.Close()

			t.Setenv("AILANG_REGISTRY", server.URL)
			fakeHome := filepath.Join(root, "fakehome")
			if err := os.MkdirAll(fakeHome, 0755); err != nil {
				t.Fatal(err)
			}
			testutil.SetHomeDir(t, fakeHome)

			// Root app depends on A via registry and B via local path.
			appDir := filepath.Join(root, "app")
			writeManifest(t, appDir, `
[package]
name = "sunholo/app"
version = "0.1.0"
edition = "1"

[dependencies]
"`+tc.registryPkg+`" = "0.6.0"
"`+tc.directPathPkg+`" = { path = "../packages/social-dynamics" }
`)
			manifest, err := LoadManifest(appDir)
			if err != nil {
				t.Fatalf("LoadManifest: %v", err)
			}

			lf, err := ResolveLock(manifest, appDir, "test")
			if err != nil {
				t.Fatalf("ResolveLock: %v", err)
			}
			if err := lf.Save(appDir); err != nil {
				t.Fatalf("Save lockfile: %v", err)
			}
			reloaded, err := LoadLockFile(appDir)
			if err != nil {
				t.Fatalf("LoadLockFile: %v", err)
			}

			var foundB *LockedPackage
			var foundA *LockedPackage
			for i := range reloaded.Packages {
				switch reloaded.Packages[i].Name {
				case tc.directPathPkg:
					foundB = &reloaded.Packages[i]
				case tc.registryPkg:
					foundA = &reloaded.Packages[i]
				}
			}
			if foundA == nil || foundA.Source != "registry" {
				t.Fatalf("expected %s locked from registry, got %+v", tc.registryPkg, foundA)
			}
			if foundB == nil {
				t.Fatalf("missing %s in lockfile: %+v", tc.directPathPkg, reloaded.Packages)
			}
			if foundB.Source != "path" {
				t.Fatalf("%s source = %q, want \"path\" (local path dep was shadowed by transitive registry pin)", tc.directPathPkg, foundB.Source)
			}
			if foundB.Path != "../packages/social-dynamics" {
				t.Errorf("%s path = %q, want \"../packages/social-dynamics\"", tc.directPathPkg, foundB.Path)
			}
			if foundB.ContentHash != localBHash {
				t.Errorf("%s content_hash = %q, want local hash %q", tc.directPathPkg, foundB.ContentHash, localBHash)
			}
		})
	}
}

func TestResolveDependencies_DirectPathOverridesTransitiveRegistry_VersionConflict(t *testing.T) {
	root := t.TempDir()

	regASrc := filepath.Join(root, "reg_a_src")
	writeManifest(t, regASrc, `
[package]
name = "sunholo/crew_core"
version = "0.6.0"
edition = "1"

[dependencies]
"sunholo/social_dynamics" = "0.4.0"
`)
	regATarball, err := CreateTarball(regASrc)
	if err != nil {
		t.Fatalf("CreateTarball(reg A): %v", err)
	}

	localBDir := filepath.Join(root, "packages", "social-dynamics")
	writeManifest(t, localBDir, `
[package]
name = "sunholo/social_dynamics"
version = "0.5.0"
edition = "1"
`)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/packages/sunholo/crew_core/0.6.0/package.tar.gz":
			w.Header().Set("Content-Type", "application/gzip")
			_, _ = w.Write(regATarball)
		default:
			t.Errorf("unexpected registry fetch: %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	t.Setenv("AILANG_REGISTRY", server.URL)
	fakeHome := filepath.Join(root, "fakehome")
	if err := os.MkdirAll(fakeHome, 0755); err != nil {
		t.Fatal(err)
	}
	testutil.SetHomeDir(t, fakeHome)

	appDir := filepath.Join(root, "app")
	writeManifest(t, appDir, `
[package]
name = "sunholo/app"
version = "0.1.0"
edition = "1"

[dependencies]
"sunholo/crew_core" = "0.6.0"
"sunholo/social_dynamics" = { path = "../packages/social-dynamics" }
`)
	manifest, err := LoadManifest(appDir)
	if err != nil {
		t.Fatalf("LoadManifest: %v", err)
	}

	_, err = ResolveDependencies(manifest, appDir)
	var conflictErr *VersionConflictError
	if !errors.As(err, &conflictErr) {
		t.Fatalf("expected *VersionConflictError, got %T: %v", err, err)
	}
	if conflictErr.Package != "sunholo/social_dynamics" {
		t.Errorf("conflict package = %q, want sunholo/social_dynamics", conflictErr.Package)
	}
	if !strings.Contains(conflictErr.Error(), "0.5.0") || !strings.Contains(conflictErr.Error(), "0.4.0") {
		t.Errorf("expected error to mention 0.5.0 and 0.4.0, got: %s", conflictErr.Error())
	}
}

func TestResolveDependencies_DirectPathOverridesLegacyRegistryPathDep(t *testing.T) {
	root := t.TempDir()

	// Registry package A has a legacy path dep on B.
	regASrc := filepath.Join(root, "reg_a_src")
	writeManifest(t, regASrc, `
[package]
name = "test/a"
version = "0.1.0"
edition = "1"

[dependencies]
"test/b" = { path = "../b" }
`)
	regATarball, err := CreateTarball(regASrc)
	if err != nil {
		t.Fatalf("CreateTarball(reg A): %v", err)
	}

	localBDir := filepath.Join(root, "local-b")
	writeManifest(t, localBDir, `
[package]
name = "test/b"
version = "0.2.0"
edition = "1"
`)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/packages/test/a/0.1.0/package.tar.gz":
			w.Header().Set("Content-Type", "application/gzip")
			_, _ = w.Write(regATarball)
		default:
			t.Errorf("unexpected registry fetch (should have used root path dep): %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	t.Setenv("AILANG_REGISTRY", server.URL)
	fakeHome := filepath.Join(root, "fakehome")
	if err := os.MkdirAll(fakeHome, 0755); err != nil {
		t.Fatal(err)
	}
	testutil.SetHomeDir(t, fakeHome)

	appDir := filepath.Join(root, "app")
	writeManifest(t, appDir, `
[package]
name = "test/app"
version = "1.0.0"
edition = "1"

[dependencies]
"test/a" = "0.1.0"
"test/b" = { path = "../local-b" }
`)
	manifest, err := LoadManifest(appDir)
	if err != nil {
		t.Fatalf("LoadManifest: %v", err)
	}

	resolved, err := ResolveDependencies(manifest, appDir)
	if err != nil {
		t.Fatalf("ResolveDependencies: %v", err)
	}
	var foundB *ResolvedPackage
	for i := range resolved {
		if resolved[i].Name == "test/b" {
			foundB = &resolved[i]
		}
	}
	if foundB == nil || foundB.Source != "path" || foundB.Path != "../local-b" {
		t.Fatalf("expected test/b resolved from ../local-b as path dep, got %+v", foundB)
	}
}
