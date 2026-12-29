package pipeline

import (
	"hash/fnv"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Removing old entries (M-STARTUP-TIME phase 2a). Every rebuilt compiler and
// every edited module leaves an entry that nothing asks for again, so the cache
// is bounded: a run that wrote something, and finds that cleanEvery bytes were
// written (by any run) or cleanInterval has passed since the last cleaning,
// removes the entries unused for cacheMaxAge and then the least recently used
// ones until cacheTarget is left.
//
// It does so for one of cacheParts parts of the cache, each in its turn, and
// with that share of the limits. To look at a whole cache takes seconds, or a
// minute on a busy disk, and one unlucky run would have to wait for it. A cache
// is at most about cacheMax + cacheParts*cleanEvery, plus what runs under way
// have written.
const (
	cacheParts = 64
	allParts   = -1

	cacheMax    int64 = 512 << 20
	cacheTarget int64 = 384 << 20
	cleanEvery  int64 = 1 << 20
	cacheMaxAge       = 14 * 24 * time.Hour

	// cleanInterval is how long to wait at most between two parts.
	cleanInterval = 24 * time.Hour / cacheParts
	// touchAfter spares a write per module and run: "last used" is exact to it.
	touchAfter = 24 * time.Hour
	// abandonedAfter: a temporary directory this old has no writer any more.
	abandonedAfter = time.Hour

	// grownName holds one byte per grownUnit written since the last cleaning.
	// Appending is atomic, so runs need no lock to add to it.
	grownName       = ".grown"
	grownUnit int64 = 4 << 10
	// cleanedName's modification time is the last cleaning, and its size how
	// many there were, which says whose turn it is.
	cleanedName = ".cleaned"
)

// diskSize is what a file of n bytes takes on disk; most artifacts are smaller
// than one block, so their plain sizes would add up to far too little.
func diskSize(n int64) int64 { return (n + 4095) &^ 4095 }

// touch records a use of an entry. A read-only cache keeps the old time.
func (cs *CacheStore) touch(stampPath string, last time.Time) {
	if now := time.Now(); now.Sub(last) > touchAfter {
		_ = cs.artifactIO.touch(stampPath, now)
	}
}

// finishRun accounts for what this run wrote and cleans when it is time. It
// reports nothing: an uncleaned cache is still a correct one, and the next
// writer tries again.
func (cs *CacheStore) finishRun() {
	if cs.written == 0 {
		return
	}
	grown := filepath.Join(cs.compileDir, grownName)
	units := cs.written/grownUnit + 1
	cs.written = 0
	_ = cs.artifactIO.appendFile(grown, make([]byte, units), cs.fileMode)
	if !cs.cleaningDue(grown) {
		return
	}
	// Restart the count first, so that runs ending now do not clean as well.
	_ = cs.artifactIO.removeAll(grown)
	part := cs.markCleaned() % cacheParts
	cs.clean(int(part), cacheMax/cacheParts, cacheTarget/cacheParts)
}

func (cs *CacheStore) cleaningDue(grown string) bool {
	if info, err := cs.artifactIO.stat(grown); err == nil && info.Size()*grownUnit >= cleanEvery {
		return true
	}
	info, err := cs.artifactIO.stat(filepath.Join(cs.compileDir, cleanedName))
	if err != nil { // a new cache: the first interval starts now
		cs.markCleaned()
		return false
	}
	return time.Since(info.ModTime()) > cleanInterval
}

// markCleaned notes a cleaning and returns how many there have been.
func (cs *CacheStore) markCleaned() int64 {
	cleaned := filepath.Join(cs.compileDir, cleanedName)
	_ = cs.artifactIO.appendFile(cleaned, []byte{0}, cs.fileMode)
	info, err := cs.artifactIO.stat(cleaned)
	if err != nil {
		return 0
	}
	return info.Size()
}

// partOf is the part of the cache that a directory name belongs to.
func partOf(name string) int {
	h := fnv.New32a()
	_, _ = h.Write([]byte(name))
	return int(h.Sum32() % cacheParts)
}

// cacheEntryInfo is one entry as cleaning and `compile-stats` see it.
type cacheEntryInfo struct {
	dir   string // absolute
	key   string
	bytes int64
	used  time.Time
	stale bool // a temporary directory or a half-written entry nobody finishes
}

// listEntries walks a part of every cache format's directory, or allParts. What
// disappears during the walk is left out, and so is a file: it has no names.
func (cs *CacheStore) listEntries(part int) []cacheEntryInfo {
	var out []cacheEntryInfo
	formats, _ := cs.artifactIO.readNames(cs.compileDir)
	for _, format := range formats {
		if !formatDirName.Get().MatchString(format) {
			continue
		}
		formatDir := filepath.Join(cs.compileDir, format)
		entries, _ := cs.artifactIO.readNames(formatDir)
		for _, entry := range entries {
			if part != allParts && part != partOf(entry) {
				continue
			}
			if info, ok := cs.entryInfo(filepath.Join(formatDir, entry)); ok {
				out = append(out, info)
			}
		}
	}
	return out
}

func (cs *CacheStore) entryInfo(dir string) (cacheEntryInfo, bool) {
	info := cacheEntryInfo{dir: dir, key: filepath.Base(dir)}
	files, err := cs.artifactIO.readNames(dir)
	if err != nil {
		return info, false
	}
	stamped := false
	for _, file := range files {
		fi, err := cs.artifactIO.stat(filepath.Join(dir, file))
		if err != nil {
			continue
		}
		info.bytes += diskSize(fi.Size())
		if file == artifactStampName {
			stamped, info.used = true, fi.ModTime()
		}
	}
	if !stamped || strings.HasPrefix(info.key, ".") {
		fi, err := cs.artifactIO.stat(dir)
		if err != nil {
			return info, false
		}
		info.stale, info.used = true, fi.ModTime()
	}
	return info, true
}

// clean removes, from one part of the cache or allParts, abandoned temporary
// directories, entries unused for cacheMaxAge, and, when more than max bytes are
// left, the least recently used entries down to target. Entries this run used
// stay whatever their size.
func (cs *CacheStore) clean(part int, max, target int64) {
	now := time.Now()
	var live []cacheEntryInfo
	var total int64
	for _, entry := range cs.listEntries(part) {
		switch {
		case entry.stale:
			if now.Sub(entry.used) > abandonedAfter {
				_ = cs.artifactIO.removeAll(entry.dir)
			}
		case !cs.used[entry.key] && now.Sub(entry.used) > cacheMaxAge:
			cs.removeEntry(entry)
		default:
			live = append(live, entry)
			total += entry.bytes
		}
	}
	if total <= max {
		return
	}
	sort.Slice(live, func(i, j int) bool { return live[i].used.Before(live[j].used) })
	for _, entry := range live {
		if total <= target {
			return
		}
		if !cs.used[entry.key] && cs.removeEntry(entry) {
			total -= entry.bytes
		}
	}
}

// removeEntry renames an entry away and then removes it, so a process that is
// reading it finds all of it or none; a reader that loses it has a miss. On
// Windows an open file keeps the entry in place until the next cleaning.
func (cs *CacheStore) removeEntry(entry cacheEntryInfo) bool {
	gone := filepath.Join(filepath.Dir(entry.dir), filepath.Base(cs.tempName(removedPrefix, entry.key)))
	if err := cs.artifactIO.rename(entry.dir, gone); err != nil {
		return false
	}
	_ = cs.artifactIO.removeAll(gone)
	return true
}
