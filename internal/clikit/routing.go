package clikit

import (
	"flag"
	"fmt"
	"strings"

	"github.com/sunholo-data/ailang/internal/ai"
	"github.com/sunholo-data/ailang/internal/iface"
	"github.com/sunholo-data/ailang/internal/types"
)

// RoutingFlagSet holds pointers to the --routing-* CLI flags.
type RoutingFlagSet struct {
	Fallback     *string
	Require      *string
	Prefer       *string
	MaxPrice     *string
	AllowRouting *bool
}

// RoutingFlagValues is the dereferenced snapshot of routing flags after fs.Parse.
type RoutingFlagValues struct {
	Fallback     string
	Require      string
	Prefer       string
	MaxPrice     string
	AllowRouting bool
}

// Snapshot dereferences the flag pointers into a value struct.
func (r *RoutingFlagSet) Snapshot() RoutingFlagValues {
	return RoutingFlagValues{
		Fallback:     *r.Fallback,
		Require:      *r.Require,
		Prefer:       *r.Prefer,
		MaxPrice:     *r.MaxPrice,
		AllowRouting: *r.AllowRouting,
	}
}

// RegisterRoutingFlags registers the standard --routing-* flags on fs.
func RegisterRoutingFlags(fs *flag.FlagSet) *RoutingFlagSet {
	return &RoutingFlagSet{
		Fallback: fs.String("routing-fallback", "",
			"Comma-separated provider order for OpenRouter (e.g. \"anthropic,openai,google\"); also enables fallback"),
		Require: fs.String("routing-require", "",
			"Comma-separated required model capabilities (e.g. \"structured_outputs,tool_calling\")"),
		Prefer: fs.String("routing-prefer", "",
			"Routing preference: cheapest|fastest|most_reliable"),
		MaxPrice: fs.String("routing-max-price", "",
			"Max price per million tokens in USD; excludes providers priced above the cap (OpenRouter only; applies to both prompt and completion legs)"),
		AllowRouting: fs.Bool("allow-routing", false,
			"Required acknowledgment when --routing-* flags are set; routing introduces dynamic provider selection so explicit opt-in is required"),
	}
}

// BuildRoutingPolicy assembles an *ai.AIRoutingPolicy from routing CLI flags.
func BuildRoutingPolicy(provider, fallback, require, prefer, maxPrice string, allowRouting bool) (*ai.AIRoutingPolicy, error) {
	if fallback == "" && require == "" && prefer == "" && maxPrice == "" {
		return nil, nil
	}
	if !allowRouting {
		return nil, fmt.Errorf("routing flags set but --allow-routing not enabled.\n" +
			"Routing introduces dynamic provider selection; pass --allow-routing\n" +
			"to acknowledge this is intentional")
	}
	if provider != "" && provider != "openrouter" {
		return nil, fmt.Errorf("--routing-* flags require --provider openrouter (got %q)", provider)
	}

	p := &ai.AIRoutingPolicy{}

	if fallback != "" {
		for _, s := range strings.Split(fallback, ",") {
			s = strings.TrimSpace(s)
			if s != "" {
				p.Order = append(p.Order, s)
			}
		}
		p.AllowFallback = true
	}

	if require != "" {
		for _, s := range strings.Split(require, ",") {
			s = strings.TrimSpace(s)
			if s != "" {
				p.Require = append(p.Require, ai.AICapability(s))
			}
		}
	}

	switch prefer {
	case "":
	case "cheapest":
		p.Prefer = ai.PreferCheapest
	case "fastest":
		p.Prefer = ai.PreferFastest
	case "most_reliable":
		p.Prefer = ai.PreferMostReliable
	default:
		return nil, fmt.Errorf("--routing-prefer must be one of cheapest|fastest|most_reliable (got %q)", prefer)
	}

	p.MaxPricePerMTok = maxPrice
	if _, _, err := p.ParsedMaxPrice(); err != nil {
		return nil, fmt.Errorf("--routing-max-price: %v", err)
	}

	return p, nil
}

// ResolveRoutingPolicy resolves routing flags with type-level AI mode relaxation.
func ResolveRoutingPolicy(values RoutingFlagValues, programIface *iface.Iface, entry string) (*ai.AIRoutingPolicy, error) {
	declaredMode := DetermineDeclaredAIMode(programIface, entry)
	allowRoutingEffective := values.AllowRouting
	switch declaredMode {
	case "routeable", "replay-only":
		allowRoutingEffective = true
	}
	return BuildRoutingPolicy("",
		values.Fallback, values.Require, values.Prefer, values.MaxPrice,
		allowRoutingEffective)
}

// DetermineDeclaredAIMode returns the AI mode declared on the entry function's effect row.
func DetermineDeclaredAIMode(programIface *iface.Iface, entry string) string {
	if programIface == nil {
		return ""
	}
	item, ok := programIface.GetExport(entry)
	if !ok || item == nil || item.Type == nil {
		return ""
	}
	fn, ok := item.Type.Type.(*types.TFunc2)
	if !ok || fn == nil {
		return ""
	}
	mode, _ := types.EffectModeFor(fn.EffectRow, "AI")
	return mode
}
