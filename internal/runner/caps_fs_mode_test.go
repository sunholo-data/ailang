package runner

import (
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/iface"
	"github.com/sunholo-data/ailang/internal/policy"
	"github.com/sunholo-data/ailang/internal/types"
)

func TestGrantCapabilities_FSMode(t *testing.T) {
	t.Run("FS[mode=read] grants FS with read-only flag and meta", func(t *testing.T) {
		ctx := effects.NewEffContext(nil)
		if err := GrantCapabilities(ctx, "IO,FS[mode=read]"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !ctx.HasCap("IO") || !ctx.HasCap("FS") {
			t.Fatalf("expected IO and FS granted")
		}
		if !ctx.FSReadOnly() {
			t.Fatal("expected ctx.FSReadOnly() == true")
		}
		if got := ctx.Caps["FS"].Meta["mode"]; got != "read" {
			t.Fatalf("expected FS.Meta[mode]=read, got %#v", got)
		}
	})

	t.Run("FS[mode=write] grants read-write FS", func(t *testing.T) {
		ctx := effects.NewEffContext(nil)
		if err := GrantCapabilities(ctx, "FS[mode=write]"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !ctx.HasCap("FS") || ctx.FSReadOnly() {
			t.Fatalf("expected read-write FS, HasCap=%v FSReadOnly=%v", ctx.HasCap("FS"), ctx.FSReadOnly())
		}
		if got := ctx.Caps["FS"].Meta["mode"]; got != "write" {
			t.Fatalf("expected FS.Meta[mode]=write, got %#v", got)
		}
	})

	t.Run("duplicate identical FS[mode=read] is allowed", func(t *testing.T) {
		ctx := effects.NewEffContext(nil)
		if err := GrantCapabilities(ctx, "FS[mode=read],FS[mode=read]"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !ctx.FSReadOnly() {
			t.Fatal("expected read-only")
		}
	})

	t.Run("invalid and conflicting specs fail loudly with zero grants", func(t *testing.T) {
		cases := []struct {
			caps string
			want string
		}{
			{"IO,FS[mode=bogus]", "invalid mode"},
			{"IO,FS[foo=bar]", "unknown parameter"},
			{"IO,FS[]", "empty parameter"},
			{"IO,FS[mode]", "malformed parameter"},
			{"IO[mode=read]", "does not support parameters"},
			{"FS[mode=read", "malformed"},
			{"FS]", "malformed"},
			{"IO,FS,FS[mode=read]", "conflicting FS"},
			{"IO,FS[mode=read],FS[mode=write]", "conflicting FS"},
		}
		for _, tc := range cases {
			ctx := effects.NewEffContext(nil)
			err := GrantCapabilities(ctx, tc.caps)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("GrantCapabilities(%q): got err=%v, want substring %q", tc.caps, err, tc.want)
			}
			if ctx.HasCap("IO") || ctx.HasCap("FS") {
				t.Errorf("GrantCapabilities(%q): partially granted capabilities on error", tc.caps)
			}
		}
	})
}

func TestCapsPreflight_FSReadOnlySatisfiesFS(t *testing.T) {
	mod := &iface.Iface{
		Module: "test/fsread",
		Exports: map[string]*iface.IfaceItem{
			"main": {
				Name: "main",
				Type: &types.Scheme{
					Type: &types.TFunc2{
						EffectRow: &types.Row{
							Kind:   types.EffectRow,
							Labels: map[string]types.Type{"FS": types.TUnit, "IO": types.TUnit},
						},
						Return: types.TUnit,
					},
				},
			},
		},
	}

	gap, ok := entryCapsGap(mod, "main", "IO,FS[mode=read]")
	if !ok || len(gap.missing) != 0 {
		t.Fatalf("expected FS[mode=read] to satisfy FS; ok=%v gap=%+v", ok, gap)
	}
	if err := CheckMissingEntryCaps(mod, "main", "IO,FS[mode=read]"); err != nil {
		t.Fatalf("CheckMissingEntryCaps rejected FS[mode=read]: %v", err)
	}
	resolved, usedAuto, err := ExpandCapsFlag(mod, "main", "auto,FS[mode=read]")
	if err != nil || !usedAuto {
		t.Fatalf("ExpandCapsFlag failed: resolved=%q usedAuto=%v err=%v", resolved, usedAuto, err)
	}
	if strings.Contains(","+resolved+",", ",FS,") || !strings.Contains(resolved, "FS[mode=read]") {
		t.Fatalf("ExpandCapsFlag clobbered FS[mode=read]: %q", resolved)
	}
}

func TestApplyPolicy_FSReadOnlyMonotonic(t *testing.T) {
	// policy fs_read_only = true tightens a read-write context.
	ctx := effects.NewEffContext(nil)
	ApplyPolicy(ctx, &policy.Resolved{Mode: policy.ModeRestricted, FSReadOnly: true})
	if !ctx.FSReadOnly() {
		t.Fatal("expected ApplyPolicy to enable FSReadOnly")
	}

	// policy fs_read_only = false never clears CLI FS[mode=read].
	ctx2 := effects.NewEffContext(nil)
	if err := GrantCapabilities(ctx2, "FS[mode=read]"); err != nil {
		t.Fatal(err)
	}
	ApplyPolicy(ctx2, &policy.Resolved{Mode: policy.ModeRestricted, FSReadOnly: false})
	if !ctx2.FSReadOnly() {
		t.Fatal("expected ApplyPolicy(FSReadOnly=false) to preserve CLI FS[mode=read]")
	}
}
