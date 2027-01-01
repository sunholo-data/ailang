package pkg

import (
	"fmt"
	"unicode"
)

// IFCConfig holds the optional [ifc] section in ailang.toml (M-IFC-PHASE2-EGRESS-DX, #2591).
//
// Example:
//
//	[ifc]
//	egress_forbid = ["doc_content", "pii"]
//
// When non-empty, the static IFC checker treats every parameter of a registered
// stdlib egress sink (and bare prelude println) in this package's own modules as
// forbidding each listed label unless declassified via ! {Declassify}.
type IFCConfig struct {
	EgressForbid []string `toml:"egress_forbid"`
}

// isValidIFCLabelIdent reports whether s is a valid AILANG label identifier
// matching what T<label> / T{not label} accepts in the parser: [A-Za-z_][A-Za-z0-9_]*.
func isValidIFCLabelIdent(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		if i == 0 {
			if !unicode.IsLetter(r) && r != '_' {
				return false
			}
		} else {
			if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' {
				return false
			}
		}
	}
	return true
}

// validateIFCConfig fails loud on empty, wildcard ("*"), non-identifier, or
// duplicate entries in [ifc].egress_forbid (no silent widening).
func validateIFCConfig(cfg IFCConfig) error {
	seen := make(map[string]bool, len(cfg.EgressForbid))
	for _, label := range cfg.EgressForbid {
		if label == "" {
			return fmt.Errorf("[ifc].egress_forbid contains empty label")
		}
		if label == "*" {
			return fmt.Errorf("[ifc].egress_forbid may not use wildcard \"*\"; list explicit label names")
		}
		if !isValidIFCLabelIdent(label) {
			return fmt.Errorf("[ifc].egress_forbid entry %q is not a valid label identifier (expected [A-Za-z_][A-Za-z0-9_]*)", label)
		}
		if seen[label] {
			return fmt.Errorf("[ifc].egress_forbid contains duplicate label %q", label)
		}
		seen[label] = true
	}
	return nil
}
