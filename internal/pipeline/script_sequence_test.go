package pipeline_test

import (
	"testing"

	"github.com/sunholo-data/ailang/internal/pipeline"
)

func TestScriptSequence(t *testing.T) {
	run := func(code string) (pipeline.Result, error) {
		return pipeline.Run(pipeline.Config{Mode: pipeline.ModeEval}, pipeline.Source{Code: code})
	}
	result, err := run("1 + 1\n2 + 2")
	if err != nil {
		t.Fatal(err)
	}
	if got := result.Value.String(); got != "4" {
		t.Errorf("last script expression = %s, want 4", got)
	}
	bound, err := run("let x = 3\nx + 1\nx * 2")
	if err != nil {
		t.Fatal(err)
	}
	if got := bound.Value.String(); got != "6" {
		t.Errorf("script with binding = %s, want 6", got)
	}
	for _, code := range []string{"1\ntrue + 2", "true + 2\n1"} {
		if _, err := run(code); err == nil {
			t.Errorf("expected type error in %q", code)
		}
	}
}
