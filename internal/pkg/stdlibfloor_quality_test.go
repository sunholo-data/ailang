package pkg

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/stdlibhistory"
)

func TestQualityReportPUB027(t *testing.T) {
	m := &PackageManifest{
		Package: PackageInfo{
			Name:    "sunholo/observe",
			Version: "0.2.0",
			AILANG:  ">=0.54.18",
		},
	}
	m.Exports.Modules = []string{"observe/core"}

	t.Run("stale floor produces PUB027 gate in publisher and server modes", func(t *testing.T) {
		viols := []stdlibhistory.Violation{
			{
				Module:         "std/list",
				Name:           "nthOr",
				File:           "src/core.ail",
				Line:           14,
				Kind:           stdlibhistory.ViolationBeforeFloor,
				DeclaredFloor:  ">=0.54.18",
				Introduced:     "v0.60.3",
				SuggestedFloor: ">=0.60.3",
			},
		}
		for _, mode := range []QualityMode{ModePublisher, ModeServer} {
			r := BuildQualityReport(m, mode, QualityInputs{
				CompileOK:             true,
				CompileFiles:          1,
				StdlibFloorViolations: viols,
			}, false)
			if !r.HasGates() {
				t.Fatalf("mode %v: expected PUB027 gate, got none", mode)
			}
			found := false
			for _, g := range r.Gates {
				if g.Code == "PUB027" && strings.Contains(g.Msg, "v0.60.3") && strings.Contains(g.Msg, "nthOr") {
					found = true
				}
			}
			if !found {
				t.Errorf("mode %v: expected PUB027 gate naming v0.60.3 and nthOr, got %+v", mode, r.Gates)
			}
			if r.StdlibFloor == nil || r.StdlibFloor.SuggestedFloor != ">=0.60.3" || len(r.StdlibFloor.Violations) != 1 {
				t.Errorf("mode %v: unexpected StdlibFloor section: %+v", mode, r.StdlibFloor)
			}
			// Ensure JSON serialization includes stdlib_floor.
			raw, err := json.Marshal(r)
			if err != nil {
				t.Fatalf("json.Marshal: %v", err)
			}
			if !strings.Contains(string(raw), `"stdlib_floor"`) {
				t.Errorf("JSON missing stdlib_floor section: %s", string(raw))
			}
		}
	})

	t.Run("clean floor produces no PUB027 gate", func(t *testing.T) {
		r := BuildQualityReport(m, ModePublisher, QualityInputs{
			CompileOK:    true,
			CompileFiles: 1,
		}, false)
		for _, g := range r.Gates {
			if g.Code == "PUB027" {
				t.Errorf("unexpected PUB027 gate: %+v", g)
			}
		}
	})

	t.Run("unreleased embedded stdlib symbol gates by default and badges info with AILANG_DEV_STDLIB=1", func(t *testing.T) {
		viols := []stdlibhistory.Violation{
			{
				Module:        "std/math",
				Name:          "lgamma",
				File:          "src/core.ail",
				Line:          2,
				Kind:          stdlibhistory.ViolationUnknownSymbol,
				DeclaredFloor: ">=1.6.1",
			},
		}

		// Strict default (unset): hard PUB027 gate.
		t.Setenv(DevStdlibOverlayEnv, "")
		strictReport := BuildQualityReport(m, ModePublisher, QualityInputs{
			CompileOK:             true,
			CompileFiles:          1,
			StdlibFloorViolations: viols,
		}, false)
		if !hasCode(strictReport.Gates, "PUB027") {
			t.Fatalf("default mode: expected PUB027 gate for std/math.lgamma, got gates=%+v badges=%+v", strictReport.Gates, strictReport.Badges)
		}

		// Dev overlay: non-blocking info badge even under --strict.
		t.Setenv(DevStdlibOverlayEnv, "1")
		devReport := BuildQualityReport(m, ModePublisher, QualityInputs{
			CompileOK:             true,
			CompileFiles:          1,
			StdlibFloorViolations: viols,
		}, true)
		if hasCode(devReport.Gates, "PUB027") {
			t.Fatalf("dev mode: expected no PUB027 gate even with strict=true, got %+v", devReport.Gates)
		}
		foundInfo := false
		for _, b := range devReport.Badges {
			if b.Code == "PUB027" && b.Level == "info" && strings.Contains(b.Msg, "std/math.lgamma") && strings.Contains(b.Msg, DevStdlibOverlayEnv) {
				foundInfo = true
			}
		}
		if !foundInfo {
			t.Errorf("dev mode: expected info PUB027 badge naming std/math.lgamma and %s, got %+v", DevStdlibOverlayEnv, devReport.Badges)
		}
		if devReport.StdlibFloor == nil || len(devReport.StdlibFloor.Violations) != 0 {
			t.Errorf("dev mode: expected overlay symbol removed from blocking Violations, got %+v", devReport.StdlibFloor)
		}
	})
}
