package eval_analysis

// Headline-KPI publish path (M-COST-PER-SUCCESS-KPI, M2).
//
// This snapshots the canonical observatory cost-per-verified-success result into
// latest.json under an ADDITIVE `headlineKpis.costPerVerifiedSuccess` object. It
// does NOT recompute anything: the object is the very same struct the CLI
// (--json) and the HTTP handler serialize, round-tripped through JSON so the
// nested keys/values are field-for-field identical (the sprint's core contract).

import (
	"encoding/json"
	"fmt"
	"reflect"
)

// HeadlineKpiCostPerVerifiedSuccess is the map key under headlineKpis.
const HeadlineKpiCostPerVerifiedSuccess = "costPerVerifiedSuccess"

// HeadlineKpiMotokoHarnessComparison is the additive map key under headlineKpis
// for the paired motoko vs pi vs opencode cross-harness KPI (Motoko Mission Row 23).
const HeadlineKpiMotokoHarnessComparison = "motokoHarnessComparison"

func isNilResult(v any) bool {
	if v == nil {
		return true
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Ptr, reflect.Interface, reflect.Slice, reflect.Map:
		return rv.IsNil()
	}
	return false
}

// headlineKpiObject marshals the canonical KPI result into the additive object
// stored in latest.json. It round-trips the struct through JSON so the published
// snapshot is byte-for-byte the same shape the CLI/HTTP surfaces emit — there is
// exactly one source of truth for the field names and values.
func headlineKpiObject(res any) (map[string]interface{}, error) {
	if isNilResult(res) {
		return nil, fmt.Errorf("cost-per-verified-success result is nil")
	}
	raw, err := json.Marshal(res)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal KPI result: %w", err)
	}
	var obj map[string]interface{}
	if err := json.Unmarshal(raw, &obj); err != nil {
		return nil, fmt.Errorf("failed to decode KPI result: %w", err)
	}
	return obj, nil
}

// AttachHeadlineKpi snapshots the canonical cost-per-verified-success result into
// the dashboard's additive headlineKpis map. Existing dashboard fields are left
// untouched. Returns an error rather than silently publishing a partial/absent
// KPI (NO SILENT FALLBACKS).
//
// Accepts any JSON-serializable KPI struct (e.g. *observatory.CostPerVerifiedSuccessResult)
// so eval_analysis stays decoupled from internal/ops/observatory (M-PLATFORM-SPLIT P3A-M1).
func AttachHeadlineKpi(dashboard *DashboardJSON, res any) error {
	if dashboard == nil {
		return fmt.Errorf("dashboard is nil")
	}
	obj, err := headlineKpiObject(res)
	if err != nil {
		return err
	}
	if dashboard.HeadlineKpis == nil {
		dashboard.HeadlineKpis = make(map[string]interface{})
	}
	dashboard.HeadlineKpis[HeadlineKpiCostPerVerifiedSuccess] = obj
	return nil
}

// AttachMotokoHarnessKpi snapshots a paired cross-harness KPI report into the
// dashboard's additive headlineKpis map under HeadlineKpiMotokoHarnessComparison.
func AttachMotokoHarnessKpi(dashboard *DashboardJSON, res *HarnessKPIReport) error {
	if dashboard == nil {
		return fmt.Errorf("dashboard is nil")
	}
	if res == nil {
		return fmt.Errorf("motoko harness KPI report is nil")
	}
	obj, err := headlineKpiObject(res)
	if err != nil {
		return err
	}
	if dashboard.HeadlineKpis == nil {
		dashboard.HeadlineKpis = make(map[string]interface{})
	}
	dashboard.HeadlineKpis[HeadlineKpiMotokoHarnessComparison] = obj
	return nil
}
