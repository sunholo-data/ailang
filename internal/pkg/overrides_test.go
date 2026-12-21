package pkg

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/testutil"
)

func TestOverrideManifestParsingAndValidation(t *testing.T) {
	t.Run("valid forms parse cleanly", func(t *testing.T) {
		dir := t.TempDir()
		writeManifest(t, dir, `
[package]
name = "stapledons/sim"
version = "0.1.0"
edition = "1"

[dependencies]
"sunholo/relativity" = "0.14.0"
"sunholo/local_lib"  = "0.4.0"

[overrides]
"sunholo/relativity" = "0.14.0"
"sunholo/celestial"  = { version = "0.7.0", reason = "  additive minor  " }
"sunholo/local_lib"  = { path = "../local_lib", reason = "local patch" }
"sunholo/auth"       = { git = "https://github.com/sunholo-data/ailang-packages", subdir = "packages/auth", rev = "abc123def" }
`)
		m, err := LoadManifest(dir)
		if err != nil {
			t.Fatalf("LoadManifest failed: %v", err)
		}
		if got := m.Overrides["sunholo/relativity"].Version; got != "0.14.0" {
			t.Errorf("relativity version = %q, want 0.14.0", got)
		}
		if got := m.Overrides["sunholo/celestial"].Reason; got != "additive minor" {
			t.Errorf("celestial reason = %q, want trimmed", got)
		}
		if !m.Overrides["sunholo/local_lib"].IsLocal() {
			t.Errorf("expected local_lib override to be local")
		}
		if !m.HasLocalOverrides() {
			t.Errorf("expected HasLocalOverrides() == true")
		}
		if got := m.LocalOverrideNames(); !reflect.DeepEqual(got, []string{"sunholo/auth", "sunholo/local_lib"}) {
			t.Errorf("LocalOverrideNames() = %v", got)
		}
	})

	invalid := []struct {
		name    string
		toml    string
		wantSub string
	}{
		{
			name: "bad package key",
			toml: `[package]
name = "acme/app"
version = "0.1.0"
edition = "1"
[overrides]
"badkey" = "0.2.0"`,
			wantSub: "OVR001",
		},
		{
			name: "non-exact caret version",
			toml: `[package]
name = "acme/app"
version = "0.1.0"
edition = "1"
[overrides]
"sunholo/relativity" = "^0.14.0"`,
			wantSub: "OVR001",
		},
		{
			name: "latest rejected",
			toml: `[package]
name = "acme/app"
version = "0.1.0"
edition = "1"
[overrides]
"sunholo/relativity" = "latest"`,
			wantSub: "OVR001",
		},
		{
			name: "multiple sources rejected",
			toml: `[package]
name = "acme/app"
version = "0.1.0"
edition = "1"
[overrides]
"sunholo/relativity" = { version = "0.14.0", path = "../rel" }`,
			wantSub: "OVR001",
		},
		{
			name: "empty override rejected",
			toml: `[package]
name = "acme/app"
version = "0.1.0"
edition = "1"
[overrides]
"sunholo/relativity" = { reason = "oops" }`,
			wantSub: "OVR001",
		},
		{
			name: "git without tag or rev",
			toml: `[package]
name = "acme/app"
version = "0.1.0"
edition = "1"
[overrides]
"sunholo/auth" = { git = "https://example.com/repo.git" }`,
			wantSub: "OVR001",
		},
		{
			name: "git leading dash rejected",
			toml: `[package]
name = "acme/app"
version = "0.1.0"
edition = "1"
[overrides]
"sunholo/auth" = { git = "https://example.com/repo.git", rev = "--upload-pack=bad" }`,
			wantSub: "OVR001",
		},
		{
			name: "contradictory direct version",
			toml: `[package]
name = "acme/app"
version = "0.1.0"
edition = "1"
[dependencies]
"sunholo/relativity" = "0.14.0"
[overrides]
"sunholo/relativity" = "0.12.0"`,
			wantSub: "OVR001",
		},
		{
			name: "contradictory direct path dep",
			toml: `[package]
name = "acme/app"
version = "0.1.0"
edition = "1"
[dependencies]
"sunholo/relativity" = { path = "../rel" }
[overrides]
"sunholo/relativity" = "0.14.0"`,
			wantSub: "OVR001",
		},
	}

	for _, tc := range invalid {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			writeManifest(t, dir, tc.toml)
			_, err := LoadManifest(dir)
			if err == nil || !strings.Contains(err.Error(), tc.wantSub) {
				t.Fatalf("expected error containing %q, got %v", tc.wantSub, err)
			}
		})
	}
}

