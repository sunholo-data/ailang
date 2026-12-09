package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/BurntSushi/toml"
)

// Override accepts one deliberate break of the Stable surface against one
// baseline (m-v1-release-gates §4.5). It names the baseline so it expires when
// the next final release becomes the baseline: an accepted break is accepted
// once, not forever.
type Override struct {
	Item       string `toml:"item"`        // "std/list.mapE", or "std/list" for a whole module
	Baseline   string `toml:"baseline"`    // the final tag it breaks against, e.g. "v1.0.0"
	Reason     string `toml:"reason"`      // why the break is worth it
	Issue      string `toml:"issue"`       // where it was decided, e.g. "#2701"
	ApprovedBy string `toml:"approved_by"` // who accepted it
}

type overridesFile struct {
	Override []Override `toml:"override"`
}

// LoadOverrides reads stability/overrides.toml. A missing file is no overrides;
// an entry missing any field is an error, so an accepted break always says why,
// where and by whom.
func LoadOverrides(path string) ([]Override, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var f overridesFile
	md, err := toml.Decode(string(data), &f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if undecoded := md.Undecoded(); len(undecoded) > 0 {
		return nil, fmt.Errorf("%s: unknown key(s) %v", path, undecoded)
	}
	for i, o := range f.Override {
		var missing []string
		for name, v := range map[string]string{"item": o.Item, "baseline": o.Baseline, "reason": o.Reason, "issue": o.Issue, "approved_by": o.ApprovedBy} {
			if strings.TrimSpace(v) == "" {
				missing = append(missing, name)
			}
		}
		if len(missing) > 0 {
			return nil, fmt.Errorf("%s: override %d (%q) is missing %s", path, i+1, o.Item, strings.Join(sortedCopy(missing), ", "))
		}
	}
	return f.Override, nil
}

// covers reports whether o accepts a finding on item against baseline. A
// module-level override ("std/list") covers every item in that module.
func (o Override) covers(item, baseline string) bool {
	if o.Baseline != baseline {
		return false
	}
	return o.Item == item || strings.HasPrefix(item, o.Item+".")
}
