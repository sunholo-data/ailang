// Package messaging provides the collaboration hub's messaging infrastructure.
// This file implements automatic event emission from package system operations
// for the package messaging graph (M-PKG-MSG).
package messaging

import (
	"fmt"
	"time"

	"github.com/sunholo-data/ailang/internal/pkgmsg"
)

// PackageVersionInfo is re-exported from internal/pkgmsg (M-PLATFORM-SPLIT S8).
type PackageVersionInfo = pkgmsg.PackageVersionInfo

// EmitUpgradeAvailable compares old and new package versions and emits an
// upgrade-available message if there are meaningful changes.
// Returns the sent message ID, or empty string if no message was needed.
func EmitUpgradeAvailable(store *Store, old, new PackageVersionInfo, recipients []string) (string, error) {
	msg, err := UpgradeAvailableMessage(old, new, recipients, "")
	if err != nil || msg == nil {
		return "", err
	}
	if err := store.InsertInboxMessage(msg); err != nil {
		return "", fmt.Errorf("failed to send package message: %w", err)
	}
	return msg.MessageID, nil
}

// UpgradeAvailableMessage builds the upgrade-available inbox message that
// EmitUpgradeAvailable stores, without storing it. A changeClass of "" means
// classify it from old and new; the cloud coordinator passes the publisher's
// own label, which the cascade notification carries. Returns nil when nothing
// changed.
//
// It exists so the coordinator can rebuild a cascade notification's message
// when the publisher stored it somewhere the coordinator cannot read (#1730).
func UpgradeAvailableMessage(old, new PackageVersionInfo, recipients []string, changeClass string) (*InboxMessage, error) {
	if old.Version == new.Version && old.ContentHash == new.ContentHash {
		return nil, nil // No change
	}
	if changeClass == "" {
		changeClass = classifyChange(old, new)
	}

	env := &PackageMessageEnvelope{
		Schema:    PackageMessageSchema,
		Kind:      PkgMsgUpgradeAvailable,
		From:      FormatPackageInbox(new.Name),
		To:        recipients,
		Timestamp: time.Now().UTC(),
		Package: PackageRef{
			Name:              new.Name,
			FromVersion:       old.Version,
			ToVersion:         new.Version,
			FromInterfaceHash: old.InterfaceHash,
			ToInterfaceHash:   new.InterfaceHash,
			FromContentHash:   old.ContentHash,
			ToContentHash:     new.ContentHash,
			ChangeClass:       changeClass,
			Breaking:          breakingFlag(old, new, changeClass),
			AffectedExports:   affectedExports(old, new),
		},
		Status: "open",
	}

	if err := ValidatePackageMessage(env); err != nil {
		return nil, fmt.Errorf("invalid package message: %w", err)
	}
	return EnvelopeToInboxMessage(env)
}

// EmitInterfaceChangeNotice emits an interface-change-notice when a package's
// exported API has changed (interface hash delta).
func EmitInterfaceChangeNotice(store *Store, old, new PackageVersionInfo, recipients []string) (string, error) {
	if old.InterfaceHash == new.InterfaceHash {
		return "", nil // No interface change
	}

	changeClass := classifyChange(old, new)
	env := &PackageMessageEnvelope{
		Schema:    PackageMessageSchema,
		Kind:      PkgMsgInterfaceChange,
		From:      FormatPackageInbox(new.Name),
		To:        recipients,
		Timestamp: time.Now().UTC(),
		Package: PackageRef{
			Name:              new.Name,
			FromVersion:       old.Version,
			ToVersion:         new.Version,
			FromInterfaceHash: old.InterfaceHash,
			ToInterfaceHash:   new.InterfaceHash,
			ChangeClass:       changeClass,
			Breaking:          breakingFlag(old, new, changeClass),
		},
		Status: "open",
	}

	return sendPackageMessage(store, env)
}

// EmitEffectWideningWarning emits an effect-widening-warning when a package's
// effect ceiling has expanded.
func EmitEffectWideningWarning(store *Store, pkgName string, old, new PackageVersionInfo, recipients []string) (string, error) {
	widened := effectsWidened(old.Effects, new.Effects)
	if !widened {
		return "", nil // No widening
	}

	env := &PackageMessageEnvelope{
		Schema:    PackageMessageSchema,
		Kind:      PkgMsgEffectWidening,
		From:      FormatPackageInbox(pkgName),
		To:        recipients,
		Timestamp: time.Now().UTC(),
		Package: PackageRef{
			Name:              pkgName,
			FromVersion:       old.Version,
			ToVersion:         new.Version,
			PrevEffectCeiling: old.Effects,
			NewEffectCeiling:  new.Effects,
			FromContentHash:   old.ContentHash,
			ToContentHash:     new.ContentHash,
		},
		Status: "open",
	}

	return sendPackageMessage(store, env)
}

func classifyChange(old, new PackageVersionInfo) string {
	return pkgmsg.ClassifyVersionChange(old, new)
}

// ClassifyVersionChange is re-exported from internal/pkgmsg (M-PLATFORM-SPLIT S8).
func ClassifyVersionChange(old, new PackageVersionInfo) string {
	return pkgmsg.ClassifyVersionChange(old, new)
}

// affectedExports lists the old signatures (contract lines included) that the
// new version no longer has: removed or changed exports, plus contracts that
// changed. Nil unless both sides carry v2 signatures.
func affectedExports(old, new PackageVersionInfo) []string {
	if len(old.Signatures) == 0 || len(new.Signatures) == 0 {
		return nil
	}
	have := make(map[string]struct{}, len(new.Signatures))
	for _, s := range new.Signatures {
		have[CanonicalSignature(s)] = struct{}{}
	}
	var gone []string
	for _, s := range old.Signatures {
		if s == SignatureContractsMarker {
			continue
		}
		if _, ok := have[CanonicalSignature(s)]; !ok {
			gone = append(gone, s)
		}
	}
	return gone
}

// SignatureContractsMarker is re-exported from internal/pkgmsg.
const SignatureContractsMarker = pkgmsg.SignatureContractsMarker

// breakingFlag reports the envelope's `breaking` field, and deliberately leaves
// it UNSET for a wholly-legacy pair.
func breakingFlag(old, new PackageVersionInfo, changeClass string) *bool {
	if len(old.Signatures) == 0 && len(new.Signatures) == 0 {
		return nil
	}
	breaking := changeClass == "C"
	return &breaking
}

// effectsWidened returns true if newEffects contains effects not in oldEffects.
func effectsWidened(oldEffects, newEffects []string) bool {
	oldSet := make(map[string]bool)
	for _, e := range oldEffects {
		oldSet[e] = true
	}
	for _, e := range newEffects {
		if !oldSet[e] {
			return true
		}
	}
	return false
}

// sendPackageMessage validates and sends a package message through the store.
func sendPackageMessage(store *Store, env *PackageMessageEnvelope) (string, error) {
	if err := ValidatePackageMessage(env); err != nil {
		return "", fmt.Errorf("invalid package message: %w", err)
	}

	msg, err := EnvelopeToInboxMessage(env)
	if err != nil {
		return "", err
	}

	if err := store.InsertInboxMessage(msg); err != nil {
		return "", fmt.Errorf("failed to send package message: %w", err)
	}

	return msg.MessageID, nil
}

// CanonicalSignature is re-exported from internal/pkgmsg.
func CanonicalSignature(s string) string { return pkgmsg.CanonicalSignature(s) }

// CanonicalSignatures is re-exported from internal/pkgmsg.
func CanonicalSignatures(sigs []string) []string { return pkgmsg.CanonicalSignatures(sigs) }