type mockRegistryPkg struct {
	name    string
	version string
	toml    string
	files   map[string]string
}

func startMockOverrideRegistry(t *testing.T, root string, pkgs []mockRegistryPkg) string {
	t.Helper()
	tarballs := make(map[string][]byte)
	entriesByName := make(map[string]*IndexEntry)

	for _, p := range pkgs {
		srcDir := filepath.Join(root, "src", strings.ReplaceAll(p.name, "/", "_")+"_"+p.version)
		writeManifest(t, srcDir, p.toml)
		for rel, content := range p.files {
			full := filepath.Join(srcDir, rel)
			if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		tb, err := CreateTarball(srcDir)
		if err != nil {
			t.Fatalf("CreateTarball(%s@%s): %v", p.name, p.version, err)
		}
		key := "/packages/" + p.name + "/" + p.version + "/package.tar.gz"
		tarballs[key] = tb
		e, ok := entriesByName[p.name]
		if !ok {
			e = &IndexEntry{Name: p.name, Latest: p.version}
			entriesByName[p.name] = e
		}
		e.Versions = append(e.Versions, p.version)
		e.Latest = p.version
	}

	var index RegistryIndex
	index.Schema = "ailang.registry/v1"
	for _, e := range entriesByName {
		index.Packages = append(index.Packages, *e)
	}
	indexJSON, _ := json.Marshal(index)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/index.json" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(indexJSON)
			return
		}
		if tb, ok := tarballs[r.URL.Path]; ok {
			w.Header().Set("Content-Type", "application/gzip")
			_, _ = w.Write(tb)
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)

	t.Setenv("AILANG_REGISTRY", srv.URL)
	fakeHome := filepath.Join(root, "fakehome")
	if err := os.MkdirAll(fakeHome, 0o755); err != nil {
		t.Fatal(err)
	}
	testutil.SetHomeDir(t, fakeHome)
	return srv.URL
}

