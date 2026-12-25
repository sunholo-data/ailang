package pipeline

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

// agedEntry stores an entry and dates its last use back.
func agedEntry(t *testing.T, cs *CacheStore, key string, age time.Duration) {
	t.Helper()
	mustStoreArtifacts(t, cs, "main", key, testCachedModule("main", 1))
	when := time.Now().Add(-age)
	if err := os.Chtimes(filepath.Join(cs.entryDir(key), artifactStampName), when, when); err != nil {
		t.Fatal(err)
	}
}

// laterRun is a store of another run on the same directory.
func laterRun(t *testing.T, cs *CacheStore) *CacheStore {
	t.Helper()
	next, err := openCacheStore(filepath.Dir(cs.compileDir), false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(next.Close)
	return next
}

func entriesLeft(t *testing.T, cs *CacheStore) string {
	t.Helper()
	var names []string
	for _, entry := range cs.listEntries(allParts) {
		names = append(names, entry.key)
	}
	sort.Strings(names)
	return strings.Join(names, " ")
}

func TestCacheClean_RemovesTheLeastRecentlyUsed(t *testing.T) {
	cs := newArtifactTestStore(t)
	for i, key := range []string{"d", "b", "a", "c"} { // newest first
		agedEntry(t, cs, key, time.Duration(i+1)*time.Hour)
	}
	size := cs.Stats().Bytes / 4
	next := laterRun(t, cs)
	next.clean(allParts, 4*size, size)
	if got := entriesLeft(t, next); got != "a b c d" {
		t.Fatalf("a cache within its limit lost entries: %s", got)
	}
	next.clean(allParts, 4*size-1, 2*size)
	if got := entriesLeft(t, next); got != "b d" {
		t.Fatalf("left %q, want the two used last", got)
	}
}

func TestCacheClean_ByAge(t *testing.T) {
	cs := newArtifactTestStore(t)
	agedEntry(t, cs, "old", cacheMaxAge+time.Hour)
	agedEntry(t, cs, "young", cacheMaxAge-time.Hour)
	next := laterRun(t, cs)
	next.clean(allParts, cacheMax, cacheTarget)
	if got := entriesLeft(t, next); got != "young" {
		t.Fatalf("left %q, want young", got)
	}
}

// A run removes neither what it published nor what it read, whatever the limit.
func TestCacheClean_KeepsWhatThisRunUses(t *testing.T) {
	cs := newArtifactTestStore(t)
	agedEntry(t, cs, "read", cacheMaxAge-time.Hour)
	agedEntry(t, cs, "idle", time.Hour)
	next := laterRun(t, cs)
	if _, err := next.LoadArtifacts("main", "read"); err != nil {
		t.Fatal(err)
	}
	mustStoreArtifacts(t, next, "main", "written", testCachedModule("main", 1))
	next.clean(allParts, 0, 0)
	if got := entriesLeft(t, next); got != "read written" {
		t.Fatalf("left %q", got)
	}
}

// Reading an entry keeps it: its last use moves, at most once a day.
func TestCacheClean_AReadIsAUse(t *testing.T) {
	cs := newArtifactTestStore(t)
	used := func(key string) time.Duration {
		info, err := os.Stat(filepath.Join(cs.entryDir(key), artifactStampName))
		if err != nil {
			t.Fatal(err)
		}
		return time.Since(info.ModTime())
	}
	agedEntry(t, cs, "days", 3*touchAfter)
	agedEntry(t, cs, "today", touchAfter/2)
	for _, key := range []string{"days", "today"} {
		if _, err := cs.LoadArtifacts("main", key); err != nil {
			t.Fatal(err)
		}
	}
	if used("days") > time.Hour {
		t.Error("a read did not date the entry")
	}
	if used("today") < touchAfter/2 {
		t.Error("a second read on one day wrote to the cache")
	}
}

// What a killed writer left goes after a while, not while it may be at work;
// entries of other formats count like ours; foreign files stay.
func TestCacheClean_Leftovers(t *testing.T) {
	cs := newArtifactTestStore(t)
	mk := func(rel string, age time.Duration) string {
		dir := filepath.Join(cs.compileDir, rel)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		mustWriteArtifactTest(t, filepath.Join(dir, artifactCoreName), []byte("x"))
		when := time.Now().Add(-age)
		if err := os.Chtimes(dir, when, when); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	busy := mk(filepath.Join(cacheKeyVersion, tempPrefix+"busy"), abandonedAfter/2)
	dead := mk(filepath.Join(cacheKeyVersion, tempPrefix+"dead"), 2*abandonedAfter)
	half := mk(filepath.Join(cacheKeyVersion, removedPrefix+"half"), 2*abandonedAfter)
	otherFormat := mk(filepath.Join("v1", "gone"), 2*abandonedAfter)
	foreign := mk("notes", 1000*time.Hour)
	legacy := mk("modules", 1000*time.Hour)
	cs.clean(allParts, cacheMax, cacheTarget)
	for _, dir := range []string{dead, half, otherFormat} {
		if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s is still there", dir)
		}
	}
	for _, dir := range []string{busy, foreign, legacy} {
		if _, err := os.Stat(dir); err != nil {
			t.Errorf("removed: %v", err)
		}
	}
}

// nextTurn makes the next cleaning that of key's part.
func nextTurn(t *testing.T, cs *CacheStore, key string) {
	t.Helper()
	before := (partOf(key) + cacheParts - 1) % cacheParts
	if err := os.WriteFile(filepath.Join(cs.compileDir, cleanedName), make([]byte, before), 0o600); err != nil {
		t.Fatal(err)
	}
}

// Cleaning happens when cleanInterval passed or cleanEvery was written by any
// runs together, and not on every run that wrote something.
func TestCacheClean_When(t *testing.T) {
	cs := newArtifactTestStore(t)
	run := func(key string, written int64) string {
		next := laterRun(t, cs)
		mustStoreArtifacts(t, next, "main", key, testCachedModule("main", 1))
		if written > 0 {
			next.written = written
		}
		next.finishRun()
		return entriesLeft(t, next)
	}
	if got := run("a", 0); got != "a" { // the first run of all starts the clock
		t.Fatal(got)
	}
	expired := func() {
		agedEntry(t, cs, "expired", cacheMaxAge+time.Hour)
		nextTurn(t, cs, "expired")
	}
	expired()
	if got := run("b", cleanEvery/2); got != "a b expired" {
		t.Fatalf("cleaned at once: %s", got)
	}
	if got := run("c", cleanEvery/2); got != "a b c" {
		t.Fatalf("not cleaned after %d bytes: %s", cleanEvery, got)
	}
	expired()
	if got := run("d", 0); got != "a b c d expired" {
		t.Fatalf("the count did not start again: %s", got)
	}
	earlier := time.Now().Add(-cleanInterval - time.Minute)
	if err := os.Chtimes(filepath.Join(cs.compileDir, cleanedName), earlier, earlier); err != nil {
		t.Fatal(err)
	}
	// A run that only read does no housekeeping.
	reader := laterRun(t, cs)
	reader.finishRun()
	if got := entriesLeft(t, reader); got != "a b c d expired" {
		t.Fatalf("a run that wrote nothing cleaned: %s", got)
	}
	if got := run("e", 0); got != "a b c d e" {
		t.Fatalf("not cleaned after cleanInterval: %s", got)
	}
}

// A cleaning looks at one part and applies that part's share of the limits, and
// every part has its turn.
func TestCacheClean_PartByPart(t *testing.T) {
	cs := newArtifactTestStore(t)
	for i := range 40 {
		agedEntry(t, cs, fmt.Sprintf("key%d", i), cacheMaxAge+time.Hour)
	}
	looked := map[string]bool{}
	next := laterRun(t, cs)
	readNames := next.artifactIO.readNames
	next.artifactIO.readNames = func(path string) ([]string, error) {
		looked[filepath.Base(path)] = true
		return readNames(path)
	}
	next.clean(partOf("key7"), cacheMax, cacheTarget)
	for i := range 40 {
		key := fmt.Sprintf("key%d", i)
		_, err := os.Stat(cs.entryDir(key))
		if mine := partOf(key) == partOf("key7"); mine != looked[key] || mine != errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s: in the part %v, looked at %v, %v", key, mine, looked[key], err)
		}
	}
	for range cacheParts {
		next.written = cleanEvery
		next.finishRun()
	}
	if got := entriesLeft(t, next); got != "" {
		t.Fatalf("after a turn of each part there is still %s", got)
	}
}

// The limits of a part are its share: a cache of one full part is cleaned.
func TestCacheClean_AFullPart(t *testing.T) {
	cs := newArtifactTestStore(t)
	agedEntry(t, cs, "big", time.Hour)
	f, err := os.OpenFile(filepath.Join(cs.entryDir("big"), "more"), os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(f.Truncate(cacheMax/cacheParts), f.Close()); err != nil {
		t.Fatal(err)
	}
	nextTurn(t, cs, "big")
	next := laterRun(t, cs)
	next.written = cleanEvery
	next.finishRun()
	if got := entriesLeft(t, next); got != "" {
		t.Fatalf("left %s", got)
	}
}
