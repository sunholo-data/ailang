package gatelint

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestProxyAudit_SelfTest proves the type-aware analyzer on checked-in
// positive fixtures covering all five #612 construction shapes plus negative
// controls (local Transport struct, non-http RoundTrip method, clean proxied
// transports, and test/testdata exclusions). Blinding or deleting any shape
// detector fails here, not silently.
func TestProxyAudit_SelfTest(t *testing.T) {
	findings, scanned, err := ProxyAudit(filepath.Join("testdata", "proxyaudit"))
	if err != nil {
		t.Fatal(err)
	}
	if scanned != 4 {
		t.Fatalf("scanned %d production files, want 4 (test files, testdata, and thirdparty are out of scope)", scanned)
	}
	var got []string
	for _, f := range findings {
		got = append(got, fmt.Sprintf("%s:%d:%s:%s", f.Path, f.Line, f.Func, f.Kind))
	}
	want := []string{
		// Shape 1 (dot import): dot-imported net/http.Transport
		"internal/dotfake/dot.go:6:dotImportLit:nil-proxy-literal",
		// Shape 1: aliased net/http import and cross-package type alias
		"internal/fake/aliased.go:10:aliased:nil-proxy-literal",
		"internal/fake/aliased.go:16:aliasedType:nil-proxy-literal",
		// Shape 2: new(http.Transport), new(alias), zero-value, and conditional Proxy
		"internal/fake/shapes.go:11:makeNew:new-transport",
		"internal/fake/shapes.go:12:makeNewAlias:new-transport",
		"internal/fake/shapes.go:13:makeZero:zero-transport",
		"internal/fake/shapes.go:20:makeNewCondProxy:new-transport",
		// Shape 3: post-construction .Transport = and .Proxy = nil assignments
		"internal/fake/shapes.go:29:postAssignLit:post-assign",
		"internal/fake/shapes.go:30:postAssignOpaque:post-assign",
		"internal/fake/shapes.go:33:clearProxyOnClone:proxy-nil-assign",
		"internal/fake/shapes.go:38:clearProxyOnLit:proxy-nil-assign",
		// Shape 4: transport-returning factories returning opaque external transports
		"internal/fake/shapes.go:49:opaqueTransportFactory:transport-factory",
		"internal/fake/shapes.go:50:opaqueRTFactory:transport-factory",
		// Shape 5: custom types implementing http.RoundTripper (pointer, value+alias, embedded)
		"internal/fake/shapes.go:58:customRT:custom-roundtripper",
		"internal/fake/shapes.go:62:valueRT:custom-roundtripper",
		"internal/fake/shapes.go:66:embeddedRT:custom-roundtripper",
		// Shape 1: bare and explicit Proxy: nil composite literals
		"internal/fake/transports.go:10::nil-proxy-literal",
		"internal/fake/transports.go:13:explicitNil:nil-proxy-literal",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("findings mismatch\ngot:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// TestProxyAudit_Repo (AC-M4.1 + #612): zero first-party production HTTP
// transports or custom RoundTripper implementations bypass the process proxy
// outside the reasoned exemption table — and every exemption still matches a
// real finding.
func TestProxyAudit_Repo(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	findings, scanned, err := ProxyAudit(root)
	if err != nil {
		t.Fatal(err)
	}
	if scanned < 1000 {
		t.Fatalf("scanned only %d production files; the repository root or walker scope is broken", scanned)
	}
	used := map[string]bool{}
	var bad []string
	for _, f := range findings {
		if _, ok := proxyAuditExemptions[f.Key()]; ok {
			used[f.Key()] = true
			continue
		}
		bad = append(bad, fmt.Sprintf("%s:%d (%s, %q): %s", f.Path, f.Line, f.Kind, f.Func, f.Detail))
	}
	for key := range proxyAuditExemptions {
		if !used[key] {
			bad = append(bad, fmt.Sprintf("stale exemption %q matches no finding; delete it", key))
		}
	}
	if len(bad) != 0 {
		t.Fatalf("proxy audit after scanning %d production files:\n%s", scanned, strings.Join(bad, "\n"))
	}
	t.Logf("scanned %d first-party production files; %d exempted finding(s)", scanned, len(used))
}

func TestProxyAudit_FailsLoudly(t *testing.T) {
	t.Run("no_scan_roots", func(t *testing.T) {
		if _, _, err := ProxyAudit(t.TempDir()); err == nil {
			t.Fatal("expected error when scan roots are absent, got nil")
		}
	})

	t.Run("uncompilable_package", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.MkdirAll(filepath.Join(dir, "internal", "broken"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/broken\n\ngo 1.24\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "internal", "broken", "bad.go"), []byte("package broken\nimport \"net/http\"\nvar _ = &http.Transport{\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, _, err := ProxyAudit(dir); err == nil {
			t.Fatal("expected loud error on uncompilable package, got nil")
		}
	})

	t.Run("exemption_reasons_non_empty", func(t *testing.T) {
		for key, reason := range proxyAuditExemptions {
			if strings.TrimSpace(reason) == "" {
				t.Errorf("exemption %q must carry a non-empty reason", key)
			}
		}
	})
}