func TestResolveOverrides_DiamondBumpAndLockfileRoundTrip(t *testing.T) {
	root := t.TempDir()
	startMockOverrideRegistry(t, root, []mockRegistryPkg{
		{
			name:    "sunholo/relativity",
			version: "0.12.0",
			toml: `[package]
name = "sunholo/relativity"
version = "0.12.0"
edition = "1"
`,
			files: map[string]string{"core.ail": "module sunholo/relativity/core\nexport pure func v() -> string = \"0.12\"\n"},
		},
		{
			name:    "sunholo/relativity",
			version: "0.14.0",
			toml: `[package]
name = "sunholo/relativity"
version = "0.14.0"
edition = "1"
`,
			files: map[string]string{"core.ail": "module sunholo/relativity/core\nexport pure func v() -> string = \"0.14\"\n"},
		},
		{
			name:    "sunholo/observe",
			version: "0.2.0",
			toml: `[package]
name = "sunholo/observe"
version = "0.2.0"
edition = "1"

[dependencies]
"sunholo/relativity" = "0.12.0"
`,
			files: map[string]string{"obs.ail": "module sunholo/observe/obs\n"},
		},
	})

	// Without [overrides]: must fail with VersionConflictError containing copy-pasteable stanza.
	appDirNoOv := filepath.Join(root, "app_no_ov")
	writeManifest(t, appDirNoOv, `
[package]
name = "stapledons/sim"
version = "0.1.0"
edition = "1"

[dependencies]
"sunholo/relativity" = "0.14.0"
"sunholo/observe"    = "0.2.0"
`)
	mNoOv, err := LoadManifest(appDirNoOv)
	if err != nil {
		t.Fatal(err)
	}
	_, err = ResolveDependencies(mNoOv, appDirNoOv)
	var vce *VersionConflictError
	if !errors.As(err, &vce) {
		t.Fatalf("expected VersionConflictError without [overrides], got %v", err)
	}
	if !strings.Contains(err.Error(), "[overrides]") || !strings.Contains(err.Error(), `"sunholo/relativity" = "0.14.0"`) {
		t.Errorf("VersionConflictError should suggest copy-pasteable [overrides] stanza, got:\n%s", err.Error())
	}

	// With [overrides]: resolves #2687 cleanly with zero warnings, verifies content_hash, round-trips ailang.lock/v1.
	appDir := filepath.Join(root, "app")
	writeManifest(t, appDir, `
[package]
name = "stapledons/sim"
version = "0.1.0"
edition = "1"

[dependencies]
"sunholo/relativity" = "0.14.0"
"sunholo/observe"    = "0.2.0"

[overrides]
"sunholo/relativity" = { version = "0.14.0", reason = "additive minor; observe@0.2.0 still pins 0.12.0" }
`)
	m, err := LoadManifest(appDir)
	if err != nil {
		t.Fatal(err)
	}
	var warnings []ResolveWarning
	resolved, err := ResolveDependenciesWithOptions(m, appDir, nil, ResolveOptions{
		OnWarning: func(w ResolveWarning) { warnings = append(warnings, w) },
	})
	if err != nil {
		t.Fatalf("ResolveDependenciesWithOptions failed: %v", err)
	}
	if len(warnings) != 0 {
		t.Fatalf("expected no warnings for additive 0.12.0 -> 0.14.0 override, got %+v", warnings)
	}

	lf := NewLockFile(LockedFromResolved(resolved), "test")
	if lf.Schema != LockFileSchema {
		t.Fatalf("schema = %q, want %q", lf.Schema, LockFileSchema)
	}
	if err := lf.Save(appDir); err != nil {
		t.Fatalf("Save failed: %v", err)
	}
	loaded, err := LoadLockFile(appDir)
	if err != nil {
		t.Fatalf("LoadLockFile failed: %v", err)
	}
	relPkg, ok := loaded.FindPackage("sunholo/relativity")
	if !ok {
		t.Fatalf("sunholo/relativity missing from lockfile")
	}
	if relPkg.Version != "0.14.0" {
		t.Errorf("version = %q, want 0.14.0", relPkg.Version)
	}
	wantPins := []string{"sunholo/observe@0.2.0->0.12.0"}
	if !reflect.DeepEqual(relPkg.OverriddenFrom, wantPins) {
		t.Errorf("overridden_from = %v, want %v", relPkg.OverriddenFrom, wantPins)
	}
	if relPkg.OverrideReason != "additive minor; observe@0.2.0 still pins 0.12.0" {
		t.Errorf("override_reason = %q", relPkg.OverrideReason)
	}

	// content_hash validation must succeed unmodified.
	if err := loaded.ValidateContentHashesFrom(appDir); err != nil {
		t.Fatalf("ValidateContentHashesFrom failed: %v", err)
	}

	// CheckLock reports no drift on current lock.
	drift, err := CheckLock(appDir)
	if err != nil || len(drift) != 0 {
		t.Fatalf("CheckLock = (%v, %v), want empty", drift, err)
	}

	// Mutating overridden_from or override_reason must be caught by LockDrift.
	drifted := *loaded
	drifted.Packages = append([]LockedPackage(nil), loaded.Packages...)
	for i := range drifted.Packages {
		if drifted.Packages[i].Name == "sunholo/relativity" {
			drifted.Packages[i].OverrideReason = "stale reason"
			drifted.Packages[i].OverriddenFrom = nil
		}
	}
	d := LockDrift(&drifted, loaded)
	if len(d) != 2 {
		t.Fatalf("expected 2 drift lines (override_reason + overridden_from), got %v", d)
	}
}

