package agy

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

func realKeychainState(t *testing.T) string {
	t.Helper()
	a, _ := exec.Command("/usr/bin/security", "list-keychains", "-d", "user").CombinedOutput()
	b, _ := exec.Command("/usr/bin/security", "default-keychain", "-d", "user").CombinedOutput()
	return string(a) + string(b)
}

// keychainStatusJS prints a keychain's status bits. SecKeychainGetStatus only reads
// them. `security show-keychain-info` is no substitute: on a locked keychain it asks for
// the password, in a dialog on a desktop and on the terminal elsewhere.
const keychainStatusJS = `
ObjC.bindFunction('SecKeychainOpen', ['int', ['char *', 'void **']]);
ObjC.bindFunction('SecKeychainGetStatus', ['int', ['void *', 'unsigned int *']]);
ObjC.import('Security');
function run(argv) {
  var kc = Ref(), status = Ref();
  var rc = $.SecKeychainOpen(argv[0], kc) || $.SecKeychainGetStatus(kc[0], status);
  if (rc) throw new Error('Security framework error ' + rc);
  return String(status[0]);
}`

// keychainUnlocked reports whether kc is unlocked, without raising a dialog.
func keychainUnlocked(t *testing.T, home, kc string) bool {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/usr/bin/osascript", "-l", "JavaScript", "-e", keychainStatusJS, kc)
	cmd.Env = []string{"PATH=/usr/bin:/bin", "HOME=" + home}
	cmd.WaitDelay = 2 * time.Second
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("read the status of %s: %v: %s", kc, err, out)
	}
	status, err := strconv.ParseUint(strings.TrimSpace(string(out)), 10, 32)
	if err != nil {
		t.Fatalf("status of %s: %q", kc, out)
	}
	return status&1 != 0 // kSecUnlockStateStatus
}

// Against the real `security` tool: the route HOME gets its own locked default keychain,
// a second call reuses it, and the operator's own keychain setup is untouched.
func TestEnsureLockedKeychain_Darwin(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS only")
	}
	home := t.TempDir()
	before := realKeychainState(t)

	if err := EnsureLockedKeychain(home); err != nil {
		t.Fatal(err)
	}
	kc := keychainPath(home)
	st, err := os.Stat(kc)
	if err != nil {
		t.Fatalf("keychain not created: %v", err)
	}
	if out, _ := securityRun(home, "default-keychain", "-d", "user"); !strings.Contains(string(out), kc) {
		t.Fatalf("default keychain under the route HOME = %q, want %s", out, kc)
	}
	if keychainUnlocked(t, home, kc) {
		t.Fatal("keychain is unlocked; agy would write to it")
	}
	// The probe can tell: the same keychain type, unlocked, reads as unlocked.
	control := filepath.Join(home, "control.keychain-db")
	for _, args := range [][]string{{"create-keychain", "-p", "x", control}, {"unlock-keychain", "-p", "x", control}} {
		if out, err := securityRun(home, args...); err != nil {
			t.Fatalf("control keychain: %v: %s", err, out)
		}
	}
	if !keychainUnlocked(t, home, control) {
		t.Fatal("an unlocked keychain reads as locked: the check above proves nothing")
	}

	if err := EnsureLockedKeychain(home); err != nil {
		t.Fatalf("second call: %v", err)
	}
	if st2, _ := os.Stat(kc); !st2.ModTime().Equal(st.ModTime()) || st2.Size() != st.Size() {
		t.Fatal("second call recreated the keychain")
	}
	if after := realKeychainState(t); after != before {
		t.Fatalf("operator keychain setup changed:\nbefore %s\nafter  %s", before, after)
	}
}

func TestEnsureLockedKeychain_NoHomeIsNoop(t *testing.T) {
	calls := 0
	old := securityRun
	t.Cleanup(func() { securityRun = old })
	securityRun = func(string, ...string) ([]byte, error) { calls++; return nil, nil }
	if err := EnsureLockedKeychain(""); err != nil || calls != 0 {
		t.Fatalf("empty home: err=%v calls=%d", err, calls)
	}
}
