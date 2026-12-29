package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/pkg"
)

// okAilang answers every command the publish path runs. Only the package check
// takes measurable time.
const okAilang = `case "$1 $2" in
"check --package") sleep 0.4 ;;
"check --strict-bytecode") echo '{"passed":true}' ;;
"verify --package") echo '{"schema":"ailang.package-verify/v1"}' ;;
"--version "*) echo "AILANG v0.0.0-test" ;;
*) echo "not faked: $*" >&2; exit 1 ;;
esac
`

func TestPublish_BanksCheckCost(t *testing.T) {
	fakeAilang(t, okAilang)
	setLimits(t, childLimits{check: 10 * time.Second, verify: 10 * time.Second, strict: 10 * time.Second, readRSS: fixedRSS(241 << 20)})

	w := postFixtureTarball(t, &validator{}, "flat_self_import", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("publish = %d: %s", w.Code, w.Body.String())
	}
	var meta pkg.PackageMetadata
	if err := json.Unmarshal(w.Body.Bytes(), &meta); err != nil {
		t.Fatal(err)
	}
	if meta.Validation.CheckPeakRSS != 241<<20 {
		t.Errorf("check_peak_rss = %d, want %d", meta.Validation.CheckPeakRSS, 241<<20)
	}
	if ms := meta.Validation.CheckWallMS; ms < 300 || ms > 9000 {
		t.Errorf("check_wall_ms = %d, want about 400", ms)
	}
}

func TestPublish_UnsampledPeakIsOmitted(t *testing.T) {
	fakeAilang(t, okAilang)
	none := func(int) (uint64, bool) { return 0, false }
	setLimits(t, childLimits{check: 10 * time.Second, verify: 10 * time.Second, strict: 10 * time.Second, readRSS: none})

	w := postFixtureTarball(t, &validator{}, "flat_self_import", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("publish = %d: %s", w.Code, w.Body.String())
	}
	if strings.Contains(w.Body.String(), "check_peak_rss") {
		t.Errorf("a peak nobody measured was banked:\n%s", w.Body.String())
	}
}

func TestPublish_OverBudgetIs422WithEnvironment(t *testing.T) {
	fakeAilang(t, "exec sleep 30\n")
	setLimits(t, childLimits{check: 10 * time.Second, verify: time.Second, strict: time.Second, readRSS: fixedRSS(903 << 20)})
	old := budget
	budget = testBudget()
	t.Cleanup(func() { budget = old })

	w := postFixtureTarball(t, &validator{}, "flat_self_import", nil)
	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("publish = %d, want 422: %s", w.Code, w.Body.String())
	}
	var resp map[string]string
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"memory budget (896 MiB; observed 903 MiB)", "GOMEMLIMIT=832MiB", "limit 1024 MiB"} {
		if !strings.Contains(resp["error"], want) {
			t.Errorf("422 body is missing %q:\n%s", want, resp["error"])
		}
	}
}

// The package check runs paced; a compile failure stays a 400.
func TestPublish_CheckChildIsPacedAndFailureStays400(t *testing.T) {
	fakeAilang(t, `echo "limit=$GOMEMLIMIT"; exit 1`+"\n")
	old := budget
	budget = testBudget()
	t.Cleanup(func() { budget = old })

	w := postFixtureTarball(t, &validator{}, "flat_self_import", nil)
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "limit=832MiB") {
		t.Fatalf("publish = %d: %s", w.Code, w.Body.String())
	}
}
