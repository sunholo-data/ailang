package observatory

import (
	"context"
	"log"
	"os"
	"strings"
	"time"
)

// HealthAction describes what action to take based on DB size.
type HealthAction string

const (
	HealthOK      HealthAction = "ok"
	HealthWarn    HealthAction = "warn"
	HealthCleanup HealthAction = "cleanup"
	HealthDanger  HealthAction = "danger"
)

// SizeWarnStampSuffix names the file touched next to the DB when a size
// warning is emitted, so CheckHealth rate-limits repeat warnings per DB path
// instead of spamming stderr on every CLI call (#2686).
const SizeWarnStampSuffix = ".size_warn_ts"

// SizeWarnInterval is how long repeat size warnings are suppressed for the
// same DB path.
const SizeWarnInterval = 24 * time.Hour

const (
	sizeWarnKindWarn   = "warn"
	sizeWarnKindDanger = ""
)

// sizeWarnSuppressed reports whether a size warning at the given severity was
// already emitted for dbPath within interval. An empty stamp file (e.g. a
// danger stamp or an mtime-only stamp touched by os.Chtimes) suppresses both
// warn and danger messages; a "warn" stamp only suppresses repeat 200MB
// warnings so an escalation past 2GB still fires immediately.
func sizeWarnSuppressed(dbPath string, interval time.Duration, danger bool) bool {
	stamp := dbPath + SizeWarnStampSuffix
	info, err := os.Stat(stamp)
	if err != nil {
		return false
	}
	if time.Since(info.ModTime()) >= interval {
		return false
	}
	if !danger {
		return true
	}
	data, err := os.ReadFile(stamp)
	if err != nil {
		return true
	}
	return strings.TrimSpace(string(data)) != sizeWarnKindWarn
}

// stampSizeWarn records that a size warning was emitted for dbPath. Best
// effort: empty or in-memory DB paths have no sidecar file to stamp.
func stampSizeWarn(dbPath, kind string) {
	if dbPath == "" || strings.HasPrefix(dbPath, ":memory:") {
		return
	}
	stamp := dbPath + SizeWarnStampSuffix
	if err := os.WriteFile(stamp, []byte(kind), 0o644); err != nil {
		return
	}
	now := time.Now()
	_ = os.Chtimes(stamp, now, now)
}

// CheckHealth examines the observatory DB size and takes action.
// Fast path: just os.Stat (no DB open). Only opens the DB if cleanup is needed.
//
// Thresholds:
//   - < 200MB:       ok (no output)
//   - 200-500MB:     warn (log only)
//   - 500MB-2GB:     auto-cleanup (run retention) — unless a pass completed
//     within RetentionFreshFor, in which case the size is the
//     steady state the TTL windows produce and there is nothing
//     a second pass could remove (see RetentionStampSuffix)
//   - > 2GB:         loud warning, no destructive action
//
// The >2GB branch intentionally does NOT delete the database. The previous
// implementation called os.Remove(dbPath) on this threshold, which destroyed
// production data if the WAL bloated past 2GB (e.g. when retention issued a
// large DELETE with a long-lived reader holding back the WAL checkpoint).
// Silent data destruction violates the project's "no silent fallbacks" rule.
// If the DB is genuinely >2GB, the user needs to intervene (stop the server,
// VACUUM, etc.) — we surface the problem loudly and leave the data alone.
func CheckHealth(dbPath string) {
	info, err := os.Stat(dbPath)
	if err != nil {
		return // DB doesn't exist yet
	}

	sizeMB := info.Size() / (1024 * 1024)

	// Also check WAL size
	walMB := int64(0)
	if walInfo, err := os.Stat(dbPath + "-wal"); err == nil {
		walMB = walInfo.Size() / (1024 * 1024)
	}

	// M-EVAL-OS-LONGITUDINAL M0: opportunistic WAL checkpoint before the
	// existing size-based branches. Non-destructive — merges committed WAL
	// pages into the main DB. If the WAL alone is bloated (the failure mode
	// observed 2026-05-23: 5.4 GB WAL while main DB stayed at 444 KB), this
	// reclaims space without touching row data. Refresh local size readings
	// after the checkpoint so the size-based branches below see the truth.
	if _, _, didCheckpoint := MaybeCheckpointWAL(dbPath); didCheckpoint {
		if walInfo, err := os.Stat(dbPath + "-wal"); err == nil {
			walMB = walInfo.Size() / (1024 * 1024)
		}
		if info2, err := os.Stat(dbPath); err == nil {
			sizeMB = info2.Size() / (1024 * 1024)
		}
	}

	checkHealthWithSizes(dbPath, sizeMB, walMB)
}

func checkHealthWithSizes(dbPath string, sizeMB, walMB int64) {
	totalMB := sizeMB + walMB

	switch {
	case totalMB > 2048:
		if sizeWarnSuppressed(dbPath, SizeWarnInterval, true) {
			return
		}
		stampSizeWarn(dbPath, sizeWarnKindDanger)
		log.Printf("Observatory: %dMB (DB=%dMB WAL=%dMB) — DB exceeds 2GB threshold.",
			totalMB, sizeMB, walMB)
		log.Printf("Observatory: NOT auto-deleting. To reclaim space manually:")
		log.Printf("  1. Stop 'ailang serve' (releases the WAL reader holding back checkpoints)")
		log.Printf("  2. sqlite3 %s 'PRAGMA wal_checkpoint(TRUNCATE); VACUUM;'", dbPath)
		log.Printf("  3. Or delete the DB files if the data is disposable:")
		log.Printf("     rm %s %s-wal %s-shm", dbPath, dbPath, dbPath)

	case totalMB > 500:
		if RetentionRanWithin(dbPath, RetentionFreshFor) {
			return
		}
		log.Printf("Observatory: %dMB (DB=%dMB WAL=%dMB) — running retention cleanup",
			totalMB, sizeMB, walMB)
		store, err := OpenStore(dbPath)
		if err != nil {
			log.Printf("Warning: failed to open observatory for cleanup: %v", err)
			return
		}
		defer store.Close()
		stats, err := store.RunRetention(context.Background())
		if err != nil {
			// Log the error but still report stats — RunRetention collects
			// per-table errors and returns whatever succeeded.
			log.Printf("Warning: retention cleanup had errors: %v", err)
		}
		// Always report the outcome, including no-ops, so silent failures
		// stay visible. Also report the new on-disk size.
		newMB := totalMB
		if info2, err := os.Stat(dbPath); err == nil {
			walMB2 := int64(0)
			if walInfo2, err := os.Stat(dbPath + "-wal"); err == nil {
				walMB2 = walInfo2.Size() / (1024 * 1024)
			}
			newMB = info2.Size()/(1024*1024) + walMB2
		}
		log.Printf("Observatory cleanup: deleted %s (size %dMB → %dMB)",
			stats, totalMB, newMB)

	case totalMB > 200:
		if sizeWarnSuppressed(dbPath, SizeWarnInterval, false) {
			return
		}
		stampSizeWarn(dbPath, sizeWarnKindWarn)
		log.Printf("Observatory: %dMB (warn threshold: 200MB)", totalMB)

	default:
		// Size is healthy, no output needed
	}
}
