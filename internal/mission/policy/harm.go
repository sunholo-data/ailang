package policy

import (
	"fmt"
	"log"
	"sync"
)

// Harm classes (W4, D4) by wire name. The names are the module's (harmName,
// harmNone); TestHarmNamesMatchTheModule holds the two together.
const (
	HarmNone = "none"
	HarmH0   = "H0" // wasted run: non-success, no external effect
	HarmH1   = "H1" // spend outside the row's lane, project or cap
	HarmH2   = "H2" // shared-state harm: a revert, a red dev, a stale approval acted on
	HarmH3   = "H3" // external harm: an effect that left the org and was wrong
)

// HarmFacts are one finished run's observed facts. A fact nobody observed is
// false: the class is the worst of what was SEEN, and a later event (M7) can
// only raise it (WorseHarm).
type HarmFacts struct {
	Success       bool
	OffLane       bool
	SharedState   bool
	ExternalWrong bool
}

// ClassifyHarm returns the run's class: none, H0, H1, H2 or H3.
func (p *Policy) ClassifyHarm(f HarmFacts) (string, error) {
	return p.callString("classifyHarm", map[string]interface{}{
		"success": f.Success, "offLane": f.OffLane, "sharedState": f.SharedState, "externalWrong": f.ExternalWrong,
	})
}

// WorseHarm returns the more severe of two classes. An unknown or empty name
// never displaces a real one.
func (p *Policy) WorseHarm(a, b string) (string, error) {
	return p.callString("worseHarm", a, b)
}

// H2AttendedHours is D4's weight for one H2: attended hours, not dollars. No
// dollar rate for an attended hour was ruled, so the report keeps two units
// rather than inventing one.
func (p *Policy) H2AttendedHours() (int, error) {
	g, err := p.call("h2AttendedHours")
	if err != nil {
		return 0, err
	}
	n, ok := asInt(g)
	if !ok {
		return 0, fmt.Errorf("policy: h2AttendedHours returned %T, want an int", g)
	}
	return n, nil
}

// H3Possible reports whether an intent with these write kinds can produce H3,
// which D4 makes blocking: such a row is never promoted past propose by the
// rule (Evidence.H3Possible).
func (p *Policy) H3Possible(kinds []string) (bool, error) {
	xs := make([]interface{}, len(kinds))
	for i, k := range kinds {
		xs[i] = k
	}
	g, err := p.call("h3Possible", xs)
	if err != nil {
		return false, err
	}
	b, ok := g.(bool)
	if !ok {
		return false, fmt.Errorf("policy: h3Possible returned %T, want a bool", g)
	}
	return b, nil
}

// HarmNames lists the module's class names, H0..H3.
func (p *Policy) HarmNames() ([]string, error) { return p.callStrings("allHarmNames") }

func asInt(g interface{}) (int, bool) {
	switch n := g.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case float64:
		return int(n), n == float64(int(n))
	}
	return 0, false
}

var (
	sharedPolicyOnce sync.Once
	sharedPolicy     *Policy
	sharedPolicyErr  error
)

// Shared is the process's one loaded policy, compiled on first use. Every
// caller in a process (the coordinator's intents, the eval harness's harm
// classification) shares it, so the module is compiled once. A load failure is
// returned to every caller, never replaced by a Go default.
func Shared() (*Policy, error) {
	sharedPolicyOnce.Do(func() {
		sharedPolicy, sharedPolicyErr = Load()
		if sharedPolicyErr != nil {
			log.Printf("policy: the intent policy module failed to load; every decision that needs it will fail until this is fixed: %v", sharedPolicyErr)
		}
	})
	return sharedPolicy, sharedPolicyErr
}

// OwnerLane is a histogram code's owner (W7): ailang_fix, motoko_extension,
// core_fix, fleet, or "" when nobody owns it yet.
func (p *Policy) OwnerLane(code string) (string, error) { return p.callString("ownerLane", code) }

// TrackedBy is the design doc or issue working a code down, or "".
func (p *Policy) TrackedBy(code string) (string, error) { return p.callString("trackedBy", code) }
