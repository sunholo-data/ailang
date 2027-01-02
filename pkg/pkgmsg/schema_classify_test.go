package pkgmsg

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

func baseEnvelope(kind PackageMessageKind) *PackageMessageEnvelope {
	return &PackageMessageEnvelope{
		Schema:    PackageMessageSchema,
		Kind:      kind,
		From:      FormatPackageInbox("sunholo/lib"),
		To:        []string{FormatWorkspaceInbox("app")},
		Timestamp: time.Unix(1000, 0).UTC(),
		Package: PackageRef{
			Name:              "sunholo/lib",
			FromVersion:       "1.0.0",
			ToVersion:         "1.1.0",
			FromInterfaceHash: "old-iface",
			ToInterfaceHash:   "new-iface",
			ChangeClass:       "B",
		},
	}
}

func TestValidatePackageMessage_CommonFields(t *testing.T) {
	cases := []struct {
		name    string
		mutate  func(*PackageMessageEnvelope)
		wantErr string
	}{
		{"wrong schema", func(e *PackageMessageEnvelope) { e.Schema = "bad" }, "invalid schema"},
		{"empty kind", func(e *PackageMessageEnvelope) { e.Kind = "" }, "missing required field: kind"},
		{"unknown kind", func(e *PackageMessageEnvelope) { e.Kind = "not-a-kind" }, "unknown package message kind"},
		{"empty from", func(e *PackageMessageEnvelope) { e.From = "" }, "missing required field: from"},
		{"empty to", func(e *PackageMessageEnvelope) { e.To = nil }, "missing required field: to"},
		{"zero timestamp", func(e *PackageMessageEnvelope) { e.Timestamp = time.Time{} }, "missing required field: timestamp"},
		{"empty package name", func(e *PackageMessageEnvelope) { e.Package.Name = "" }, "missing required field: package.name"},
		{"no delta", func(e *PackageMessageEnvelope) {
			e.Package.FromVersion = ""
			e.Package.ToVersion = ""
			e.Package.FromInterfaceHash = ""
			e.Package.ToInterfaceHash = ""
			e.Package.FromContentHash = ""
			e.Package.ToContentHash = ""
		}, "at least one delta"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env := baseEnvelope(PkgMsgUpgradeComplete)
			tc.mutate(env)
			err := ValidatePackageMessage(env)
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("ValidatePackageMessage = %v, want substring %q", err, tc.wantErr)
			}
		})
	}
}

func TestValidatePackageMessage_AllKinds(t *testing.T) {
	// upgrade-available errors
	e := baseEnvelope(PkgMsgUpgradeAvailable)
	e.Package.ToVersion = ""
	if err := ValidatePackageMessage(e); err == nil || !strings.Contains(err.Error(), "from_version and to_version") {
		t.Errorf("upgrade-available missing version: %v", err)
	}
	e = baseEnvelope(PkgMsgUpgradeAvailable)
	e.Package.ToInterfaceHash = ""
	if err := ValidatePackageMessage(e); err == nil || !strings.Contains(err.Error(), "from_interface_hash and to_interface_hash") {
		t.Errorf("upgrade-available missing iface hash: %v", err)
	}

	// interface-change-notice
	e = baseEnvelope(PkgMsgInterfaceChange)
	if err := ValidatePackageMessage(e); err != nil {
		t.Errorf("valid interface-change-notice: %v", err)
	}
	e.Package.FromInterfaceHash = ""
	if err := ValidatePackageMessage(e); err == nil || !strings.Contains(err.Error(), "from_interface_hash and to_interface_hash") {
		t.Errorf("invalid interface-change-notice: %v", err)
	}

	// effect-widening-warning
	e = baseEnvelope(PkgMsgEffectWidening)
	if err := ValidatePackageMessage(e); err == nil || !strings.Contains(err.Error(), "prev_effect_ceiling") {
		t.Errorf("missing effect ceilings: %v", err)
	}
	e.Package.PrevEffectCeiling = []string{"IO"}
	e.Package.NewEffectCeiling = []string{"IO", "FS"}
	if err := ValidatePackageMessage(e); err != nil {
		t.Errorf("valid effect-widening-warning: %v", err)
	}

	// compatibility-report
	for _, res := range []string{"pass", "fail", "partial"} {
		e = baseEnvelope(PkgMsgCompatibilityReport)
		e.Package.TargetWorkspace = "app"
		e.Package.Result = res
		if err := ValidatePackageMessage(e); err != nil {
			t.Errorf("valid compatibility-report (%s): %v", res, err)
		}
	}
	for _, tc := range []struct {
		name    string
		mutate  func(*PackageMessageEnvelope)
		wantErr string
	}{
		{"missing version", func(e *PackageMessageEnvelope) { e.Package.ToVersion = "" }, "from_version and to_version"},
		{"missing workspace", func(e *PackageMessageEnvelope) { e.Package.TargetWorkspace = "" }, "target_workspace"},
		{"missing result", func(e *PackageMessageEnvelope) { e.Package.Result = "" }, "requires result"},
		{"invalid result", func(e *PackageMessageEnvelope) { e.Package.Result = "unknown" }, "must be pass, fail, or partial"},
	} {
		t.Run("compat_"+tc.name, func(t *testing.T) {
			env := baseEnvelope(PkgMsgCompatibilityReport)
			env.Package.TargetWorkspace = "app"
			env.Package.Result = "pass"
			tc.mutate(env)
			err := ValidatePackageMessage(env)
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("err = %v, want %q", err, tc.wantErr)
			}
		})
	}

	// contract-regression
	e = baseEnvelope(PkgMsgContractRegression)
	if err := ValidatePackageMessage(e); err == nil || !strings.Contains(err.Error(), "affected_exports") {
		t.Errorf("missing affected_exports: %v", err)
	}
	e.Package.AffectedExports = []string{"foo"}
	if err := ValidatePackageMessage(e); err == nil || !strings.Contains(err.Error(), "prev_contract") {
		t.Errorf("missing prev_contract: %v", err)
	}
	e.Package.PrevContract = "ensures { result > 0 }"
	if err := ValidatePackageMessage(e); err != nil {
		t.Errorf("valid contract-regression: %v", err)
	}

	// migration-request
	e = baseEnvelope(PkgMsgMigrationRequest)
	e.BlockReason = "breaking signature"
	if err := ValidatePackageMessage(e); err != nil {
		t.Errorf("valid migration-request: %v", err)
	}
	e.BlockReason = ""
	if err := ValidatePackageMessage(e); err == nil || !strings.Contains(err.Error(), "block_reason") {
		t.Errorf("missing block_reason: %v", err)
	}
	e.BlockReason = "reason"
	e.Package.FromVersion = ""
	if err := ValidatePackageMessage(e); err == nil || !strings.Contains(err.Error(), "from_version and to_version") {
		t.Errorf("missing version on migration-request: %v", err)
	}

	// Pass-through kinds
	for _, kind := range []PackageMessageKind{
		PkgMsgCompatibilityReq,
		PkgMsgDeprecationNotice,
		PkgMsgUpgradeComplete,
		PkgMsgBlocked,
		PkgMsgSuperseded,
	} {
		if err := ValidatePackageMessage(baseEnvelope(kind)); err != nil {
			t.Errorf("kind %s should validate, got: %v", kind, err)
		}
	}
}

