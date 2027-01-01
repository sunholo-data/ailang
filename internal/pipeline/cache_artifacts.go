package pipeline

import (
	"bytes"
	"crypto/sha256"
	"encoding/gob"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/iface"
	"github.com/sunholo-data/ailang/internal/types"
)

const (
	artifactStampName        = "artifacts.json"
	artifactCoreName         = "core.gob"
	artifactCoreTIName       = "coretypeinfo.gob"
	artifactIfaceName        = "iface.json"
	artifactConstructorsName = "constructors.json"
	// TC_MATCH_003 warnings (M-V1-MATCH-EXHAUSTIVENESS): a cache hit skips the
	// type checker that computes them, so they are stored with the module.
	artifactMatchWarningsName = "match_warnings.json"

	// The 16/32 MiB ceilings were sized from std modules (largest blob 20 KB).
	// Real modules outgrew them: stapledons-godot's 638-line protocol_test
	// has a 21.8 MiB coretypeinfo.gob and motoko's session.ail is over 16 MiB,
	// so those modules were never cached and recompiled on every run (#1328).
	// CoreTypeInfo is DAG-encoded (cache_coreti_dag.go) since #1778: closed alias
	// bodies took the plain-gob blob for session.ail to 188 MB; it is 276 KB now.
	// The ceilings stay a bounded read.
	maxArtifactBlobBytes   int64 = 64 << 20
	maxArtifactStampBytes  int64 = 64 << 10
	maxModuleArtifactBytes int64 = 128 << 20

	artifactInvalidReason  = "ARTIFACT_INVALID"
	artifactTooLargeReason = "ARTIFACT_TOO_LARGE"
)

// artifactStamp is artifacts.json. Its modification time is when the entry was
// last used, to the day (touch); cleaning removes the oldest first.
type artifactStamp struct {
	Version  string            `json:"version"`
	ModuleID string            `json:"module_id"`
	CacheKey string            `json:"cache_key"`
	Created  time.Time         `json:"created"`
	SHA256   map[string]string `json:"sha256"`
}

type artifactLimits struct {
	blob   int64
	stamp  int64
	module int64
}

func productionArtifactLimits() artifactLimits {
	return artifactLimits{
		blob:   maxArtifactBlobBytes,
		stamp:  maxArtifactStampBytes,
		module: maxModuleArtifactBytes,
	}
}

type artifactReadFile interface {
	io.Reader
	Stat() (fs.FileInfo, error)
	Close() error
}

// cacheArtifactIO is every file operation on the cache directory. Paths are
// absolute and lie under it; production runs them through the os.Root that
// passed the owner check, never through the path again.
//
// open and writeFile are for the files of one entry at a time: they keep its
// directory open until endEntry, so each file costs one lookup, and all files
// that one readEntry sees belong to the same directory.
type cacheArtifactIO struct {
	open       func(string) (artifactReadFile, error)
	endEntry   func()
	mkdir      func(string, fs.FileMode) error
	writeFile  func(string, []byte, fs.FileMode) error
	appendFile func(string, []byte, fs.FileMode) error
	rename     func(string, string) error
	removeAll  func(string) error
	stat       func(string) (fs.FileInfo, error)
	touch      func(string, time.Time) error
	readNames  func(string) ([]string, error)
}

