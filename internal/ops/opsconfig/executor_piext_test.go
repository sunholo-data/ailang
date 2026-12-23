package opsconfig

import (
	"reflect"
	"testing"
)

func TestPiExtraExt(t *testing.T) {
	t.Setenv(EnvPiExtraExt, "")
	if got := PiExtraExt(); got != nil {
		t.Fatalf("unset: got %v, want nil", got)
	}
	t.Setenv(EnvPiExtraExt, " /a/x.ts, ,/b/y.ts ,")
	if got, want := PiExtraExt(), []string{"/a/x.ts", "/b/y.ts"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
