package riglock

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	config "github.com/sunholo-data/ailang/internal/ops/opsconfig"
)

// The 2026-11-30 incident: a holder lent the GPU, the borrower made its own lock,
// and the lender then died while waiting to take the lock back. Its release must
// leave the borrower's lock alone. These tests stand the borrower's lock up by
// hand, with a different holder and token, exactly as a second process would.

// borrowerTakesLock replaces the lock directory with one owned by someone else.
func borrowerTakesLock(t *testing.T, holder, token string) string {
	t.Helper()
	dir := os.Getenv(EnvLockDir)
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "holder"), []byte(holder+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if token != "" {
		if err := os.WriteFile(filepath.Join(dir, leaseFile), []byte(token+"\n"), 0o640); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestRelease_LeavesABorrowersLock(t *testing.T) {
	isolateYield(t)
	t.Setenv(config.EnvRigLease, "")
	ok, release, err := Acquire(NoWait)
	if err != nil || !ok {
		t.Fatalf("Acquire: ok=%v err=%v", ok, err)
	}
	dir := borrowerTakesLock(t, "43921 2026-11-30T09:34:54Z", "borrowers-token")
	release()
	if l := leaseAt(dir); !l.Held || l.Token != "borrowers-token" {
		t.Fatalf("release deleted a lock it no longer owned: %+v", l)
	}
}

// A borrower whose lock has no token (an older holder) is told apart by pid.
func TestRelease_LeavesATokenlessBorrowersLock(t *testing.T) {
	isolateYield(t)
	t.Setenv(config.EnvRigLease, "")
	ok, release, err := Acquire(NoWait)
	if err != nil || !ok {
		t.Fatalf("Acquire: ok=%v err=%v", ok, err)
	}
	dir := borrowerTakesLock(t, "1 2026-11-30T09:34:54Z", "")
	release()
	if l := leaseAt(dir); !l.Held {
		t.Fatal("release deleted a tokenless lock held by another pid")
	}
}

// After a lend the holder takes its lock back with the SAME token (restoreHold), so
// its release must still remove it. Without this the fix would leak every lock
// that was ever lent.
func TestRelease_RemovesItsOwnLockAfterALend(t *testing.T) {
	isolateYield(t)
	t.Setenv(config.EnvRigLease, "")
	ok, release, err := Acquire(NoWait)
	if err != nil || !ok {
		t.Fatalf("Acquire: ok=%v err=%v", ok, err)
	}
	mine := CurrentLease()
	dir := borrowerTakesLock(t, mine.Holder, mine.Token) // the lender's re-acquire, restored
	release()
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("release left the holder's own lock behind after a lend")
	}
}

// A holder whose lock was lost must not lend: lending removes the directory, and
// the directory is now someone else's.
func TestCheckpoint_DoesNotLendALostLock(t *testing.T) {
	isolateYield(t)
	t.Setenv(config.EnvRigLease, "")
	ok, release, err := Acquire(NoWait)
	if err != nil || !ok {
		t.Fatalf("Acquire: ok=%v err=%v", ok, err)
	}
	defer release()
	dir := borrowerTakesLock(t, "43921 2026-11-30T09:34:54Z", "someone-elses-token")
	if err := RequestYield("daneel-intake", time.Minute); err != nil {
		t.Fatal(err)
	}
	defer ClearYield("daneel-intake")
	if yielded, _ := Checkpoint("eval-suite"); yielded {
		t.Fatal("Checkpoint lent a lock this process no longer holds")
	}
	if l := leaseAt(dir); !l.Held || l.Token != "someone-elses-token" {
		t.Fatalf("the other holder's lock was disturbed: %+v", l)
	}
}

// The shell half: rig_lock_acquire's EXIT trap must leave a borrower's lock alone
// and still release its own, including after a lend restored its token.
func TestShellExitTrap_OwnershipChecked(t *testing.T) {
	lockDir, handoff, script := shellFixture(t)
	borrow := `rm -rf "$RIG_LOCK_DIR"; mkdir "$RIG_LOCK_DIR"; echo "43921 x" > "$RIG_LOCK_DIR/holder"; echo other-token > "$RIG_LOCK_DIR/token"`

	if out, err := runShell(t, script, lockDir, handoff,
		"rig_lock_acquire nowait || exit 9\n"+borrow); err != nil {
		t.Fatalf("shell: %v (%s)", err, out)
	}
	b, err := os.ReadFile(filepath.Join(lockDir, "token"))
	if err != nil || strings.TrimSpace(string(b)) != "other-token" {
		t.Fatalf("the holder's EXIT trap deleted the borrower's lock (token=%q err=%v)", b, err)
	}

	_ = os.RemoveAll(lockDir)
	relend := `tok=$(cat "$RIG_LOCK_DIR/token"); h=$(cat "$RIG_LOCK_DIR/holder"); rm -rf "$RIG_LOCK_DIR"; mkdir "$RIG_LOCK_DIR"; echo "$h" > "$RIG_LOCK_DIR/holder"; echo "$tok" > "$RIG_LOCK_DIR/token"`
	if out, err := runShell(t, script, lockDir, handoff,
		"rig_lock_acquire nowait || exit 9\n"+relend); err != nil {
		t.Fatalf("shell: %v (%s)", err, out)
	}
	if _, err := os.Stat(lockDir); !os.IsNotExist(err) {
		t.Fatal("the holder's EXIT trap left its own lock behind after a lend")
	}
}