func productionCacheArtifactIO(cs *CacheStore) cacheArtifactIO {
	root, dir := cs.base, cs.compileDir
	rel := func(path string) string {
		if path == dir {
			return "."
		}
		return strings.TrimPrefix(path, dir+string(filepath.Separator))
	}
	var entry *os.Root
	var entryPath string
	endEntry := func() {
		if entry != nil {
			_ = entry.Close()
			entry = nil
		}
	}
	entryOf := func(path string) (*os.Root, error) {
		if dir := filepath.Dir(path); entry == nil || dir != entryPath {
			endEntry()
			opened, err := cs.format.OpenRoot(filepath.Base(dir))
			if err != nil {
				return nil, err
			}
			entry, entryPath = opened, dir
		}
		return entry, nil
	}
	write := func(f *os.File, err error, data []byte) error {
		if err != nil {
			return err
		}
		_, err = f.Write(data)
		return errors.Join(err, f.Close())
	}
	return cacheArtifactIO{
		open: func(path string) (artifactReadFile, error) {
			dir, err := entryOf(path)
			if err != nil {
				return nil, err
			}
			return dir.Open(filepath.Base(path))
		},
		endEntry: endEntry,
		mkdir:    func(path string, mode fs.FileMode) error { return root.Mkdir(rel(path), mode) },
		writeFile: func(path string, data []byte, mode fs.FileMode) error {
			dir, err := entryOf(path)
			if err != nil {
				return err
			}
			f, err := dir.OpenFile(filepath.Base(path), os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
			return write(f, err, data)
		},
		appendFile: func(path string, data []byte, mode fs.FileMode) error {
			f, err := root.OpenFile(rel(path), os.O_WRONLY|os.O_CREATE|os.O_APPEND, mode)
			return write(f, err, data)
		},
		rename:    func(from, to string) error { return root.Rename(rel(from), rel(to)) },
		removeAll: func(path string) error { return root.RemoveAll(rel(path)) },
		stat:      func(path string) (fs.FileInfo, error) { return root.Lstat(rel(path)) },
		touch:     func(path string, t time.Time) error { return root.Chtimes(rel(path), t, t) },
		// The names alone: in an os.Root, ReadDir looks at every file as well.
		readNames: func(path string) ([]string, error) {
			f, err := root.Open(rel(path))
			if err != nil {
				return nil, err
			}
			names, err := f.Readdirnames(-1)
			return names, errors.Join(err, f.Close())
		},
	}
}

type cacheArtifactCodec struct {
	encodeCore         func(*core.Program) ([]byte, error)
	encodeCoreTI       func(types.CoreTypeInfo) ([]byte, error)
	encodeIface        func(*iface.Iface) ([]byte, error)
	encodeConstructors func(map[string]*ConstructorInfo) ([]byte, error)
	encodeMatchWarns   func([]*types.MatchWarning) ([]byte, error)
	decodeCore         func([]byte) (*core.Program, error)
	decodeCoreTI       func([]byte) (types.CoreTypeInfo, error)
	decodeIface        func([]byte) (*iface.Iface, error)
	decodeConstructors func([]byte) (map[string]*ConstructorInfo, error)
	decodeMatchWarns   func([]byte) ([]*types.MatchWarning, error)
}

// Each gob artifact contains one value. bytes.Reader implements io.ByteReader,
// so gob reads directly from it without buffering a trailing stream.
func decodeGobArtifact(data []byte, dst any) error {
	r := bytes.NewReader(data)
	if err := gob.NewDecoder(r).Decode(dst); err != nil {
		return err
	}
	if r.Len() != 0 {
		return fmt.Errorf("gob artifact has %d trailing bytes", r.Len())
	}
	return nil
}

func productionCacheArtifactCodec() cacheArtifactCodec {
	return cacheArtifactCodec{
		encodeCore:         encodeCoreFlat,
		encodeCoreTI:       encodeCoreTIDAG,
		encodeIface:        marshalIfaceFull,
		encodeConstructors: marshalConstructors,
		encodeMatchWarns:   marshalMatchWarnings,
		decodeCore:         decodeCoreFlat,
		decodeCoreTI:       decodeCoreTIDAG,
		decodeIface:        unmarshalIfaceFull,
		decodeConstructors: unmarshalConstructors,
		decodeMatchWarns:   unmarshalMatchWarnings,
	}
}

type cacheArtifactError struct {
	Reason     string
	Stage      string
	Path       string
	Scope      string
	LimitBytes int64
	Err        error
}

func (e *cacheArtifactError) Error() string {
	if e.Err == nil {
		return fmt.Sprintf("%s: %s", e.Reason, e.Path)
	}
	return fmt.Sprintf("%s: %s: %v", e.Reason, e.Path, e.Err)
}

func (e *cacheArtifactError) Unwrap() error { return e.Err }

func artifactFailure(stage, path string, err error) error {
	return &cacheArtifactError{
		Reason: artifactInvalidReason,
		Stage:  stage,
		Path:   path,
		Err:    err,
	}
}

func artifactTooLarge(stage, path, scope string, limit int64) error {
	return &cacheArtifactError{
		Reason:     artifactTooLargeReason,
		Stage:      stage,
		Path:       path,
		Scope:      scope,
		LimitBytes: limit,
		Err:        fmt.Errorf("artifact exceeds %s byte limit", scope),
	}
}

type encodedArtifact struct {
	name string
	data []byte
}

func (cs *CacheStore) encodeArtifacts(cacheKey string, cm *CachedModule) ([]encodedArtifact, error) {
	encoders := []struct {
		name string
		fn   func() ([]byte, error)
	}{
		{artifactCoreName, func() ([]byte, error) { return cs.artifactCodec.encodeCore(cm.Core) }},
		{artifactCoreTIName, func() ([]byte, error) { return cs.artifactCodec.encodeCoreTI(cm.CoreTI) }},
		{artifactIfaceName, func() ([]byte, error) { return cs.artifactCodec.encodeIface(cm.Iface) }},
		{artifactConstructorsName, func() ([]byte, error) { return cs.artifactCodec.encodeConstructors(cm.Constructors) }},
		{artifactMatchWarningsName, func() ([]byte, error) { return cs.artifactCodec.encodeMatchWarns(cm.MatchWarnings) }},
	}

	artifacts := make([]encodedArtifact, 0, len(encoders))
	var accepted int64
	for _, encoder := range encoders {
		data, err := encoder.fn()
		path := filepath.Join(cs.entryDir(cacheKey), encoder.name)
		if err != nil {
			return nil, artifactFailure("encoding", path, err)
		}
		if err := cs.checkArtifactSize("encoding", path, "blob", int64(len(data)), &accepted); err != nil {
			return nil, err
		}
		artifacts = append(artifacts, encodedArtifact{name: encoder.name, data: data})
	}
	return artifacts, nil
}

func (cs *CacheStore) checkArtifactSize(stage, path, fileScope string, size int64, accepted *int64) error {
	remaining := cs.artifactLimits.module - *accepted
	limit, scope := bindingArtifactLimit(cs.artifactLimits.blob, remaining, fileScope)
	if fileScope == "stamp" {
		limit, scope = bindingArtifactLimit(cs.artifactLimits.stamp, remaining, fileScope)
	}
	if size > limit {
		return artifactTooLarge(stage, path, scope, limit)
	}
	*accepted += size
	return nil
}

func bindingArtifactLimit(fileLimit, remaining int64, fileScope string) (int64, string) {
	if remaining < 0 {
		remaining = 0
	}
	if fileLimit <= remaining {
		return fileLimit, fileScope
	}
	return remaining, "module"
}

func (cs *CacheStore) storeArtifacts(moduleID, cacheKey string, cm *CachedModule) error {
	if cacheKey == "" {
		return artifactFailure("encoding", cs.entryDir(cacheKey), fmt.Errorf("empty cache key"))
	}
	artifacts, err := cs.encodeArtifacts(cacheKey, cm)
	if err != nil {
		return err
	}

	digests := make(map[string]string, len(artifacts))
	var accepted int64
	for _, artifact := range artifacts {
		accepted += int64(len(artifact.data)) // of the module limit
		sum := sha256.Sum256(artifact.data)
		digests[artifact.name] = hex.EncodeToString(sum[:])
	}
	stampData, err := json.MarshalIndent(artifactStamp{
		Version:  cacheKeyVersion,
		ModuleID: moduleID,
		CacheKey: cacheKey,
		Created:  time.Now().UTC(),
		SHA256:   digests,
	}, "", "  ")
	stampPath := filepath.Join(cs.entryDir(cacheKey), artifactStampName)
	if err != nil {
		return artifactFailure("encoding", stampPath, err)
	}
	if err := cs.checkArtifactSize("encoding", stampPath, "stamp", int64(len(stampData)), &accepted); err != nil {
		return err
	}

	artifacts = append(artifacts, encodedArtifact{name: artifactStampName, data: stampData})
	if err := cs.publishEntry(cacheKey, artifacts); err != nil {
		return err
	}
	cm.ifaceDigest = digests[artifactIfaceName]
	cs.used[cacheKey] = true
	for _, file := range artifacts {
		cs.written += diskSize(int64(len(file.data)))
	}
	return nil
}

// publishEntry writes the files to a temporary directory and renames it to the
// entry's name, so the entry appears complete or not at all.
func (cs *CacheStore) publishEntry(cacheKey string, files []encodedArtifact) error {
	entry := cs.entryDir(cacheKey)
	tmp := cs.tempName(tempPrefix, cacheKey)
	if err := cs.artifactIO.mkdir(tmp, cs.dirMode); err != nil {
		return artifactFailure("publication", entry, err)
	}
	defer cs.artifactIO.endEntry()
	for _, file := range files {
		if err := cs.artifactIO.writeFile(filepath.Join(tmp, file.name), file.data, cs.fileMode); err != nil {
			cs.artifactIO.endEntry()
			_ = cs.artifactIO.removeAll(tmp)
			return artifactFailure("publication", filepath.Join(entry, file.name), err)
		}
	}
	cs.artifactIO.endEntry() // Windows renames no directory that is open
	if cs.invalid[cacheKey] {
		// The entry there failed to load: move it out of the way first.
		cs.retireEntry(cacheKey)
	}
	for {
		err := cs.artifactIO.rename(tmp, entry)
		if err == nil {
			delete(cs.invalid, cacheKey)
			return nil
		}
		if !cs.invalid[cacheKey] {
			// Another process published this key first. The key covers everything
			// the compile read, so its entry is as good as ours. (Windows reports
			// the taken name as a refused access; look for the entry then.)
			_, statErr := cs.artifactIO.stat(filepath.Join(entry, artifactStampName))
			if statErr == nil || errors.Is(err, fs.ErrExist) {
				_ = cs.artifactIO.removeAll(tmp)
				return nil
			}
		}
		if !cs.waitBusy(err) {
			_ = cs.artifactIO.removeAll(tmp)
			return artifactFailure("publication", entry, err)
		}
	}
}

// maxBusyWaits bounds what one run waits for other processes, about 200 ms in
// all. A refusal that lasts longer is a real one, and each module would meet it.
const maxBusyWaits = 200

// waitBusy waits a moment and reports true if err says that another process is
// removing or replacing the entry, so that trying again makes sense. Only
// Windows refuses access then.
func (cs *CacheStore) waitBusy(err error) bool {
	if !cs.busy(err) || cs.waits >= maxBusyWaits {
		return false
	}
	cs.waits++
	time.Sleep(time.Millisecond)
	return true
}

// retireEntry removes an entry in two steps, a rename and a removal, so that a
// reader never meets half of it. It reports whether the entry is gone.
func (cs *CacheStore) retireEntry(cacheKey string) bool {
	old := cs.tempName(removedPrefix, cacheKey)
	if err := cs.artifactIO.rename(cs.entryDir(cacheKey), old); err != nil {
		return errors.Is(err, fs.ErrNotExist)
	}
	_ = cs.artifactIO.removeAll(old)
	return true
}

// loadArtifacts reads and verifies the entry of cacheKey. errCacheMiss means
// there is none; any other error means there is one that must not be used.
func (cs *CacheStore) loadArtifacts(moduleID, cacheKey string) (*CachedModule, error) {
	var cm *CachedModule
	var err error
	for tries := 0; tries < 3; tries++ {
		cm, err = cs.readEntry(moduleID, cacheKey)
		if err == nil {
			cs.used[cacheKey] = true
			return cm, nil
		}
		if cs.waitBusy(err) {
			tries--
			continue
		}
		if !errors.Is(err, fs.ErrNotExist) {
			break
		}
		// Never published, or removed while we read it: not a fault. If there
		// is an entry, somebody published it again meanwhile, so read that one;
		// an entry that stays without one of its files is a fault.
		if _, statErr := cs.artifactIO.stat(cs.entryDir(cacheKey)); errors.Is(statErr, fs.ErrNotExist) {
			return nil, errCacheMiss
		}
	}
	cs.invalid[cacheKey] = true
	return nil, err
}

func (cs *CacheStore) readEntry(moduleID, expectedCacheKey string) (*CachedModule, error) {
	defer cs.artifactIO.endEntry()
	modDir := cs.entryDir(expectedCacheKey)
	stampPath := filepath.Join(modDir, artifactStampName)
	var accepted int64
	stampData, err := cs.readBoundedArtifact(stampPath, cs.artifactLimits.stamp, "stamp", &accepted)
	if err != nil {
		return nil, err
	}
	var stamp artifactStamp
	if err := json.Unmarshal(stampData, &stamp); err != nil {
		return nil, artifactFailure("verification", stampPath, err)
	}
	if expectedCacheKey == "" || stamp.Version != cacheKeyVersion || stamp.ModuleID != moduleID || stamp.CacheKey != expectedCacheKey {
		return nil, artifactFailure("verification", stampPath, fmt.Errorf("stamp authorization mismatch"))
	}
	if err := validateArtifactDigests(stamp.SHA256); err != nil {
		return nil, artifactFailure("verification", stampPath, err)
	}

	artifacts := make(map[string][]byte, 4)
	for _, name := range artifactPayloadNames() {
		path := filepath.Join(modDir, name)
		data, readErr := cs.readBoundedArtifact(path, cs.artifactLimits.blob, "blob", &accepted)
		if readErr != nil {
			return nil, readErr
		}
		artifacts[name] = data
	}
	for _, name := range artifactPayloadNames() {
		sum := sha256.Sum256(artifacts[name])
		if hex.EncodeToString(sum[:]) != stamp.SHA256[name] {
			return nil, artifactFailure("verification", filepath.Join(modDir, name), fmt.Errorf("SHA-256 mismatch"))
		}
	}

	program, err := cs.artifactCodec.decodeCore(artifacts[artifactCoreName])
	if err != nil {
		return nil, artifactFailure("decoding", filepath.Join(modDir, artifactCoreName), err)
	}
	coreTI, err := cs.artifactCodec.decodeCoreTI(artifacts[artifactCoreTIName])
	if err != nil {
		return nil, artifactFailure("decoding", filepath.Join(modDir, artifactCoreTIName), err)
	}
	ifc, err := cs.artifactCodec.decodeIface(artifacts[artifactIfaceName])
	if err != nil {
		return nil, artifactFailure("decoding", filepath.Join(modDir, artifactIfaceName), err)
	}
	if ifc == nil || ifc.Module != moduleID {
		return nil, artifactFailure("decoding", filepath.Join(modDir, artifactIfaceName), fmt.Errorf("interface module identity mismatch"))
	}
	if err := ifc.ValidateIFC(); err != nil {
		return nil, artifactFailure("decoding", filepath.Join(modDir, artifactIfaceName), err)
	}
	constructors, err := cs.artifactCodec.decodeConstructors(artifacts[artifactConstructorsName])
	if err != nil {
		return nil, artifactFailure("decoding", filepath.Join(modDir, artifactConstructorsName), err)
	}
	matchWarnings, err := cs.artifactCodec.decodeMatchWarns(artifacts[artifactMatchWarningsName])
	if err != nil {
		return nil, artifactFailure("decoding", filepath.Join(modDir, artifactMatchWarningsName), err)
	}
	return &CachedModule{
		Core: program, CoreTI: coreTI, Iface: ifc, Constructors: constructors, MatchWarnings: matchWarnings,
		Created: stamp.Created, ifaceDigest: stamp.SHA256[artifactIfaceName],
	}, nil
}

func (cs *CacheStore) readBoundedArtifact(path string, fileLimit int64, fileScope string, accepted *int64) ([]byte, error) {
	remaining := cs.artifactLimits.module - *accepted
	limit, scope := bindingArtifactLimit(fileLimit, remaining, fileScope)
	file, err := cs.artifactIO.open(path)
	if err != nil {
		return nil, artifactFailure("verification", path, err)
	}
	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return nil, artifactFailure("verification", path, err)
	}
	if !info.Mode().IsRegular() {
		_ = file.Close()
		return nil, artifactFailure("verification", path, fmt.Errorf("not a regular file"))
	}
	if reason := untrustedOwner(info); reason != "" {
		_ = file.Close()
		return nil, artifactFailure("verification", path, errors.New(reason))
	}
	if fileScope == "stamp" {
		cs.touch(path, info.ModTime())
	}
	if info.Size() > limit {
		_ = file.Close()
		return nil, artifactTooLarge("verification", path, scope, limit)
	}
	// The size is known, so read into a buffer that fits. It may still grow, up
	// to the limit, if the file does.
	buf := bytes.NewBuffer(make([]byte, 0, info.Size()+bytes.MinRead))
	_, readErr := buf.ReadFrom(io.LimitReader(file, limit+1))
	data := buf.Bytes()
	closeErr := file.Close()
	if readErr != nil {
		return nil, artifactFailure("verification", path, readErr)
	}
	if closeErr != nil {
		return nil, artifactFailure("verification", path, closeErr)
	}
	if int64(len(data)) > limit {
		return nil, artifactTooLarge("verification", path, scope, limit)
	}
	*accepted += int64(len(data))
	return data, nil
}

