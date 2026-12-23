package pkgmsg

// MapChangeClassToSchema converts the publish-flow change class label
// ("patch"/"minor"/"major") to the M-PKG-MSG schema taxonomy ("A"/"B"/"C")
// the cloud coordinator's deterministic dispatcher uses.
func MapChangeClassToSchema(localClass string, oldInfo, newInfo PackageVersionInfo) string {
	if len(oldInfo.Signatures) > 0 || len(newInfo.Signatures) > 0 {
		return ClassifyVersionChange(oldInfo, newInfo)
	}
	return LegacyChangeClass(oldInfo, newInfo)
}

// LegacyChangeClass is the pre-signature heuristic, kept for pairs where
// neither side has v2 signature metadata.
func LegacyChangeClass(oldInfo, newInfo PackageVersionInfo) string {
	if oldInfo.InterfaceHash == "" || oldInfo.InterfaceHash == newInfo.InterfaceHash {
		return "A" // Content-only change
	}
	if EffectsWidened(oldInfo.Effects, newInfo.Effects) {
		return "C"
	}
	if ExportsRemoved(oldInfo.Exports, newInfo.Exports) {
		return "C"
	}
	if len(newInfo.Exports) > len(oldInfo.Exports) {
		return "B"
	}
	return "C"
}

// EffectsWidened returns true when newEffects contains any effect not present in oldEffects.
func EffectsWidened(oldEffects, newEffects []string) bool {
	if len(oldEffects) == 0 && len(newEffects) > 0 {
		return true
	}
	old := make(map[string]bool, len(oldEffects))
	for _, e := range oldEffects {
		old[e] = true
	}
	for _, e := range newEffects {
		if !old[e] {
			return true
		}
	}
	return false
}

// ExportsRemoved returns true when any export from oldExports is missing
// from newExports (a removal — definitely breaking).
func ExportsRemoved(oldExports, newExports []string) bool {
	newSet := make(map[string]bool, len(newExports))
	for _, e := range newExports {
		newSet[e] = true
	}
	for _, e := range oldExports {
		if !newSet[e] {
			return true
		}
	}
	return false
}
