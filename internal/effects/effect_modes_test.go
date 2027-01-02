package effects

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/trace"
)

func TestEffectModeStacks_PushPopAndLifecycle(t *testing.T) {
	ctx := NewEffContext(nil)

	if ctx.CurrentClockMode() != "wall" || ctx.CurrentFSMode() != "real" || ctx.CurrentNetMode() != "live" {
		t.Fatalf("unexpected fresh defaults: clock=%q fs=%q net=%q",
			ctx.CurrentClockMode(), ctx.CurrentFSMode(), ctx.CurrentNetMode())
	}

	// Default modes are no-ops so stdlib bare wrappers never shadow an active mode.
	ctx.PushClockMode("pinned")
	ctx.PushClockMode("wall")
	ctx.PushClockMode("")
	if got := ctx.CurrentClockMode(); got != "pinned" {
		t.Fatalf("CurrentClockMode after default pushes = %q, want pinned", got)
	}
	ctx.PopClockMode("wall")
	if got := ctx.CurrentClockMode(); got != "pinned" {
		t.Fatalf("CurrentClockMode after Pop(wall) = %q, want pinned", got)
	}

	ctx.PushFSMode("fixture")
	ctx.PushNetMode("recorded")

	// WithBudget shares mode stacks (same execution).
	budgeted := ctx.WithBudget(nil)
	if budgeted.CurrentClockMode() != "pinned" || budgeted.CurrentFSMode() != "fixture" || budgeted.CurrentNetMode() != "recorded" {
		t.Fatalf("WithBudget dropped modes: clock=%q fs=%q net=%q",
			budgeted.CurrentClockMode(), budgeted.CurrentFSMode(), budgeted.CurrentNetMode())
	}

	// Clone resets mode stacks (per-request isolation).
	cloned := ctx.Clone().(*EffContext)
	if cloned.CurrentClockMode() != "wall" || cloned.CurrentFSMode() != "real" || cloned.CurrentNetMode() != "live" {
		t.Fatalf("Clone leaked modes: clock=%q fs=%q net=%q",
			cloned.CurrentClockMode(), cloned.CurrentFSMode(), cloned.CurrentNetMode())
	}

	// Original stays intact and unwinds cleanly.
	ctx.PopClockMode("pinned")
	ctx.PopFSMode("fixture")
	ctx.PopNetMode("recorded")
	if ctx.CurrentClockMode() != "wall" || ctx.CurrentFSMode() != "real" || ctx.CurrentNetMode() != "live" {
		t.Fatalf("modes did not unwind: clock=%q fs=%q net=%q",
			ctx.CurrentClockMode(), ctx.CurrentFSMode(), ctx.CurrentNetMode())
	}
}

func TestClockModePinned_RequiresSeedOrVirtualTime(t *testing.T) {
	t.Setenv("AILANG_SEED", "")
	ctx := NewEffContext(nil)
	ctx.Grant(NewCapability("Clock"))
	ctx.PushClockMode("pinned")
	defer ctx.PopClockMode("pinned")

	_, err := Call(ctx, "Clock", "now", nil)
	var pinnedErr *ClockPinnedNoSeedError
	if !errors.As(err, &pinnedErr) {
		t.Fatalf("Clock[mode=pinned] now() without seed: want *ClockPinnedNoSeedError, got %v", err)
	}
	if !strings.Contains(err.Error(), "CLOCK_PINNED_NO_SEED") {
		t.Errorf("error missing CLOCK_PINNED_NO_SEED: %v", err)
	}

	_, err = Call(ctx, "Clock", "sleep", []eval.Value{&eval.IntValue{Value: 10}})
	if !errors.As(err, &pinnedErr) {
		t.Fatalf("Clock[mode=pinned] sleep() without seed: want *ClockPinnedNoSeedError, got %v", err)
	}
}

