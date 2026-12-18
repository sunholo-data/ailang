// Package messaging provides the collaboration hub's messaging infrastructure.
// This file implements automatic event emission from package system operations
// for the package messaging graph (M-PKG-MSG).
package messaging

import (
	"fmt"
	"strings"
	"time"
)

// PackageVersionInfo holds the metadata needed to emit package events.
// Callers should populate this from manifests, lockfiles, or registry metadata.
type PackageVersionInfo struct {
	Name          string
	Version       string
	InterfaceHash string
	ContentHash   string
	Effects       []string
	Exports       []string
	// Signatures is the v2 export signature set. Nil or empty means legacy
	// metadata; non-empty means v2.
	//
	// PRECONDITION, relied on by classifyChange: the elements are DEDUPLICATED
	// and INJECTIVE — one string per exported symbol, distinct symbols never
	// colliding. The intended producer, pkg.InterfaceHashV2, satisfies both (it
	// collects behind a seen-set, and iface.SignatureSet escapes each field so
	// `mod:kind:name:sig` cannot collide). classifyChange compares these with SET
	// semantics, so a producer that violated the precondition by emitting a
	// duplicate would classify a real change as "A". Any future producer must
	// satisfy it; do not relax this comment without a test at this boundary.
	Signatures []string
}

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
	return env.ToInboxMessage()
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

// classifyChange determines the change class from signature sets when both
// sides have them, while preserving hash classification for legacy pairs.
//
//	A = internal only (content changed, interface same)
//	B = additive (new exports, existing interface unchanged)
//	C = contract change (interface hash changed)
//	U = unknown (only one side has signatures)
func classifyChange(old, new PackageVersionInfo) string {
	// Both nil and empty signature slices are legacy. An empty set cannot
	// establish that signature metadata was produced, so len is intentional.
	oldV2 := len(old.Signatures) > 0
	newV2 := len(new.Signatures) > 0
	if !oldV2 && !newV2 {
		return legacyClassify(old, new)
	}
	if !oldV2 && newV2 {
		return "U"
	}
	if oldV2 && !newV2 {
		return "U"
	}
	// Contract-aware comparison (M-PKG-PARALLEL-AGENTS D7). A set without the
	// marker was produced before contracts were recorded, so it cannot say
	// whether contracts changed: the pair is unmeasurable (U), even if the
	// remaining lines would read A or B. With the marker on both sides, ANY
	// contract-line difference is C. Adding a requires is a tightening, so
	// contract lines never count toward the additive (B) rule. The one
	// exception: contracts on a function the old version did not export are
	// part of that addition, since no dependent can rely on what came before.
	if !hasLine(old.Signatures, SignatureContractsMarker) || !hasLine(new.Signatures, SignatureContractsMarker) {
		return "U"
	}
	old.Signatures, new.Signatures = CanonicalSignatures(old.Signatures), CanonicalSignatures(new.Signatures)
	oldContracts, oldRest := splitContractLines(old.Signatures)
	newContracts, newRest := splitContractLines(new.Signatures)
	newContracts = contractsOnExisting(newContracts, oldRest)
	if !sameSignatureSet(oldContracts, newContracts) {
		return "C"
	}
	if sameSignatureSet(oldRest, newRest) {
		return "A"
	}
	if isSuperset(newRest, oldRest) {
		return "B"
	}
	return "C"
}

// ClassifyVersionChange is classifyChange for callers outside the package (the
// publisher's cascade envelope), so the inbox message and the cascade topic can
// never disagree about a class.
func ClassifyVersionChange(old, new PackageVersionInfo) string { return classifyChange(old, new) }

// affectedExports lists the old signatures (contract lines included) that the
// new version no longer has: removed or changed exports, plus contracts that
// changed. Nil unless both sides carry v2 signatures. A dependent agent reads
// this to know WHAT broke, not only that something did.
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

// SignatureContractsMarker marks a contract-aware v2 signature set. It must
// equal iface.ContractsMarker (pinned by a test in internal/iface).
const SignatureContractsMarker = "meta:contracts:v1"

// signatureContractInfix identifies a contract line: "<module>:contract:<fn>:<clause>".
const signatureContractInfix = ":contract:"

func hasLine(set []string, line string) bool {
	for _, s := range set {
		if s == line {
			return true
		}
	}
	return false
}

