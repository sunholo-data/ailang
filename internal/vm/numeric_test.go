package vm_test

import "testing"

// Pure-AILANG std/numeric (#2904): comprehensive unit & edge-case tests
// verified for exact parity and determinism across Evaluator and Bytecode VM.

const numericInterpAndBinsSource = `module numeric_interp
import std/numeric (clampFloat, lerp, interp1d, lookupBin)
import std/option (Option, Some, None)
import std/math (absFloat, isNaN)
import std/string (join)

func approx(a: float, b: float, tol: float) -> bool =
  absFloat(a - b) <= tol

func checkOptApprox(label: string, got: Option[float], want: float, tol: float) -> string =
  match got {
    Some(v) => if approx(v, want, tol) then "${label}:OK" else "${label}:FAIL(got=${show(v)},want=${show(want)})",
    None => "${label}:FAIL(got=None,want=${show(want)})"
  }

func checkOptNone(label: string, got: Option[float]) -> string =
  match got {
    None => "${label}:OK",
    Some(v) => "${label}:FAIL(got=Some(${show(v)}),want=None)"
  }

func checkApprox(label: string, got: float, want: float, tol: float) -> string =
  if approx(got, want, tol) then "${label}:OK" else "${label}:FAIL(got=${show(got)},want=${show(want)})"

export func main() -> string {
  let xs = [0.0, 10.0, 20.0, 40.0];
  let ys = [0.0, 100.0, 150.0, 250.0];
  let bEdges = [0.0, 10.0, 20.0, 30.0];
  let bVals = [1.0, 2.0, 3.0];
  let tEdges = [10.0, 20.0, 30.0];
  let tVals = [100.0, 200.0, 300.0];
  let checks = [
    -- clampFloat
    checkApprox("clamp_in", clampFloat(5.0, 0.0, 10.0), 5.0, 1.0e-12),
    checkApprox("clamp_lo", clampFloat(-3.5, 0.0, 10.0), 0.0, 1.0e-12),
    checkApprox("clamp_hi", clampFloat(12.5, 0.0, 10.0), 10.0, 1.0e-12),
    checkApprox("clamp_eq", clampFloat(7.0, 7.0, 7.0), 7.0, 1.0e-12),
    if isNaN(clampFloat(0.0 / 0.0, 0.0, 10.0)) then "clamp_nan:OK" else "clamp_nan:FAIL",

    -- lerp
    checkApprox("lerp_0", lerp(10.0, 20.0, 0.0), 10.0, 1.0e-12),
    checkApprox("lerp_half", lerp(10.0, 20.0, 0.5), 15.0, 1.0e-12),
    checkApprox("lerp_1", lerp(10.0, 20.0, 1.0), 20.0, 1.0e-12),
    checkApprox("lerp_extrap", lerp(10.0, 20.0, 1.5), 25.0, 1.0e-12),

    -- interp1d
    checkOptApprox("interp_mid1", interp1d(xs, ys, 5.0), 50.0, 1.0e-12),
    checkOptApprox("interp_knot", interp1d(xs, ys, 10.0), 100.0, 1.0e-12),
    checkOptApprox("interp_mid2", interp1d(xs, ys, 15.0), 125.0, 1.0e-12),
    checkOptApprox("interp_mid3", interp1d(xs, ys, 30.0), 200.0, 1.0e-12),
    checkOptApprox("interp_clamp_lo", interp1d(xs, ys, -5.0), 0.0, 1.0e-12),
    checkOptApprox("interp_clamp_hi", interp1d(xs, ys, 100.0), 250.0, 1.0e-12),
    checkOptApprox("interp_single", interp1d([5.0], [42.0], 99.0), 42.0, 1.0e-12),
    checkOptApprox("interp_dup_x", interp1d([0.0, 1.0, 1.0, 2.0], [0.0, 10.0, 20.0, 30.0], 1.0), 20.0, 1.0e-12),
    checkOptNone("interp_empty", interp1d([], [], 1.0)),
    checkOptNone("interp_mismatch", interp1d([0.0, 1.0], [0.0], 0.5)),
    checkOptNone("interp_nan", interp1d(xs, ys, 0.0 / 0.0)),

    -- lookupBin: N+1 boundary edges
    checkOptNone("bin_b_below", lookupBin(bEdges, bVals, -0.1)),
    checkOptApprox("bin_b_lo", lookupBin(bEdges, bVals, 0.0), 1.0, 1.0e-12),
    checkOptApprox("bin_b_mid0", lookupBin(bEdges, bVals, 9.9), 1.0, 1.0e-12),
    checkOptApprox("bin_b_edge1", lookupBin(bEdges, bVals, 10.0), 2.0, 1.0e-12),
    checkOptApprox("bin_b_edge2", lookupBin(bEdges, bVals, 20.0), 3.0, 1.0e-12),
    checkOptApprox("bin_b_hi", lookupBin(bEdges, bVals, 30.0), 3.0, 1.0e-12),
    checkOptNone("bin_b_above", lookupBin(bEdges, bVals, 30.1)),

    -- lookupBin: N threshold edges
    checkOptNone("bin_t_below", lookupBin(tEdges, tVals, 9.9)),
    checkOptApprox("bin_t_e0", lookupBin(tEdges, tVals, 10.0), 100.0, 1.0e-12),
    checkOptApprox("bin_t_mid0", lookupBin(tEdges, tVals, 19.9), 100.0, 1.0e-12),
    checkOptApprox("bin_t_e1", lookupBin(tEdges, tVals, 20.0), 200.0, 1.0e-12),
    checkOptApprox("bin_t_e2", lookupBin(tEdges, tVals, 30.0), 300.0, 1.0e-12),
    checkOptApprox("bin_t_above", lookupBin(tEdges, tVals, 999.0), 300.0, 1.0e-12),

    -- lookupBin: invalid cases
    checkOptNone("bin_empty", lookupBin([], [], 1.0)),
    checkOptNone("bin_mismatch", lookupBin([0.0, 1.0, 2.0, 3.0], [1.0, 2.0], 1.5)),
    checkOptNone("bin_nan", lookupBin(bEdges, bVals, 0.0 / 0.0))
  ];
  join(",", checks)
}
`

