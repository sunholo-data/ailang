package testing

import "testing"

func TestAddPropertyResult_VacuousSkipClassification(t *testing.T) {
	tests := []struct {
		name     string
		kind     string
		testsRun int
		want     int
	}{
		{name: "no generator", kind: SkipKindNoGenerator, testsRun: 0, want: 1},
		{name: "unsupported", kind: SkipKindUnsupported, testsRun: 0, want: 1},
		{name: "empty fails closed", kind: "", testsRun: 0, want: 1},
		{name: "out of contract zero executed is vacuous", kind: SkipKindOutOfContract, testsRun: 0, want: 1},
		{name: "out of contract with executed cases forgiven", kind: SkipKindOutOfContract, testsRun: 1, want: 0},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			result := NewSuiteResult("test.ail")
			result.AddPropertyResult(PropertyResult{
				Status:   StatusSkip,
				SkipKind: tc.kind,
				TestsRun: tc.testsRun,
			})
			if result.VacuousSkips != tc.want {
				t.Fatalf("expected %d vacuous skips, got %d", tc.want, result.VacuousSkips)
			}
		})
	}
}