// splitContractLines separates contract lines from the rest, dropping the marker.
func splitContractLines(set []string) (contracts, rest []string) {
	for _, s := range set {
		switch {
		case s == SignatureContractsMarker:
		case strings.Contains(s, signatureContractInfix):
			contracts = append(contracts, s)
		default:
			rest = append(rest, s)
		}
	}
	return contracts, rest
}

// contractsOnExisting keeps the contract lines whose function the old
// signature lines export. A contract line is "<module>:contract:<fn>:<clause>"
// and the function's line is "<module>:func:<fn>:<type>:"; fn is escaped, so
// its first unescaped colon ends it.
func contractsOnExisting(contracts, oldRest []string) []string {
	var keep []string
	for _, c := range contracts {
		i := strings.Index(c, signatureContractInfix)
		if i < 0 {
			keep = append(keep, c)
			continue
		}
		mod, tail := c[:i], c[i+len(signatureContractInfix):]
		prefix := mod + ":func:" + tail[:unescapedColon(tail)] + ":"
		for _, s := range oldRest {
			if strings.HasPrefix(s, prefix) {
				keep = append(keep, c)
				break
			}
		}
	}
	return keep
}

// unescapedColon is the index of the first ':' not preceded by a backslash,
// or len(s) when there is none.
func unescapedColon(s string) int {
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' {
			i++
			continue
		}
		if s[i] == ':' {
			return i
		}
	}
	return len(s)
}

func legacyClassify(old, new PackageVersionInfo) string {
	if old.InterfaceHash != new.InterfaceHash {
		return "C"
	}
	return "A"
}

// breakingFlag reports the envelope's `breaking` field, and deliberately leaves
// it UNSET for a wholly-legacy pair.
//
// `breaking` is not merely descriptive: internal/coordinator's ClassifyChange
// short-circuits on it before it ever looks at the message kind, so a non-nil
// true flag routes the cascade to review instead of auto-apply. Setting it from
// the hash-only legacy classification would therefore flip EVERY
// interface-hash-changing publish from auto-apply to review on the day this
// lands — real blast radius, and zero benefit, because no producer emits
// signatures yet. Gating on signature presence keeps the legacy path
// byte-identical to the pre-M5 envelope (nil, omitted by `omitempty`) and lets
// the flag start carrying meaning exactly when a measured signature diff can
// justify it. Pinned by TestEmitUpgradeAvailable (legacy pair, nil) and
// TestEmitUpgradeAvailable_V2PairCarriesBreaking (v2 pair, true), and the
// routing consequence by TestAutonomyRouter_LegacyEnvelopeRoutingUnchanged.
func breakingFlag(old, new PackageVersionInfo, changeClass string) *bool {
	if len(old.Signatures) == 0 && len(new.Signatures) == 0 {
		return nil
	}
	breaking := changeClass == "C"
	return &breaking
}

func sameSignatureSet(a, b []string) bool {
	return isSuperset(a, b) && isSuperset(b, a)
}

func isSuperset(candidate, required []string) bool {
	set := make(map[string]struct{}, len(candidate))
	for _, signature := range candidate {
		set[signature] = struct{}{}
	}
	for _, signature := range required {
		if _, ok := set[signature]; !ok {
			return false
		}
	}
	return true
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

	msg, err := env.ToInboxMessage()
	if err != nil {
		return "", err
	}

	if err := store.InsertInboxMessage(msg); err != nil {
		return "", fmt.Errorf("failed to send package message: %w", err)
	}

	return msg.MessageID, nil
}

// CanonicalSignature reads both spellings of a list type as one. The type
// checker still prints a list as list[T] (TApp) or, from a list literal, [T]
// (the deprecated TList), so one declared `-> [int]` yields either line
// depending on the body. A '[' that does not follow an identifier character
// opens a list type and becomes "list["; a constructor application such as
// Map[k, v] is left alone.
func CanonicalSignature(s string) string {
	if !strings.Contains(s, "[") {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '[' && (i == 0 || !isIdentByte(s[i-1])) {
			b.WriteString("list[")
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func isIdentByte(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// CanonicalSignatures is CanonicalSignature over a set.
func CanonicalSignatures(sigs []string) []string {
	if sigs == nil {
		return nil
	}
	out := make([]string, len(sigs))
	for i, s := range sigs {
		out[i] = CanonicalSignature(s)
	}
	return out
}
