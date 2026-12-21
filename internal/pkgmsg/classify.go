package pkgmsg

import "strings"

// PackageVersionInfo holds the metadata needed to classify and emit package events.
type PackageVersionInfo struct {
	Name          string
	Version       string
	InterfaceHash string
	ContentHash   string
	Effects       []string
	Exports       []string
	// Signatures is the v2 export signature set. Nil or empty means legacy
	// metadata; non-empty means v2. Elements must be deduplicated and injective.
	Signatures []string
}

// SignatureContractsMarker marks a contract-aware v2 signature set. It must
// equal iface.ContractsMarker (pinned by a test in internal/iface).
const SignatureContractsMarker = "meta:contracts:v1"

const signatureContractInfix = ":contract:"

// ClassifyVersionChange determines the change class from signature sets when
// both sides have them, while preserving hash classification for legacy pairs.
//
//	A = internal only (content changed, interface same)
//	B = additive (new exports, existing interface unchanged)
//	C = contract change (interface hash changed)
//	U = unknown (only one side has signatures, or missing contracts marker)
func ClassifyVersionChange(old, new PackageVersionInfo) string {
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

func hasLine(set []string, line string) bool {
	for _, s := range set {
		if s == line {
			return true
		}
	}
	return false
}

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

// CanonicalSignature reads both spellings of a list type as one.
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