func TestClockModePinned_DeterministicWithSeedAndVirtualTime(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(*EffContext)
	}{
		{"seed_nonzero", func(c *EffContext) { c.SetSeededModeSeed(42) }},
		{"seed_zero", func(c *EffContext) { c.SetSeededModeSeed(0) }},
		{"virtual_time", func(c *EffContext) { c.EnableVirtualTime() }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("AILANG_SEED", "")
			ctx := NewEffContext(nil)
			ctx.Grant(NewCapability("Clock"))
			tc.setup(ctx)
			ctx.PushClockMode("pinned")
			defer ctx.PopClockMode("pinned")

			v0, err := Call(ctx, "Clock", "now", nil)
			if err != nil {
				t.Fatalf("now() failed: %v", err)
			}
			if got := v0.(*eval.IntValue).Value; got != 0 {
				t.Fatalf("initial virtual now() = %d, want 0", got)
			}
			if _, err := Call(ctx, "Clock", "sleep", []eval.Value{&eval.IntValue{Value: 250}}); err != nil {
				t.Fatalf("sleep(250) failed: %v", err)
			}
			v1, err := Call(ctx, "Clock", "now", nil)
			if err != nil {
				t.Fatalf("second now() failed: %v", err)
			}
			if got := v1.(*eval.IntValue).Value; got != 250 {
				t.Fatalf("virtual now() after sleep(250) = %d, want 250", got)
			}
		})
	}
}

