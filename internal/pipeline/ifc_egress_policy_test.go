package pipeline

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/pkg"
)

func TestEgressForbidCacheDigest_OwnPackageOnly(t *testing.T) {
	if _, ok := egressForbidCacheDigest(nil, "acme/app/main"); ok {
		t.Fatal("expected ok=false for nil packageContext")
	}
	emptyPC := newPackageContext(&pkg.PackageManifest{
		Package: pkg.PackageInfo{Name: "acme/app"},
	})
	if _, ok := egressForbidCacheDigest(emptyPC, "acme/app/main"); ok {
		t.Fatal("expected ok=false when egress_forbid is empty")
	}
	pc1 := newPackageContext(&pkg.PackageManifest{
		Package: pkg.PackageInfo{Name: "acme/app"},
		IFC:     pkg.IFCConfig{EgressForbid: []string{"pii", "doc_content"}},
	})
	d1, ok := egressForbidCacheDigest(pc1, "acme/app/main")
	if !ok {
		t.Fatal("expected ok=true for own-package module")
	}
	// Order-independent canonical digest.
	pc1Reordered := newPackageContext(&pkg.PackageManifest{
		Package: pkg.PackageInfo{Name: "acme/app"},
		IFC:     pkg.IFCConfig{EgressForbid: []string{"doc_content", "pii"}},
	})
	d1Reordered, _ := egressForbidCacheDigest(pc1Reordered, "acme/app/main")
	if d1 != d1Reordered {
		t.Fatalf("digest must be order-independent: %q vs %q", d1, d1Reordered)
	}
	// Non-own modules (stdlib and external deps) never receive the package's digest.
	if _, ok := egressForbidCacheDigest(pc1, "std/fs"); ok {
		t.Fatal("expected ok=false for std/ module")
	}
	if _, ok := egressForbidCacheDigest(pc1, "pkg/other/dep/mod"); ok {
		t.Fatal("expected ok=false for external dependency module")
	}
	// Intra-package sibling (pkg/<self>/...) IS an own-package module.
	if _, ok := egressForbidCacheDigest(pc1, "pkg/acme/app/sub"); !ok {
		t.Fatal("expected ok=true for intra-package pkg/<self>/ module")
	}
	// Changing policy changes the digest so warm cache misses.
	pc2 := newPackageContext(&pkg.PackageManifest{
		Package: pkg.PackageInfo{Name: "acme/app"},
		IFC:     pkg.IFCConfig{EgressForbid: []string{"pii"}},
	})
	d2, _ := egressForbidCacheDigest(pc2, "acme/app/main")
	if d2 == d1 {
		t.Fatalf("expected different digest when egress_forbid changes: %q == %q", d1, d2)
	}
}

func TestPipelineIFCEgressPolicy_EnforcedOptInAndCacheInvalidated(t *testing.T) {
	dir := t.TempDir()
	cacheDir := t.TempDir()
	t.Setenv("AILANG_CACHE_DIR", cacheDir)

	mainPath := filepath.Join(dir, "main.ail")
	mainSrc := `module acme/docapp/main
import std/fs (writeFile)

func getKey() -> string<apikey> ! {} { "sk-secret" }

export func leak() -> () ! {FS} {
  writeFile("/dev/null", getKey())
}
`
	if err := os.WriteFile(mainPath, []byte(mainSrc), 0o644); err != nil {
		t.Fatal(err)
	}

	writeManifest := func(ifcBlock string) {
		toml := "[package]\nname = \"acme/docapp\"\nversion = \"0.1.0\"\nedition = \"1\"\n\n[exports]\nmodules = [\"acme/docapp/main\"]\n" + ifcBlock
		if err := os.WriteFile(filepath.Join(dir, "ailang.toml"), []byte(toml), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	runCheck := func() error {
		_, err := Run(Config{
			DryLink:      true,
			RelaxModules: true,
			PackageDir:   dir,
		}, Source{
			Code:     mainSrc,
			Filename: mainPath,
		})
		return err
	}

	// 1. Without [ifc] egress_forbid: compiles cleanly and warms cache.
	writeManifest("")
	if err := runCheck(); err != nil {
		t.Fatalf("without [ifc] egress_forbid expected clean compile, got: %v", err)
	}

	// 2. Enabling [ifc] egress_forbid = ["apikey"] must NOT hit stale warm cache
	// and must fail with [ifc] egress_forbid violation.
	writeManifest("\n[ifc]\negress_forbid = [\"apikey\"]\n")
	err := runCheck()
	if err == nil {
		t.Fatal("with [ifc] egress_forbid = [\"apikey\"] expected compile error, got nil")
	}
	if !strings.Contains(err.Error(), "[ifc] egress_forbid") {
		t.Errorf("expected error mentioning [ifc] egress_forbid, got: %v", err)
	}
}

func TestPipelineIFCEgressPolicy_WrapperPublishesInferredForbid(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("AILANG_CACHE_DIR", t.TempDir())

	toml := `[package]
name = "acme/egresslib"
version = "0.1.0"
edition = "1"

[exports]
modules = ["acme/egresslib/sink"]

[ifc]
egress_forbid = ["doc_content"]
`
	if err := os.WriteFile(filepath.Join(dir, "ailang.toml"), []byte(toml), 0o644); err != nil {
		t.Fatal(err)
	}
	sinkPath := filepath.Join(dir, "sink.ail")
	sinkSrc := `module acme/egresslib/sink
import std/fs (writeFile)

export func persist(body: string) -> () ! {FS} {
  writeFile("/dev/null", body)
}
`
	if err := os.WriteFile(sinkPath, []byte(sinkSrc), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := Run(Config{
		DryLink:      true,
		RelaxModules: true,
		PackageDir:   dir,
	}, Source{
		Code:     sinkSrc,
		Filename: sinkPath,
	})
	if err != nil {
		t.Fatalf("compile wrapper failed: %v", err)
	}
	ifc := res.Interface
	if ifc == nil {
		for _, mod := range res.Modules {
			if mod != nil && mod.Iface != nil && mod.Iface.Exports["persist"] != nil {
				ifc = mod.Iface
				break
			}
		}
	}
	if ifc == nil {
		t.Fatalf("missing compiled interface for acme/egresslib/sink (modules=%d)", len(res.Modules))
	}
	item := ifc.Exports["persist"]
	if item == nil || item.IFC == nil || len(item.IFC.Params) != 1 {
		t.Fatalf("missing IFC export summary for persist: %+v", item)
	}
	if len(item.IFC.Params[0].Forbidden) != 1 || item.IFC.Params[0].Forbidden[0] != "doc_content" {
		t.Fatalf("expected persist.body to export inferred forbid [doc_content], got %v", item.IFC.Params[0].Forbidden)
	}
}
