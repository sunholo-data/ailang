package pkg

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestValidationResult_CheckCostRoundTripsAndIsOptional(t *testing.T) {
	in := ValidationResult{Compiles: true, CheckPeakRSS: 251658240, CheckWallMS: 52300}
	data, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"check_peak_rss":251658240`, `"check_wall_ms":52300`} {
		if !strings.Contains(string(data), want) {
			t.Errorf("missing %s in %s", want, data)
		}
	}
	var out ValidationResult
	if err := json.Unmarshal(data, &out); err != nil || out != in {
		t.Errorf("round trip = %+v, %v", out, err)
	}

	// Records published before the fields existed.
	var old ValidationResult
	if err := json.Unmarshal([]byte(`{"compiles":true,"effects_valid":true,"ailang_version":"AILANG v0.56.0"}`), &old); err != nil {
		t.Fatal(err)
	}
	if old.CheckPeakRSS != 0 || old.CheckWallMS != 0 {
		t.Errorf("old record gained a cost: %+v", old)
	}
	data, err = json.Marshal(old)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "check_") {
		t.Errorf("unknown cost must be omitted: %s", data)
	}
}
