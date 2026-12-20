package pipeline

import (
	"strings"

	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/elaborate"
	"github.com/sunholo-data/ailang/internal/types"
)

// rowVariantDemand records one inline test row whose call instantiates a
// non-default numeric variant (#2392).
type rowVariantDemand struct {
	testName    string
	funcName    string
	floats      []bool
	variantName string
}

// resolveInlineRowVariants determines which inline test rows instantiate a
// non-default numeric variant (`inc$numF`, `pairInc$numIF`, ...) (#2392).
//
// When checked is true, checkBodies have already been inferred and finalized on
// tc, so their call-site references are read directly. When checked is false
// (SkipTestRowValidation), only rows of functions with numeric variants are
// probed on an isolated clone of tc, and failing rows are skipped silently so
// a bad neighbor never poisons the module compile.
func resolveInlineRowVariants(
	checkBodies []elaborate.CheckBody,
	checked bool,
	tc *types.CoreTypeChecker,
	moduleTypeEnv *types.TypeEnv,
) (map[string]string, []rowVariantDemand) {
	if len(checkBodies) == 0 || tc == nil || len(tc.NumericDecls()) == 0 {
		return nil, nil
	}
	numDecls := tc.NumericDecls()
	var rowVariants map[string]string
	var demands []rowVariantDemand
	for _, b := range checkBodies {
		if b.Kind != "test row" {
			continue
		}
		v := rowCallVar(b.Expr)
		if v == nil || len(numDecls[v.Name]) == 0 {
			continue
		}
		testName := rowNameToTestName(b.Name)
		if testName == "" {
			continue
		}
		var floats []bool
		var err error
		if checked {
			floats, err = tc.NumericRefInstance(v.ID(), nil)
		} else {
			probe := tc.CloneForRowProbe()
			if _, _, _, _, inferErr := probe.InferWithConstraints(b.Expr, moduleTypeEnv); inferErr != nil {
				continue
			}
			probe.FinalizeSubstitutions()
			floats, err = probe.NumericRefInstance(v.ID(), nil)
		}
		if err != nil || len(floats) == 0 {
			continue
		}
		variant := types.NumVariantName(v.Name, floats)
		if variant == v.Name {
			continue
		}
		if rowVariants == nil {
			rowVariants = make(map[string]string)
		}
		rowVariants[testName] = variant
		if !checked {
			demands = append(demands, rowVariantDemand{
				testName:    testName,
				funcName:    v.Name,
				floats:      floats,
				variantName: variant,
			})
		}
	}
	return rowVariants, demands
}

// rowCallVar extracts the callee *core.Var from an elaborated inline row
// (`if true then f(args...) else expected`; elaborate/check_bodies.go).
func rowCallVar(expr core.CoreExpr) *core.Var {
	ifExpr, ok := expr.(*core.If)
	if !ok {
		return nil
	}
	app, ok := ifExpr.Then.(*core.App)
	if !ok {
		return nil
	}
	v, _ := app.Func.(*core.Var)
	return v
}

// rowNameToTestName converts elaborate's "<func> row <n>" check-body name to
// internal/testing's "<func>_test_<n>" test name.
func rowNameToTestName(name string) string {
	idx := strings.LastIndex(name, " row ")
	if idx <= 0 {
		return ""
	}
	return name[:idx] + "_test_" + name[idx+len(" row "):]
}
