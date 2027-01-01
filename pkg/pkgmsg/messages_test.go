package pkgmsg_test

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/pkg/pkgmsg"
)

func TestUpgradeClassification(t *testing.T) {
	const marker = pkgmsg.SignatureContractsMarker
	const f = "lib:func:f:[int]"
	const contract = "lib:contract:f:positive"
	const g = "lib:func:g:string"
	old := pkgmsg.PackageVersionInfo{Signatures: []string{marker, f, contract}}
	for _, tc := range []struct {
		name       string
		signatures []string
		want       string
	}{
		{"equivalent list spelling", []string{contract, "lib:func:f:list[int]", marker}, "A"},
		{"new export with contract", []string{marker, f, contract, g, "lib:contract:g:nonempty"}, "B"},
		{"changed contract", []string{marker, f, "lib:contract:f:nonnegative"}, "C"},
		{"removed contract", []string{marker, f}, "C"},
		{"removed export", []string{marker, g}, "C"},
		{"missing marker", []string{f, contract}, "U"},
		{"legacy destination", nil, "U"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			next := pkgmsg.PackageVersionInfo{Signatures: tc.signatures}
			if got := pkgmsg.MapChangeClassToSchema("", old, next); got != tc.want {
				t.Errorf("class = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestLegacyUpgradeClassification(t *testing.T) {
	old := pkgmsg.PackageVersionInfo{InterfaceHash: "old", Exports: []string{"f"}, Effects: []string{"IO"}}
	for _, tc := range []struct {
		name             string
		exports, effects []string
		want             string
	}{
		{"add export", []string{"f", "g"}, []string{"IO"}, "B"},
		{"replace export", []string{"g", "h"}, []string{"IO"}, "C"},
		{"widen effects", []string{"f", "g"}, []string{"IO", "FS"}, "C"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			next := pkgmsg.PackageVersionInfo{InterfaceHash: "new", Exports: tc.exports, Effects: tc.effects}
			if got := pkgmsg.MapChangeClassToSchema("", old, next); got != tc.want {
				t.Errorf("class = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestUpgradeNoticeRoundTrip(t *testing.T) {
	notice := &pkgmsg.PackageMessageEnvelope{
		Schema: pkgmsg.PackageMessageSchema, Kind: pkgmsg.PkgMsgUpgradeAvailable,
		From: pkgmsg.FormatPackageInbox("example/lib"), To: []string{pkgmsg.FormatWorkspaceInbox("client")},
		Timestamp: time.Unix(100, 0).UTC(),
		Package:   pkgmsg.PackageRef{Name: "example/lib", FromVersion: "1.0.0", ToVersion: "1.1.0", FromInterfaceHash: "old", ToInterfaceHash: "new", ChangeClass: "B"},
	}
	raw, err := pkgmsg.PackageEnvelopeToJSON(notice)
	if err != nil {
		t.Fatal(err)
	}
	got, err := pkgmsg.PackageEnvelopeFromJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, notice) {
		t.Fatalf("round trip changed notice: %+v", got)
	}
	if err := pkgmsg.ValidatePackageMessage(got); err != nil {
		t.Fatal(err)
	}
	if addr := pkgmsg.ParseInboxAddress(got.From); addr.Type != pkgmsg.InboxAddrPackage || addr.Name != "example/lib" {
		t.Errorf("sender = %+v", addr)
	}
	if addr := pkgmsg.ParseInboxAddress(got.To[0]); addr.Type != pkgmsg.InboxAddrWorkspace || addr.Name != "client" {
		t.Errorf("recipient = %+v", addr)
	}
	got.Package.ChangeClass = ""
	if err := pkgmsg.ValidatePackageMessage(got); err == nil || !strings.Contains(err.Error(), "change_class") {
		t.Errorf("missing change class: %v", err)
	}
}