const numericLinalgSource = `module numeric_linalg
import std/numeric (dot, matvec, transpose, matmul, solveLinear)
import std/option (Option, Some, None)
import std/list (all, length, zip)
import std/math (absFloat)
import std/string (join)

func approx(a: float, b: float, tol: float) -> bool =
  absFloat(a - b) <= tol

func vecApprox(a: [float], b: [float], tol: float) -> bool =
  length(a) == length(b) && all(\p. match p { (x, y) => approx(x, y, tol) }, zip(a, b))

func matApprox(a: [[float]], b: [[float]], tol: float) -> bool =
  length(a) == length(b) && all(\p. match p { (r1, r2) => vecApprox(r1, r2, tol) }, zip(a, b))

func checkOptVec(label: string, got: Option[[float]], want: [float], tol: float) -> string =
  match got {
    Some(v) => if vecApprox(v, want, tol) then "${label}:OK" else "${label}:FAIL(${show(v)})",
    None => "${label}:FAIL(None)"
  }

func checkOptMat(label: string, got: Option[[[float]]], want: [[float]], tol: float) -> string =
  match got {
    Some(m) => if matApprox(m, want, tol) then "${label}:OK" else "${label}:FAIL(${show(m)})",
    None => "${label}:FAIL(None)"
  }

export func main() -> string {
  let a = [[1.0, 2.0, 3.0], [4.0, 5.0, 6.0]];
  let b = [[7.0, 8.0], [9.0, 10.0], [11.0, 12.0]];
  let sys3 = [[2.0, 1.0, -1.0], [-3.0, -1.0, 2.0], [-2.0, 1.0, 2.0]];
  let rhs3 = [8.0, -11.0, -3.0];
  let pivSys = [[0.0, 2.0], [3.0, 4.0]];
  let pivRhs = [6.0, 18.0];
  let smallSys = [[1.0e-12, 0.0], [0.0, 2.0e-12]];
  let smallRhs = [3.0e-12, 8.0e-12];
  let checks = [
    -- dot
    match dot([1.0, 2.0, 3.0], [4.0, 5.0, 6.0]) { Some(v) => if approx(v, 32.0, 1.0e-12) then "dot_ok:OK" else "dot_ok:FAIL", None => "dot_ok:FAIL" },
    match dot([], []) { Some(v) => if approx(v, 0.0, 1.0e-12) then "dot_empty:OK" else "dot_empty:FAIL", None => "dot_empty:FAIL" },
    match dot([1.0], [1.0, 2.0]) { None => "dot_mismatch:OK", Some(_) => "dot_mismatch:FAIL" },

    -- matvec
    checkOptVec("matvec_ok", matvec(a, [1.0, 0.0, -1.0]), [-2.0, -2.0], 1.0e-12),
    checkOptVec("matvec_empty", matvec([], [1.0, 2.0]), [], 1.0e-12),
    match matvec(a, [1.0, 2.0]) { None => "matvec_mismatch:OK", Some(_) => "matvec_mismatch:FAIL" },
    match matvec([[1.0, 2.0], [3.0]], [1.0, 2.0]) { None => "matvec_ragged:OK", Some(_) => "matvec_ragged:FAIL" },

    -- transpose
    if matApprox(transpose(a), [[1.0, 4.0], [2.0, 5.0], [3.0, 6.0]], 1.0e-12) then "transpose_ok:OK" else "transpose_ok:FAIL",
    if matApprox(transpose([]), [], 1.0e-12) then "transpose_empty:OK" else "transpose_empty:FAIL",
    if matApprox(transpose([[]]), [], 1.0e-12) then "transpose_empty_row:OK" else "transpose_empty_row:FAIL",

    -- matmul
    checkOptMat("matmul_ok", matmul(a, b), [[58.0, 64.0], [139.0, 154.0]], 1.0e-12),
    checkOptMat("matmul_empty", matmul([], []), [], 1.0e-12),
    match matmul([], [[1.0]]) { None => "matmul_empty_mismatch:OK", Some(_) => "matmul_empty_mismatch:FAIL" },
    match matmul([[1.0, 2.0]], [[1.0, 2.0]]) { None => "matmul_inner_mismatch:OK", Some(_) => "matmul_inner_mismatch:FAIL" },
    match matmul([[1.0, 2.0], [3.0]], [[1.0], [2.0]]) { None => "matmul_ragged_a:OK", Some(_) => "matmul_ragged_a:FAIL" },

    -- solveLinear
    checkOptVec("solve_1x1", solveLinear([[4.0]], [10.0]), [2.5], 1.0e-12),
    checkOptVec("solve_3x3", solveLinear(sys3, rhs3), [2.0, 3.0, -1.0], 1.0e-10),
    checkOptVec("solve_pivot", solveLinear(pivSys, pivRhs), [2.0, 3.0], 1.0e-12),
    checkOptVec("solve_small_scale", solveLinear(smallSys, smallRhs), [3.0, 4.0], 1.0e-10),
    match solveLinear([[1.0, 2.0], [2.0, 4.0]], [3.0, 6.0]) { None => "solve_singular:OK", Some(_) => "solve_singular:FAIL" },
    match solveLinear([[0.0, 0.0], [0.0, 0.0]], [0.0, 0.0]) { None => "solve_zero:OK", Some(_) => "solve_zero:FAIL" },
    match solveLinear([], []) { None => "solve_empty:OK", Some(_) => "solve_empty:FAIL" },
    match solveLinear([[1.0, 2.0]], [1.0]) { None => "solve_nonsquare:OK", Some(_) => "solve_nonsquare:FAIL" },
    match solveLinear([[1.0, 2.0], [3.0, 4.0]], [1.0]) { None => "solve_rhs_mismatch:OK", Some(_) => "solve_rhs_mismatch:FAIL" },
    match solveLinear([[1.0, 2.0], [3.0]], [1.0, 2.0]) { None => "solve_ragged:OK", Some(_) => "solve_ragged:FAIL" }
  ];
  join(",", checks)
}
`

