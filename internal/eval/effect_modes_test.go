package eval

import (
	"testing"

	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/types"
)

type effectModeRecorder struct {
	events []string
}

func (r *effectModeRecorder) PushClockMode(mode string) {
	r.events = append(r.events, "push:Clock:"+mode)
}
func (r *effectModeRecorder) PopClockMode(mode string) {
	r.events = append(r.events, "pop:Clock:"+mode)
}
func (r *effectModeRecorder) PushFSMode(mode string)  { r.events = append(r.events, "push:FS:"+mode) }
func (r *effectModeRecorder) PopFSMode(mode string)   { r.events = append(r.events, "pop:FS:"+mode) }
func (r *effectModeRecorder) PushNetMode(mode string) { r.events = append(r.events, "push:Net:"+mode) }
func (r *effectModeRecorder) PopNetMode(mode string)  { r.events = append(r.events, "pop:Net:"+mode) }

func effectModeFnType(effect string, mode string) *types.TFunc2 {
	var params map[string]map[string]string
	if mode != "" {
		params = map[string]map[string]string{effect: {"mode": mode}}
	}
	return &types.TFunc2{
		Params: []types.Type{types.TInt},
		Return: types.TInt,
		EffectRow: &types.Row{
			Kind:   types.EffectRow,
			Labels: map[string]types.Type{effect: types.Unit()},
			Params: params,
		},
	}
}

func TestEffectModes_ExtractedFromType(t *testing.T) {
	if got := extractClockMode(effectModeFnType("Clock", "pinned")); got != "pinned" {
		t.Errorf("extractClockMode(pinned) = %q, want pinned", got)
	}
	if got := extractClockMode(effectModeFnType("Clock", "wall")); got != "" {
		t.Errorf("extractClockMode(wall) = %q, want empty", got)
	}
	if got := extractClockMode(effectModeFnType("Clock", "")); got != "" {
		t.Errorf("extractClockMode(bare) = %q, want empty", got)
	}

	if got := extractFSMode(effectModeFnType("FS", "fixture")); got != "fixture" {
		t.Errorf("extractFSMode(fixture) = %q, want fixture", got)
	}
	if got := extractFSMode(effectModeFnType("FS", "real")); got != "" {
		t.Errorf("extractFSMode(real) = %q, want empty", got)
	}

	if got := extractNetMode(effectModeFnType("Net", "recorded")); got != "recorded" {
		t.Errorf("extractNetMode(recorded) = %q, want recorded", got)
	}
	if got := extractNetMode(effectModeFnType("Net", "live")); got != "" {
		t.Errorf("extractNetMode(live) = %q, want empty", got)
	}
}

func TestEffectModes_PushedAndPoppedAndNonReplaceable(t *testing.T) {
	rec := &effectModeRecorder{}
	e := NewCoreEvaluator()
	e.SetEffContext(rec)

	fn := &FunctionValue{
		Params:          []string{"x"},
		Body:            &core.Var{Name: "x"},
		Env:             NewEnvironment(),
		EffectClockMode: "pinned",
		EffectFSMode:    "fixture",
		EffectNetMode:   "recorded",
	}

	if e.replaceable(fn) {
		t.Fatal("function declaring Clock/FS/Net modes must not be tail-replaceable")
	}

	res, err := e.CallFunction(fn, []Value{&IntValue{Value: 7}})
	if err != nil {
		t.Fatalf("CallFunction: %v", err)
	}
	if res.(*IntValue).Value != 7 {
		t.Fatalf("got %v, want 7", res)
	}

	want := []string{
		"push:Clock:pinned",
		"push:FS:fixture",
		"push:Net:recorded",
		"pop:Net:recorded",
		"pop:FS:fixture",
		"pop:Clock:pinned",
	}
	if len(rec.events) != len(want) {
		t.Fatalf("events = %v, want %v", rec.events, want)
	}
	for i := range want {
		if rec.events[i] != want[i] {
			t.Errorf("event[%d] = %q, want %q", i, rec.events[i], want[i])
		}
	}
}
