package motoko

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/pkg/riglease"
)

type recordingRigAcquirer struct {
	mu       sync.Mutex
	children []string
	notified chan struct{}
}

func (r *recordingRigAcquirer) Acquire(_ context.Context, _ riglease.AcquireOptions) (bool, func(), error) {
	return true, func() {}, nil
}

func (r *recordingRigAcquirer) RegisterChild(pid int, execPath string) {
	r.mu.Lock()
	r.children = append(r.children, filepath.Base(execPath))
	r.mu.Unlock()
	if pid > 0 {
		select {
		case r.notified <- struct{}{}:
		default:
		}
	}
}

func (r *recordingRigAcquirer) registered() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]string, len(r.children))
	copy(out, r.children)
	return out
}

func TestRunRegisteredCommandRegistersBeforeWait(t *testing.T) {
	rec := &recordingRigAcquirer{notified: make(chan struct{}, 1)}
	riglease.RegisterAcquirer(rec)
	t.Cleanup(func() { riglease.RegisterAcquirer(nil) })

	cmd := exec.Command("sh", "-c", "sleep 0.4")
	done := make(chan error, 1)
	go func() { done <- runRegisteredCommand(cmd) }()

	select {
	case <-rec.notified:
		got := rec.registered()
		if len(got) == 0 || !strings.Contains(got[0], "sh") {
			t.Fatalf("registered children = %v, want sh", got)
		}
		if err := <-done; err != nil {
			t.Fatalf("wait: %v", err)
		}
	case <-time.After(300 * time.Millisecond):
		t.Fatal("child was not registered while it was still running")
	}
}

func TestRunRegisteredCommandStartFailureDoesNotRegister(t *testing.T) {
	rec := &recordingRigAcquirer{notified: make(chan struct{}, 1)}
	riglease.RegisterAcquirer(rec)
	t.Cleanup(func() { riglease.RegisterAcquirer(nil) })

	err := runRegisteredCommand(exec.Command(filepath.Join(t.TempDir(), "missing")))
	if err == nil {
		t.Fatal("expected start failure")
	}
	if got := rec.registered(); len(got) != 0 {
		t.Fatalf("start failure registered a child: %v", got)
	}
}
