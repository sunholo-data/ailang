package executor

import (
	"reflect"
	"testing"

	"github.com/sunholo-data/ailang/internal/config"
)

func TestEvalExtras(t *testing.T) {
	t.Setenv(config.EnvEvalExtras, "")
	if got, err := EvalExtras("pi"); err != nil || got != nil {
		t.Fatalf("unset: got %q, %v", got, err)
	}
	t.Setenv(config.EnvEvalExtras, " pi:b, opencode:ailang-docs ,pi:a,pi:b")
	got, err := EvalExtras("pi")
	if err != nil || !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Fatalf("pi: got %q, %v", got, err)
	}
	if s := FormatEvalExtras("pi", got); s != "pi:a,pi:b" {
		t.Errorf("format = %q", s)
	}
	if s := FormatEvalExtras("pi", nil); s != EvalExtrasNone {
		t.Errorf("format of nothing = %q", s)
	}
	// A bad entry fails every harness, not only the one it names.
	for _, bad := range []string{"examples-search", "pi:", "claude:use-ailang", "pi:../x"} {
		t.Setenv(config.EnvEvalExtras, bad)
		if _, err := EvalExtras("opencode"); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}
