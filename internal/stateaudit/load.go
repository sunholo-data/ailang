package stateaudit

import (
	"fmt"

	"github.com/sunholo-data/ailang/internal/pipeline"
)

// FromResult builds the audit input from a type-checked pipeline result.
// The universe is nil when the root module came from the compile cache.
func FromResult(res pipeline.Result) Input {
	in := Input{
		Module:        res.RootModuleKey,
		Core:          res.Artifacts.Core,
		CoreTI:        res.Artifacts.CoreTI,
		Universe:      res.Artifacts.MatchUniverse,
		ExportedTypes: map[string]bool{},
	}
	if res.Interface != nil {
		for name := range res.Interface.Types {
			in.ExportedTypes[name] = true
		}
		if in.Module == "" {
			in.Module = res.Interface.Module
		}
	}
	return in
}

// Load type-checks src with cfg (forced to ModeCheck) and returns the audit
// input. When the root module came from the compile cache, which does not
// keep the constructor universe, it reruns once with NoCache; if the
// universe is still missing, Input.Universe stays nil and coverage reports
// "unknown".
func Load(cfg pipeline.Config, src pipeline.Source) (Input, error) {
	cfg.Mode = pipeline.ModeCheck
	res, err := check(cfg, src)
	if err != nil {
		return Input{}, err
	}
	if res.Artifacts.MatchUniverse == nil && !cfg.NoCache {
		cfg.NoCache = true
		if res, err = check(cfg, src); err != nil {
			return Input{}, err
		}
	}
	return FromResult(res), nil
}

// Complete returns in, reloaded with NoCache when its universe is missing
// (the result it came from was served from the compile cache).
func Complete(in Input, cfg pipeline.Config, src pipeline.Source) (Input, error) {
	if in.Universe != nil || cfg.NoCache {
		return in, nil
	}
	cfg.NoCache = true
	return Load(cfg, src)
}

func check(cfg pipeline.Config, src pipeline.Source) (pipeline.Result, error) {
	res, err := pipeline.Run(cfg, src)
	if err != nil {
		return res, fmt.Errorf("%s: %w", src.Filename, err)
	}
	if len(res.Errors) > 0 {
		return res, fmt.Errorf("%s: %v", src.Filename, res.Errors[0])
	}
	return res, nil
}
