package pipeline

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"runtime"
	"sort"
	"strconv"
	"strings"

	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/loader"
	"github.com/sunholo-data/ailang/internal/types"
)

// Everything a module's compile reads besides its own text, as entries of its
// cache key (M-STARTUP-TIME phase 2a). One cache serves every project, so an
// input that is missing here hands one program the code or the messages of
// another. When a compile starts to read something new, it goes here, or it is
// classified as harmless in cache_key_guard_test.go; that test fails until then.
//
// "$" cannot begin a module ID, so these names never collide with a dependency.

// moduleKeyInputs returns the key entries of modID. Its dependencies must be
// compiled already.
func (st *modulePipelineState) moduleKeyInputs(mod *loader.LoadedModule, modID string) (map[string]string, error) {
	inputs := environmentKeyInputs()
	inputs["$module"] = strconv.Quote(modID)
	// Positions in the artifacts carry the path as the loader opened it, and
	// std/debug call sites carry it as displayed, which depends on the working
	// directory (debug_location.go).
	inputs["$path"] = strconv.Quote(mod.File.Path)
	inputs["$shown-path"] = strconv.Quote(displayPathFrom(st.workingDir, mod.File.Path))
	// Which module each import line of the source resolved to: that depends on
	// the package's prefix map, not on the text alone.
	inputs["$imports"] = fmt.Sprintf("%q", mod.Imports)

	// The whole transitive closure, not only the direct imports: aliases, types
	// and instances are read from all of it (cache_dep_closure.go).
	for imp := range st.depClosure(modID) {
		if cu, ok := st.compiledUnits[imp]; ok && cu.Iface != nil {
			digest, err := cu.dependencyDigest()
			if err != nil {
				return nil, err
			}
			inputs[imp] = digest
		}
	}
	// An own-package module's verdict was reached under ONE [effects].max;
	// narrowing the manifest must miss (M-EFFECT-CEILING-REACHABLE).
	if digest, ok := ceilingCacheDigest(st.cfg.pkg, modID); ok {
		inputs["$effects.max"] = digest
	}
	// An own-package module's IFC verdict and exported wrapper summaries depend
	// on [ifc].egress_forbid (M-IFC-PHASE2-EGRESS-DX, #2591).
	if digest, ok := egressForbidCacheDigest(st.cfg.pkg, modID); ok {
		inputs["$ifc.egress_forbid"] = digest
	}
	// A root's test-only bodies are type-checked, a dependency's are not
	// (#2232). The test harness's root has them only probed for the numeric
	// variants its rows call (#2392). Three compiles, three entries.
	if hasTestOnlyBodies(mod.File) {
		switch {
		case st.checksTestBodies(modID):
			inputs["$test-bodies"] = "checked"
		case modID == st.rootCanonical:
			inputs["$test-bodies"] = "rows"
		}
	}
	return inputs, nil
}

// environmentKeyInputs are the platform and the variables that a compile reads.
// The flags of the run are part of compilerIdentity. A variable that is not set
// adds nothing.
func environmentKeyInputs() map[string]string {
	inputs := map[string]string{"$platform": runtime.GOOS + "/" + runtime.GOARCH}
	for name, on := range map[string]bool{
		"$records-v2": config.RecordsV2(), // another record type in CoreTypeInfo
		// AILANG_NO_PRELUDE: no module compile reads it today (only `ailang
		// debug` and the REPL do). It is here so that the first one that does
		// cannot be served a module compiled under the other setting.
		"$no-prelude": config.NoPrelude(),
	} {
		if on {
			inputs[name] = "on"
		}
	}
	return inputs
}

// cachesNothing reports settings whose purpose is output of the compile itself:
// a module served from the cache would print none of it.
func cachesNothing(cfg Config) bool {
	return cfg.DebugTypes || cfg.TrackInstantiations
}

// dependencyDigest covers what an importer's compile reads from this unit: its
// interface, as the bytes that a cache hit restores it from, and which numeric
// variants of its exports it compiled (importedHas).
func (cu *CompileUnit) dependencyDigest() (string, error) {
	if cu.depDigest != "" {
		return cu.depDigest, nil
	}
	if cu.ifaceDigest == "" {
		data, err := marshalIfaceFull(cu.Iface)
		if err != nil {
			return "", fmt.Errorf("encode interface of %s: %w", cu.ID, err)
		}
		cu.ifaceDigest = fmt.Sprintf("%x", sha256.Sum256(data))
	}
	cu.depDigest = cu.ifaceDigest + "+" + numericVariantsDigest(cu)
	return cu.depDigest, nil
}

// numericVariantsDigest hashes the names of the compiled numeric variants of
// the unit's exports, and why the missing ones are missing (an importer's own
// messages quote it). An export with more than NumVariantEager numeric types
// has only the variants its own module uses, so a change to a private function
// can take away one an importer calls, with the interface unchanged (#2378).
func numericVariantsDigest(cu *CompileUnit) string {
	if cu.Core == nil {
		return "none"
	}
	var names []string
	add := func(name string) {
		if base, ok := types.NumVariantBase(name); ok && cu.Iface.Exports[base] != nil {
			names = append(names, name)
		}
	}
	for _, decl := range cu.Core.Decls {
		switch x := decl.(type) {
		case *core.Let:
			add(x.Name)
		case *core.LetRec:
			for _, b := range x.Bindings {
				add(b.Name)
			}
		}
	}
	for name, why := range cu.Core.NumVariantMissing {
		if base, ok := types.NumVariantBase(name); ok && cu.Iface.Exports[base] != nil {
			names = append(names, fmt.Sprintf("missing %s: %q", name, why))
		}
	}
	if len(names) == 0 {
		return "none"
	}
	sort.Strings(names)
	sum := sha256.Sum256([]byte(strings.Join(names, "\n")))
	return hex.EncodeToString(sum[:])
}