func TestPackageEnvelopeFromJSON_Error(t *testing.T) {
	if _, err := PackageEnvelopeFromJSON("{not-json"); err == nil || !strings.Contains(err.Error(), "failed to unmarshal") {
		t.Fatalf("expected unmarshal error, got: %v", err)
	}
}

func TestParseInboxAddress_TeamAndPlain(t *testing.T) {
	if got := ParseInboxAddress("team:platform"); got.Type != InboxAddrTeam || got.Name != "platform" || got.Raw != "team:platform" {
		t.Errorf("team addr = %+v", got)
	}
	if got := ParseInboxAddress("alice"); got.Type != InboxAddrPlain || got.Name != "alice" || got.Raw != "alice" {
		t.Errorf("plain addr = %+v", got)
	}
}

func TestClassifyAndLegacyEdgeCases(t *testing.T) {
	// Both legacy -> legacyClassify
	if got := ClassifyVersionChange(
		PackageVersionInfo{InterfaceHash: "h1"},
		PackageVersionInfo{InterfaceHash: "h1"},
	); got != "A" {
		t.Errorf("legacy same hash = %q, want A", got)
	}
	if got := ClassifyVersionChange(
		PackageVersionInfo{InterfaceHash: "h1"},
		PackageVersionInfo{InterfaceHash: "h2"},
	); got != "C" {
		t.Errorf("legacy diff hash = %q, want C", got)
	}
	// Legacy -> v2 returns U
	if got := ClassifyVersionChange(
		PackageVersionInfo{InterfaceHash: "h1"},
		PackageVersionInfo{Signatures: []string{SignatureContractsMarker, "m:func:f:int"}},
	); got != "U" {
		t.Errorf("legacy to v2 = %q, want U", got)
	}

	// Escaped colon in function name inside contract line + no-colon fallback.
	if idx := unescapedColon(`a\:b:rest`); idx != 4 {
		t.Errorf("unescapedColon escaped = %d, want 4", idx)
	}
	if idx := unescapedColon(`nocolon`); idx != 7 {
		t.Errorf("unescapedColon no colon = %d, want 7", idx)
	}

	// CanonicalSignatures(nil) and CanonicalSignature non-list types.
	if got := CanonicalSignatures(nil); got != nil {
		t.Errorf("CanonicalSignatures(nil) = %v, want nil", got)
	}
	if got := CanonicalSignature("Map[string, [int]]"); got != "Map[string, list[int]]" {
		t.Errorf("CanonicalSignature = %q", got)
	}
	if got := CanonicalSignature("int -> bool"); got != "int -> bool" {
		t.Errorf("CanonicalSignature plain = %q", got)
	}

	// LegacyChangeClass + EffectsWidened uncovered branches.
	if got := LegacyChangeClass(
		PackageVersionInfo{InterfaceHash: ""},
		PackageVersionInfo{InterfaceHash: "new"},
	); got != "A" {
		t.Errorf("LegacyChangeClass empty old hash = %q, want A", got)
	}
	if got := LegacyChangeClass(
		PackageVersionInfo{InterfaceHash: "h1", Exports: []string{"a"}},
		PackageVersionInfo{InterfaceHash: "h2", Exports: []string{"a"}},
	); got != "C" {
		t.Errorf("LegacyChangeClass same export count diff hash = %q, want C", got)
	}
	if !EffectsWidened(nil, []string{"IO"}) {
		t.Error("EffectsWidened(nil, [IO]) = false, want true")
	}
	if EffectsWidened([]string{"IO", "FS"}, []string{"IO"}) {
		t.Error("EffectsWidened([IO FS], [IO]) = true, want false")
	}
	if got := contractsOnExisting([]string{"malformed-no-infix"}, []string{"m:func:f:int"}); !reflect.DeepEqual(got, []string{"malformed-no-infix"}) {
		t.Errorf("contractsOnExisting fallback = %v", got)
	}
}