func validateArtifactDigests(digests map[string]string) error {
	names := artifactPayloadNames()
	if len(digests) != len(names) {
		return fmt.Errorf("stamp must contain exactly %d payload digests", len(names))
	}
	for _, name := range names {
		digest, ok := digests[name]
		if !ok || len(digest) != sha256.Size*2 {
			return fmt.Errorf("missing or malformed digest for %s", name)
		}
		if _, err := hex.DecodeString(digest); err != nil {
			return fmt.Errorf("malformed digest for %s: %w", name, err)
		}
	}
	return nil
}

func artifactPayloadNames() [5]string {
	return [5]string{artifactCoreName, artifactCoreTIName, artifactIfaceName, artifactConstructorsName, artifactMatchWarningsName}
}

// matchWarningJSON is one cached TC_MATCH_003 warning.
type matchWarningJSON struct {
	File    string `json:"file"`
	Line    int    `json:"line"`
	Column  int    `json:"column"`
	Arm     int    `json:"arm"`
	Pattern string `json:"pattern"`
}

func marshalMatchWarnings(ws []*types.MatchWarning) ([]byte, error) {
	out := make([]matchWarningJSON, len(ws))
	for i, w := range ws {
		out[i] = matchWarningJSON{File: w.Pos.File, Line: w.Pos.Line, Column: w.Pos.Column, Arm: w.Arm, Pattern: w.Pattern}
	}
	return json.Marshal(out)
}

func unmarshalMatchWarnings(data []byte) ([]*types.MatchWarning, error) {
	var in []matchWarningJSON
	if err := json.Unmarshal(data, &in); err != nil {
		return nil, err
	}
	out := make([]*types.MatchWarning, len(in))
	for i, w := range in {
		out[i] = &types.MatchWarning{Pos: ast.Pos{File: w.File, Line: w.Line, Column: w.Column}, Arm: w.Arm, Pattern: w.Pattern}
	}
	return out, nil
}

func (cs *CacheStore) entryDir(cacheKey string) string {
	return filepath.Join(cs.dir, cacheKey)
}