func TestResolveOverrides_CrossVersionLocalPath(t *testing.T) {
	root := t.TempDir()
	startMockOverrideRegistry(t, root, []mockRegistryPkg{
		{
			name:    "sunholo/observe",
			version: "0.2.0",
			toml: `[package]
name = "sunholo/observe"
version = "0.2.0"
edition = "1"

[dependencies]
"sunholo/social_dynamics" = "0.4.0"
`,
			files: map[string]string{"obs.ail": "module sunholo/observe/obs\n"},
		},
	})

	localDir := filepath.Join(root, "social_dynamics")
	writeManifest(t, localDir, `
[package]
name = "sunholo/social_dynamics"
version = "0.4.1"
edition = "1"
`)
	if err := os.WriteFile(filepath.Join(localDir, "lib.ail"), []byte("module local/sd\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	wantHash, err := ContentHash(localDir)
	if err != nil {
		t.Fatal(err)
	}

	appDir := filepath.Join(root, "app")
	writeManifest(t, appDir, `
[package]
name = "acme/app"
version = "0.1.0"
edition = "1"

[dependencies]
"sunholo/observe" = "0.2.0"

[overrides]
"sunholo/social_dynamics" = { path = "../social_dynamics", reason = "testing local patch" }
`)
	m, err := LoadManifest(appDir)
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := ResolveDependencies(m, appDir)
	if err != nil {
		t.Fatalf("ResolveDependencies failed: %v", err)
	}
	lf := NewLockFile(LockedFromResolved(resolved), "test")
	lp, ok := lf.FindPackage("sunholo/social_dynamics")
	if !ok {
		t.Fatalf("sunholo/social_dynamics missing from lockfile")
	}
	if lp.Source != "path" || lp.Version != "0.4.1" || lp.ContentHash != wantHash {
		t.Fatalf("unexpected locked entry: %+v (want hash %s)", lp, wantHash)
	}
	if !reflect.DeepEqual(lp.OverriddenFrom, []string{"sunholo/observe@0.2.0->0.4.0"}) {
		t.Errorf("overridden_from = %v", lp.OverriddenFrom)
	}
	if err := lf.ValidateContentHashesFrom(appDir); err != nil {
		t.Fatalf("ValidateContentHashesFrom failed: %v", err)
	}
}

func TestResolveOverrides_WarningsOVR002AndOVR003(t *testing.T) {
	root := t.TempDir()
	startMockOverrideRegistry(t, root, []mockRegistryPkg{
		{
			name:    "sunholo/leaf",
			version: "2.0.0",
			toml: `[package]
name = "sunholo/leaf"
version = "2.0.0"
edition = "1"
`,
			files: map[string]string{"leaf.ail": "module sunholo/leaf/l\n"},
		},
		{
			name:    "sunholo/leaf",
			version: "0.10.0",
			toml: `[package]
name = "sunholo/leaf"
version = "0.10.0"
edition = "1"
`,
			files: map[string]string{"leaf.ail": "module sunholo/leaf/l\n"},
		},
		{
			name:    "sunholo/mid",
			version: "0.1.0",
			toml: `[package]
name = "sunholo/mid"
version = "0.1.0"
edition = "1"

[dependencies]
"sunholo/leaf" = "1.0.0"

[overrides]
"sunholo/ignored" = "0.9.9"
`,
			files: map[string]string{"mid.ail": "module sunholo/mid/m\n"},
		},
	})

	runCase := func(t *testing.T, overrideVer string, wantCodes ...string) {
		t.Helper()
		appDir := t.TempDir()
		writeManifest(t, appDir, `
[package]
name = "acme/app"
version = "0.1.0"
edition = "1"

[dependencies]
"sunholo/mid" = "0.1.0"

[overrides]
"sunholo/leaf"   = "`+overrideVer+`"
"sunholo/unused" = "0.1.0"
`)
		m, err := LoadManifest(appDir)
		if err != nil {
			t.Fatal(err)
		}
		var warnings []ResolveWarning
		if _, err := ResolveDependenciesWithOptions(m, appDir, nil, ResolveOptions{
			OnWarning: func(w ResolveWarning) { warnings = append(warnings, w) },
		}); err != nil {
			t.Fatalf("ResolveDependenciesWithOptions failed: %v", err)
		}
		for _, want := range wantCodes {
			found := false
			for _, w := range warnings {
				if w.Code == want {
					found = true
					break
				}
			}
			if !found {
				t.Errorf("expected warning code %s, got %+v", want, warnings)
			}
		}
	}

	t.Run("major bump emits OVR002 and OVR003 for ignored and stale", func(t *testing.T) {
		runCase(t, "2.0.0", "OVR002", "OVR003")
	})
	t.Run("downgrade emits OVR002", func(t *testing.T) {
		// Downgrade test: 1.0.0 -> 0.10.0 (both major jump and downgrade).
		if w := checkOverrideCompat("sunholo/leaf", "sunholo/mid", "0.12.0", "0.10.0"); w == nil || w.Code != "OVR002" || !strings.Contains(w.Message, "downgrades") {
			t.Fatalf("expected OVR002 downgrade warning, got %+v", w)
		}
		if w := checkOverrideCompat("sunholo/leaf", "sunholo/mid", "dev", "0.10.0"); w != nil {
			t.Fatalf("expected sentinel version to be ignored, got %+v", w)
		}
		runCase(t, "0.10.0", "OVR002", "OVR003")
	})
}

func TestResolveOverrides_TransitiveOverrideNotApplied(t *testing.T) {
	root := t.TempDir()
	startMockOverrideRegistry(t, root, []mockRegistryPkg{
		{
			name:    "sunholo/leaf",
			version: "0.1.0",
			toml: `[package]
name = "sunholo/leaf"
version = "0.1.0"
edition = "1"
`,
			files: map[string]string{"leaf.ail": "module sunholo/leaf/l\n"},
		},
		{
			name:    "sunholo/leaf",
			version: "0.2.0",
			toml: `[package]
name = "sunholo/leaf"
version = "0.2.0"
edition = "1"
`,
			files: map[string]string{"leaf.ail": "module sunholo/leaf/l\n"},
		},
		{
			name:    "sunholo/mid",
			version: "0.1.0",
			toml: `[package]
name = "sunholo/mid"
version = "0.1.0"
edition = "1"

[dependencies]
"sunholo/leaf" = "0.2.0"

[overrides]
"sunholo/leaf" = "0.2.0"
`,
			files: map[string]string{"mid.ail": "module sunholo/mid/m\n"},
		},
	})

	appDir := filepath.Join(root, "app")
	writeManifest(t, appDir, `
[package]
name = "acme/app"
version = "0.1.0"
edition = "1"

[dependencies]
"sunholo/mid"  = "0.1.0"
"sunholo/leaf" = "0.1.0"
`)
	m, err := LoadManifest(appDir)
	if err != nil {
		t.Fatal(err)
	}
	var warnings []ResolveWarning
	_, err = ResolveDependenciesWithOptions(m, appDir, nil, ResolveOptions{
		OnWarning: func(w ResolveWarning) { warnings = append(warnings, w) },
	})
	var vce *VersionConflictError
	if !errors.As(err, &vce) {
		t.Fatalf("expected VersionConflictError when only transitive dep sets [overrides], got %v", err)
	}
	foundOVR003 := false
	for _, w := range warnings {
		if w.Code == "OVR003" && strings.Contains(w.Message, "sunholo/mid") {
			foundOVR003 = true
		}
	}
	if !foundOVR003 {
		t.Errorf("expected OVR003 warning for ignored non-root override, got %+v", warnings)
	}
}

func TestQualityReportPUB028(t *testing.T) {
	t.Run("local path override triggers PUB028 hard gate", func(t *testing.T) {
		m := qualityManifest("experimental", []string{})
		m.Overrides = map[string]Override{
			"sunholo/relativity": {Path: "../relativity"},
		}
		r := BuildQualityReport(m, ModePublisher, cleanInputs(), false)
		if !hasCode(r.Gates, "PUB028") {
			t.Fatalf("expected PUB028 gate for path override, got gates=%+v badges=%+v", r.Gates, r.Badges)
		}
	})

	t.Run("git override triggers PUB028 hard gate", func(t *testing.T) {
		m := qualityManifest("experimental", []string{})
		m.Overrides = map[string]Override{
			"sunholo/auth": {Git: "https://example.com/repo.git", Rev: "abc123"},
		}
		r := BuildQualityReport(m, ModeServer, cleanInputs(), false)
		if !hasCode(r.Gates, "PUB028") {
			t.Fatalf("expected PUB028 gate for git override, got gates=%+v badges=%+v", r.Gates, r.Badges)
		}
	})

	t.Run("version-only override emits PUB028 warning badge", func(t *testing.T) {
		m := qualityManifest("experimental", []string{})
		m.Overrides = map[string]Override{
			"sunholo/relativity": {Version: "0.14.0"},
		}
		r := BuildQualityReport(m, ModePublisher, cleanInputs(), false)
		if hasCode(r.Gates, "PUB028") {
			t.Fatalf("did not expect PUB028 hard gate for version-only override, got gates=%+v", r.Gates)
		}
		if !hasCode(r.Badges, "PUB028") {
			t.Fatalf("expected PUB028 warn badge for version-only override, got badges=%+v", r.Badges)
		}
	})
}

func TestLockFileWithoutOverridesOmitsFields(t *testing.T) {
	lf := NewLockFile([]LockedPackage{{
		Name:        "sunholo/clean",
		Version:     "0.1.0",
		ContentHash: "sha256:abc",
		Source:      "registry",
		Effects:     []string{},
		Exports:     []string{},
	}}, "test")
	data, err := json.Marshal(lf)
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	if strings.Contains(s, "overridden_from") || strings.Contains(s, "override_reason") {
		t.Fatalf("lockfile without overrides must omit override fields, got: %s", s)
	}
}
