package pkg

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestBuildModuleIfaces_MatchesSingleModule(t *testing.T) {
	mods := []v2Module{
		{"test/pkg/a", "export func a() -> int = 1\n"},
		{"test/pkg/b", "import ./a (a)\nexport func b() -> int = a() + 1\n"},
	}
	dir, manifest := writeV2Package(t, mods, nil)
	lim := DefaultPublishLimits()

	batch, err := BuildModuleIfaces(context.Background(), dir, []string{"test/pkg/a", "test/pkg/b", "test/pkg/a"}, lim)
	if err != nil {
		t.Fatalf("BuildModuleIfaces: %v", err)
	}
	if len(batch) != 2 {
		t.Fatalf("len(batch) = %d, want 2", len(batch))
	}
	for _, modPath := range manifest.Exports.Modules {
		single, err := BuildModuleIface(context.Background(), dir, modPath, lim)
		if err != nil {
			t.Fatalf("BuildModuleIface(%s): %v", modPath, err)
		}
		gotJSON, err := json.Marshal(batch[modPath])
		if err != nil {
			t.Fatalf("marshal batch[%s]: %v", modPath, err)
		}
		wantJSON, err := json.Marshal(single)
		if err != nil {
			t.Fatalf("marshal single[%s]: %v", modPath, err)
		}
		if !reflect.DeepEqual(gotJSON, wantJSON) {
			t.Fatalf("batch[%s] != single[%s]\ngot:  %s\nwant: %s", modPath, modPath, gotJSON, wantJSON)
		}
	}
}

func TestBuildModuleIfaces_EmptyList(t *testing.T) {
	dir, _ := writeV2Package(t, []v2Module{{"test/pkg/a", "export func a() -> int = 1\n"}}, nil)
	got, err := BuildModuleIfaces(context.Background(), dir, nil, DefaultPublishLimits())
	if err != nil {
		t.Fatalf("BuildModuleIfaces(nil): %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("len(got) = %d, want 0", len(got))
	}
}

func TestBuildModuleIfaces_OverallDeadline(t *testing.T) {
	dir := writeIfaceFixture(t, "test/pkg/main", validIfaceModule)
	ready := filepath.Join(t.TempDir(), "ready")
	withIfaceHelper(t, "block", map[string]string{"AILANG_IFACE_READY_MARKER": ready})

	lim := DefaultPublishLimits()
	lim.Overall = 150 * time.Millisecond
	_, err := BuildModuleIfaces(context.Background(), dir, []string{"test/pkg/main"}, lim)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("BuildModuleIfaces error = %v, want context.DeadlineExceeded", err)
	}
	if !strings.Contains(err.Error(), "timed out after 150ms") {
		t.Fatalf("BuildModuleIfaces error = %q, want overall timeout message", err.Error())
	}
}