func TestFSModeFixture_RequiresSandboxAndConfines(t *testing.T) {
	t.Run("fails loudly without sandbox", func(t *testing.T) {
		ctx := NewEffContext(nil)
		ctx.Env.Sandbox = ""
		ctx.Grant(NewCapability("FS"))
		ctx.PushFSMode("fixture")
		defer ctx.PopFSMode("fixture")

		var noSandbox *FSFixtureNoSandboxError
		for _, tc := range []struct {
			op   string
			args []eval.Value
		}{
			{"readFile", []eval.Value{&eval.StringValue{Value: "a.txt"}}},
			{"exists", []eval.Value{&eval.StringValue{Value: "a.txt"}}},
			{"tempDir", []eval.Value{&eval.UnitValue{}}},
			{"pkgAssetPath", []eval.Value{&eval.StringValue{Value: "sunholo/demo"}, &eval.StringValue{Value: "x.txt"}}},
		} {
			_, err := Call(ctx, "FS", tc.op, tc.args)
			if !errors.As(err, &noSandbox) {
				t.Errorf("FS[mode=fixture] %s without sandbox: want *FSFixtureNoSandboxError, got %v", tc.op, err)
			}
			if err != nil && !strings.Contains(err.Error(), "FS_FIXTURE_NO_SANDBOX") {
				t.Errorf("FS[mode=fixture] %s error missing FS_FIXTURE_NO_SANDBOX: %v", tc.op, err)
			}
		}
	})

	t.Run("routes through sandbox and blocks escape", func(t *testing.T) {
		sandbox := t.TempDir()
		outside := t.TempDir()
		if err := os.WriteFile(filepath.Join(sandbox, "fixture.txt"), []byte("hello fixture"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("nope"), 0o644); err != nil {
			t.Fatal(err)
		}

		ctx := NewEffContext(nil)
		ctx.Env.Sandbox = sandbox
		defer ctx.CloseFSRoot()
		ctx.Grant(NewCapability("FS"))
		ctx.PushFSMode("fixture")
		defer ctx.PopFSMode("fixture")

		val, err := Call(ctx, "FS", "readFile", []eval.Value{&eval.StringValue{Value: "fixture.txt"}})
		if err != nil {
			t.Fatalf("readFile inside fixture sandbox failed: %v", err)
		}
		if got := val.(*eval.StringValue).Value; got != "hello fixture" {
			t.Fatalf("readFile = %q, want %q", got, "hello fixture")
		}

		if _, err := Call(ctx, "FS", "readFile", []eval.Value{&eval.StringValue{Value: filepath.Join(outside, "secret.txt")}}); err == nil {
			t.Fatal("escape attempt outside fixture sandbox succeeded, want error")
		}
	})
}

func TestNetModeRecorded_FailsLoudlyWithoutNetwork(t *testing.T) {
	ctx := NewEffContext(nil)
	ctx.Grant(NewCapability("Net"))
	ctx.PushNetMode("recorded")
	defer ctx.PopNetMode("recorded")

	emptyList := &eval.ListValue{}
	opts := &eval.RecordValue{Fields: map[string]eval.Value{"timeoutMs": &eval.IntValue{Value: 1000}}}

	cases := []struct {
		name string
		call func() (eval.Value, error)
	}{
		{"httpGet", func() (eval.Value, error) {
			return Call(ctx, "Net", "httpGet", []eval.Value{&eval.StringValue{Value: "https://example.invalid"}})
		}},
		{"httpPost", func() (eval.Value, error) {
			return Call(ctx, "Net", "httpPost", []eval.Value{&eval.StringValue{Value: "https://example.invalid"}, &eval.StringValue{Value: "{}"}})
		}},
		{"httpRequest", func() (eval.Value, error) {
			return NetHTTPRequest(ctx, []eval.Value{&eval.StringValue{Value: "GET"}, &eval.StringValue{Value: "https://example.invalid"}, emptyList, &eval.StringValue{Value: ""}})
		}},
		{"httpRequestBytes", func() (eval.Value, error) {
			return NetHTTPRequestBytes(ctx, []eval.Value{&eval.StringValue{Value: "POST"}, &eval.StringValue{Value: "https://example.invalid"}, emptyList, &eval.BytesValue{}})
		}},
		{"httpRequestWith", func() (eval.Value, error) {
			return NetHTTPRequestWith(ctx, []eval.Value{&eval.StringValue{Value: "GET"}, &eval.StringValue{Value: "https://example.invalid"}, emptyList, &eval.StringValue{Value: ""}, opts})
		}},
		{"httpRequestBytesWith", func() (eval.Value, error) {
			return NetHTTPRequestBytesWith(ctx, []eval.Value{&eval.StringValue{Value: "POST"}, &eval.StringValue{Value: "https://example.invalid"}, emptyList, &eval.BytesValue{}, opts})
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var recErr *NetRecordedNotSupportedError
			_, err := tc.call()
			if !errors.As(err, &recErr) {
				t.Fatalf("Net[mode=recorded] %s: want *NetRecordedNotSupportedError, got %v", tc.name, err)
			}
			if !strings.Contains(err.Error(), "NET_RECORDED_UNSUPPORTED") {
				t.Errorf("error missing NET_RECORDED_UNSUPPORTED: %v", err)
			}
		})
	}
}

func TestModedEffectTraceRecordsModeAndContract(t *testing.T) {
	sandbox := t.TempDir()
	if err := os.WriteFile(filepath.Join(sandbox, "f.txt"), []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx := NewEffContext(nil)
	ctx.Env.Sandbox = sandbox
	defer ctx.CloseFSRoot()
	ctx.SetSeededModeSeed(7)
	ctx.Grant(NewCapability("Clock"))
	ctx.Grant(NewCapability("FS"))
	ctx.Trace = trace.NewCollector()

	ctx.PushClockMode("pinned")
	if _, err := Call(ctx, "Clock", "now", nil); err != nil {
		t.Fatal(err)
	}
	ctx.PopClockMode("pinned")

	ctx.PushFSMode("fixture")
	if _, err := Call(ctx, "FS", "readFile", []eval.Value{&eval.StringValue{Value: "f.txt"}}); err != nil {
		t.Fatal(err)
	}
	ctx.PopFSMode("fixture")

	events := ctx.Trace.Events()
	var sawClock, sawFS bool
	for _, ev := range events {
		if ev.Effect == nil {
			continue
		}
		if ev.Effect.EffectName == "Clock" && ev.Effect.Mode == "pinned" && ev.Effect.Contract == "deterministic" {
			sawClock = true
		}
		if ev.Effect.EffectName == "FS" && ev.Effect.Mode == "fixture" && ev.Effect.Contract == "deterministic" {
			sawFS = true
		}
	}
	if !sawClock {
		t.Errorf("missing Clock pinned/deterministic trace event in %#v", events)
	}
	if !sawFS {
		t.Errorf("missing FS fixture/deterministic trace event in %#v", events)
	}
}