const numericFinanceStatsSource = `module numeric_fin_stats
import std/numeric (npv, crf, irr, mean, variance, sampleVariance, stdDev, median, quantile, trapezoid)
import std/option (Option, Some, None)
import std/math (absFloat)
import std/string (join)

func approx(a: float, b: float, tol: float) -> bool =
  absFloat(a - b) <= tol

func checkOptApprox(label: string, got: Option[float], want: float, tol: float) -> string =
  match got {
    Some(v) => if approx(v, want, tol) then "${label}:OK" else "${label}:FAIL(got=${show(v)},want=${show(want)})",
    None => "${label}:FAIL(got=None,want=${show(want)})"
  }

func checkOptNone(label: string, got: Option[float]) -> string =
  match got {
    None => "${label}:OK",
    Some(v) => "${label}:FAIL(got=Some(${show(v)}),want=None)"
  }

func checkApprox(label: string, got: float, want: float, tol: float) -> string =
  if approx(got, want, tol) then "${label}:OK" else "${label}:FAIL(got=${show(got)},want=${show(want)})"

export func main() -> string {
  let cfs = [-1000.0, 400.0, 400.0, 400.0];
  let sample = [2.0, 4.0, 4.0, 4.0, 5.0, 5.0, 7.0, 9.0];
  let unsorted = [9.0, 1.0, 5.0, 3.0, 7.0];
  let checks = [
    -- npv
    checkApprox("npv_empty", npv(0.1, []), 0.0, 1.0e-12),
    checkApprox("npv_zero_rate", npv(0.0, cfs), 200.0, 1.0e-12),
    checkApprox("npv_10pct", npv(0.1, [-100.0, 110.0]), 0.0, 1.0e-12),
    checkApprox("npv_multi", npv(0.1, cfs), -1000.0 + 400.0 / 1.1 + 400.0 / 1.21 + 400.0 / 1.331, 1.0e-10),

    -- crf
    checkOptApprox("crf_zero", crf(0.0, 10), 0.1, 1.0e-12),
    checkOptApprox("crf_5pct_10", crf(0.05, 10), 0.12950457496582722, 1.0e-12),
    checkOptApprox("crf_neg_rate", crf(-0.05, 10), 0.07460653593454877, 1.0e-12),
    checkOptApprox("crf_tiny", crf(1.0e-10, 10), 0.1, 1.0e-9),
    checkOptApprox("crf_large", crf(1000.0, 100), 1000.0, 1.0e-9),
    checkOptNone("crf_n0", crf(0.05, 0)),
    checkOptNone("crf_nneg", crf(0.05, -3)),
    checkOptNone("crf_rm1", crf(-1.0, 5)),
    checkOptNone("crf_rltm1", crf(-1.5, 5)),

    -- irr
    checkOptApprox("irr_simple", irr([-100.0, 110.0]), 0.1, 1.0e-10),
    match irr(cfs) {
      Some(r) => if approx(npv(r, cfs), 0.0, 1.0e-8) && approx(r, 0.0970102574, 1.0e-7) then "irr_multi:OK" else "irr_multi:FAIL(r=${show(r)})",
      None => "irr_multi:FAIL(None)"
    },
    checkOptApprox("irr_zero", irr([-100.0, 50.0, 50.0]), 0.0, 1.0e-10),
    checkOptApprox("irr_neg", irr([-100.0, 50.0]), -0.5, 1.0e-10),
    checkOptApprox("irr_high", irr([-100.0, 300.0]), 2.0, 1.0e-9),
    checkOptNone("irr_all_pos", irr([10.0, 20.0, 30.0])),
    checkOptNone("irr_all_neg", irr([-10.0, -20.0])),
    checkOptNone("irr_short", irr([-10.0])),
    checkOptNone("irr_empty", irr([])),

    -- stats
    checkOptApprox("mean_ok", mean(sample), 5.0, 1.0e-12),
    checkOptNone("mean_empty", mean([])),
    checkOptApprox("var_ok", variance(sample), 4.0, 1.0e-12),
    checkOptApprox("var_single", variance([42.0]), 0.0, 1.0e-12),
    checkOptNone("var_empty", variance([])),
    checkOptApprox("svar_ok", sampleVariance(sample), 32.0 / 7.0, 1.0e-12),
    checkOptNone("svar_single", sampleVariance([42.0])),
    checkOptNone("svar_empty", sampleVariance([])),
    checkOptApprox("std_ok", stdDev(sample), 2.0, 1.0e-12),
    checkOptNone("std_empty", stdDev([])),

    -- quantile & median
    checkOptApprox("med_odd", median(unsorted), 5.0, 1.0e-12),
    checkOptApprox("med_even", median([4.0, 1.0, 3.0, 2.0]), 2.5, 1.0e-12),
    checkOptApprox("med_single", median([7.0]), 7.0, 1.0e-12),
    checkOptNone("med_empty", median([])),
    checkOptApprox("q_0", quantile(unsorted, 0.0), 1.0, 1.0e-12),
    checkOptApprox("q_25", quantile(unsorted, 0.25), 3.0, 1.0e-12),
    checkOptApprox("q_75", quantile(unsorted, 0.75), 7.0, 1.0e-12),
    checkOptApprox("q_1", quantile(unsorted, 1.0), 9.0, 1.0e-12),
    checkOptApprox("q_interp", quantile([0.0, 10.0], 0.3), 3.0, 1.0e-12),
    checkOptNone("q_lo", quantile(unsorted, -0.01)),
    checkOptNone("q_hi", quantile(unsorted, 1.01)),
    checkOptNone("q_nan", quantile(unsorted, 0.0 / 0.0)),
    checkOptNone("q_elem_nan", quantile([1.0, 0.0 / 0.0, 2.0], 0.5)),

    -- trapezoid
    checkOptApprox("trap_linear", trapezoid([0.0, 2.0, 4.0], [0.0, 4.0, 8.0]), 16.0, 1.0e-12),
    checkOptApprox("trap_nonunif", trapezoid([0.0, 1.0, 4.0], [1.0, 3.0, 5.0]), 14.0, 1.0e-12),
    checkOptApprox("trap_single", trapezoid([3.0], [9.0]), 0.0, 1.0e-12),
    checkOptNone("trap_empty", trapezoid([], [])),
    checkOptNone("trap_mismatch", trapezoid([0.0, 1.0], [0.0]))
  ];
  join(",", checks)
}
`

func TestNumericInterpAndBinsBothEngines(t *testing.T) {
	assertAllChecksOk(t, "numeric_interp", numericInterpAndBinsSource)
}

func TestNumericLinalgBothEngines(t *testing.T) {
	assertAllChecksOk(t, "numeric_linalg", numericLinalgSource)
}

func TestNumericFinanceStatsBothEngines(t *testing.T) {
	assertAllChecksOk(t, "numeric_fin_stats", numericFinanceStatsSource)
}
