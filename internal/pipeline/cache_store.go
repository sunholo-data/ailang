package pipeline

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/sunholo-data/ailang/internal/strutil"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/internal/core"
	_ "github.com/sunholo-data/ailang/internal/core" // registers gob types
	"github.com/sunholo-data/ailang/internal/iface"
	"github.com/sunholo-data/ailang/internal/pkg"
	"github.com/sunholo-data/ailang/internal/types"
)

// The compile cache: one directory per compiled module, named by its cache key.
//
//	<cache root>/compile/<format>/<key>/{artifacts.json, core.gob, ...}
//
// The root is the user's cache directory or AILANG_CACHE_DIR (config.CacheRoot),
// never a project: the artifacts are executable code, and a hash shows that a
// file is complete, not who wrote it (M-STARTUP-TIME phase 2a). One root serves
// every project and every build, so an entry's name is its whole key: two
// projects with a module `main`, or two builds, do not replace each other.
//
// An entry is written under a temporary name and renamed into place, so a
// reader sees all of it or none. No lock is taken anywhere.

// CacheStore reads and writes the compile cache under one checked directory.
type CacheStore struct {
	compileDir string // <root>/compile
	dir        string // <root>/compile/<format>
	dirMode    fs.FileMode
	fileMode   fs.FileMode
	base       *os.Root // compileDir, opened once: owner and mode were read from this handle
	format     *os.Root // dir, likewise

	artifactIO     cacheArtifactIO
	artifactCodec  cacheArtifactCodec
	artifactLimits artifactLimits

	invalid map[string]bool // keys whose entry failed to load: replace it, do not keep it
	used    map[string]bool // keys this run read or wrote: never removed by its own cleaning
	written int64           // bytes published by this run

	busy  func(error) bool // the entry is being removed or replaced right now
	waits int              // how often this run waited for that, see waitBusy
}

// errCacheMiss: there is no entry for the key. Not a fault, so not reported.
var errCacheMiss = errors.New("no cache entry")

// untrustedCacheError: the cache directory exists, but somebody other than the
// user or root can write it, so nothing in it may run.
type untrustedCacheError struct {
	path   string
	reason string
}

func (e *untrustedCacheError) Error() string { return e.path + ": " + e.reason }

// NewCacheStore opens the compile cache of config.CacheRoot. It takes no
// directory on purpose: a caller cannot point it at a project.
func NewCacheStore() (*CacheStore, error) {
	root, explicit, err := config.CacheRoot()
	if err != nil {
		return nil, err
	}
	return openCacheStore(root, explicit)
}

// openCacheStore opens <root>/compile. shared (an explicit AILANG_CACHE_DIR)
// makes new files readable for others, so that root can fill a cache that
// another user reads; the user's own directory is private.
func openCacheStore(root string, shared bool) (*CacheStore, error) {
	cs := &CacheStore{
		compileDir:     filepath.Join(root, "compile"),
		dirMode:        0o700,
		fileMode:       0o600,
		artifactCodec:  productionCacheArtifactCodec(),
		artifactLimits: productionArtifactLimits(),
		invalid:        map[string]bool{},
		used:           map[string]bool{},
		busy:           pkg.WindowsTransient,
	}
	if shared {
		cs.dirMode, cs.fileMode = 0o755, 0o644
	} else if err := refuseForeignHome(cs.compileDir); err != nil {
		return nil, err
	}
	cs.dir = filepath.Join(cs.compileDir, cacheKeyVersion)
	if err := os.MkdirAll(cs.compileDir, cs.dirMode); err != nil {
		return nil, fmt.Errorf("create cache dir: %w", err)
	}
	base, err := openTrustedDir(cs.compileDir)
	if err != nil {
		return nil, err
	}
	cs.base = base
	if err := cs.ensureFormatDir(); err != nil {
		cs.Close()
		return nil, err
	}
	cs.artifactIO = productionCacheArtifactIO(cs)
	return cs, nil
}

// refuseForeignHome keeps root from creating its cache in another user's home.
// `sudo` can keep HOME, and the user would be left with directories in
// ~/.cache that only root can write.
func refuseForeignHome(dir string) error {
	for {
		info, err := os.Stat(dir)
		if err == nil {
			if reason := foreignToRoot(info); reason != "" {
				return &untrustedCacheError{dir, reason}
			}
			return nil
		}
		parent := filepath.Dir(dir)
		if !errors.Is(err, fs.ErrNotExist) || parent == dir {
			return nil // creating it reports the fault
		}
		dir = parent
	}
}

// ensureFormatDir creates <compile>/<format> and checks it as compile itself.
func (cs *CacheStore) ensureFormatDir() error {
	info, err := cs.base.Lstat(cacheKeyVersion)
	if errors.Is(err, fs.ErrNotExist) { // a filled read-only cache needs no write
		if err := cs.base.Mkdir(cacheKeyVersion, cs.dirMode); err != nil && !errors.Is(err, fs.ErrExist) {
			return fmt.Errorf("create cache dir: %w", err)
		}
		info, err = cs.base.Lstat(cacheKeyVersion)
	}
	if err != nil {
		return fmt.Errorf("open cache dir: %w", err)
	}
	if !info.IsDir() {
		return &untrustedCacheError{cs.dir, "not a directory"}
	}
	format, err := cs.base.OpenRoot(cacheKeyVersion)
	if err != nil {
		return fmt.Errorf("open cache dir: %w", err)
	}
	if info, err = format.Stat("."); err == nil {
		if reason := untrustedOwner(info); reason != "" {
			err = &untrustedCacheError{cs.dir, reason}
		}
	}
	if err != nil {
		_ = format.Close()
		return err
	}
	if cs.format != nil { // Clear made the directory again
		_ = cs.format.Close()
	}
	cs.format = format
	return nil
}

// openTrustedDir opens dir and checks owner and mode on the open handle, so the
// directory cannot be exchanged between the check and its use.
func openTrustedDir(dir string) (*os.Root, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("open cache dir: %w", err)
	}
	info, err := root.Stat(".")
	if err != nil {
		_ = root.Close()
		return nil, fmt.Errorf("open cache dir: %w", err)
	}
	if reason := untrustedOwner(info); reason != "" {
		_ = root.Close()
		return nil, &untrustedCacheError{dir, reason}
	}
	return root, nil
}

// Close releases the directory handle. The store is unusable afterwards.
func (cs *CacheStore) Close() {
	if cs != nil && cs.base != nil {
		if cs.format != nil {
			_ = cs.format.Close()
		}
		_ = cs.base.Close()
	}
}

// formatDirName matches the directories compile/ holds, one per cache format.
var formatDirName = strutil.NewLazyRegexp(`^v[0-9]+$`)

// Clear removes every compiled module, of every cache format, and what older
// AILANG versions left directly under an AILANG_CACHE_DIR (modules/ and
// manifest.json). Other files stay.
func (cs *CacheStore) Clear() error {
	names, err := cs.artifactIO.readNames(cs.compileDir)
	if err != nil {
		return fmt.Errorf("remove compilation cache artifacts: %w", err)
	}
	for _, name := range names {
		if !formatDirName.Get().MatchString(name) && name != "modules" && name != "manifest.json" && name != grownName && name != cleanedName {
			continue
		}
		if err := cs.artifactIO.removeAll(filepath.Join(cs.compileDir, name)); err != nil {
			return fmt.Errorf("remove compilation cache artifacts: %w", err)
		}
	}
	return cs.ensureFormatDir()
}

// CacheStats describes what the compile cache holds.
type CacheStats struct {
	Dir     string
	Entries int
	Bytes   int64
}

// Stats counts the entries of every cache format.
func (cs *CacheStore) Stats() CacheStats {
	stats := CacheStats{Dir: cs.compileDir}
	for _, entry := range cs.listEntries(allParts) {
		stats.Entries++
		stats.Bytes += entry.bytes
	}
	return stats
}

// tempName is a fresh name in the format directory for an entry being written
// (".tmp-") or removed (".old-").
func (cs *CacheStore) tempName(prefix, key string) string {
	var b [8]byte
	_, _ = rand.Read(b[:]) // never fails (Go 1.24+)
	return filepath.Join(cs.dir, prefix+key+"-"+hex.EncodeToString(b[:]))
}

const (
	tempPrefix    = ".tmp-"
	removedPrefix = ".old-"
)

// CachedModule holds the full compiled state for a module, enabling
// compilation skip on cache hit. M-INCREMENTAL-TYPECHECK.
type CachedModule struct {
	Core         *core.Program               // Core IR (gob-encoded on disk)
	CoreTI       types.CoreTypeInfo          // Type info for Core nodes (JSON-encoded)
	Iface        *iface.Iface                // Module interface
	Constructors map[string]*ConstructorInfo // ADT constructors
	// MatchWarnings are the module's TC_MATCH_003 warnings: a hit skips the
	// type checker that finds them, so they are replayed from here.
	MatchWarnings []*types.MatchWarning

	Created     time.Time // when the entry was written (zero for a fresh compile)
	ifaceDigest string    // SHA-256 of the stored interface; see depDigest
}

// StoreArtifacts serializes a CachedModule to disk under its cache key.
// Core and CoreTypeInfo are gob-encoded; Iface and Constructors are JSON-encoded.
func (cs *CacheStore) StoreArtifacts(moduleID, cacheKey string, cm *CachedModule) error {
	return cs.storeArtifacts(moduleID, cacheKey, cm)
}

// LoadArtifacts deserializes a CachedModule from disk.
func (cs *CacheStore) LoadArtifacts(moduleID, expectedCacheKey string) (*CachedModule, error) {
	return cs.loadArtifacts(moduleID, expectedCacheKey)
}

// --- Iface full JSON serialization ---

type ifaceFullJSON struct {
	Module       string                       `json:"module"`
	Schema       string                       `json:"schema"`
	Digest       string                       `json:"digest"`
	Exports      map[string]*ifaceItemJSON    `json:"exports"`
	Constructors map[string]*ctorSchemeJSON   `json:"constructors"`
	Types        map[string]*iface.TypeExport `json:"types"`
	TypeAliases  map[string]json.RawMessage   `json:"type_aliases,omitempty"`
	AliasParams  map[string][]string          `json:"alias_params,omitempty"` // M-XMOD-ALIAS-POLY
	DerivedEq    []string                     `json:"derived_eq,omitempty"`
	// Tier fields (M-V1-STDLIB-SURFACE-POLISH M1). Without them a cache hit
	// served an interface with no tier, so `ailang iface std/<m>` and the
	// stdlib goldens lost `"tier"` on a warm cache (cache key v12).
	Tier string `json:"tier,omitempty"`
	// Reexports: a facade's `export import` table (M-PKG-PARALLEL-AGENTS C1);
	// Items is the nested interface of re-exported entries.
	Reexports *reexportsJSON `json:"reexports,omitempty"`
	// IFCTypes: the module's labelled type declarations for importers' IFC
	// pass (iface.IFCTypes; cache key v17). Absent for unlabelled modules.
	IFCTypes json.RawMessage `json:"ifc_types,omitempty"`
}

type reexportsJSON struct {
	Origins map[string]iface.ReexportOrigin `json:"origins"`
	Items   json.RawMessage                 `json:"items"`
}

type ifaceItemJSON struct {
	IFC             *types.ImportedIFCSig `json:"ifc"`
	Name            string                `json:"name"`
	Type            json.RawMessage       `json:"type"`
	Purity          bool                  `json:"purity"`
	Module          string                `json:"ref_module"`
	Symbol          string                `json:"ref_symbol"`
	Tier            string                `json:"tier,omitempty"`
	ReplacedBy      string                `json:"replaced_by,omitempty"`
	DeprecationNote string                `json:"deprecation_note,omitempty"`
	Contracts       []string              `json:"contracts,omitempty"`
}

type ctorSchemeJSON struct {
	TypeName   string            `json:"type_name"`
	CtorName   string            `json:"ctor_name"`
	FieldTypes []json.RawMessage `json:"field_types"`
	ResultType json.RawMessage   `json:"result_type"`
	Arity      int               `json:"arity"`
}

func marshalIfaceFull(ifc *iface.Iface) ([]byte, error) {
	if err := ifc.ValidateIFC(); err != nil {
		return nil, err
	}
	result := ifaceFullJSON{
		Module:       ifc.Module,
		Schema:       ifc.Schema,
		Digest:       ifc.Digest,
		Exports:      make(map[string]*ifaceItemJSON),
		Constructors: make(map[string]*ctorSchemeJSON),
		Types:        ifc.Types,
		DerivedEq:    ifc.DerivedEq,
		Tier:         ifc.Tier,
	}

	// Exports
	for name, item := range ifc.Exports {
		schemeBytes, err := types.MarshalScheme(item.Type)
		if err != nil {
			return nil, fmt.Errorf("marshal scheme for %s: %w", name, err)
		}
		result.Exports[name] = &ifaceItemJSON{
			IFC:             item.IFC,
			Name:            item.Name,
			Type:            schemeBytes,
			Purity:          item.Purity,
			Module:          item.Ref.Module,
			Symbol:          item.Ref.Name,
			Tier:            item.Tier,
			ReplacedBy:      item.ReplacedBy,
			DeprecationNote: item.DeprecationNote,
			Contracts:       item.Contracts,
		}
	}

	// Constructors
	for name, cs := range ifc.Constructors {
		fieldTypes := make([]json.RawMessage, len(cs.FieldTypes))
		for i, ft := range cs.FieldTypes {
			raw, err := json.Marshal(ft)
			if err != nil {
				return nil, fmt.Errorf("marshal constructor field type: %w", err)
			}
			fieldTypes[i] = raw
		}
		resultType, err := json.Marshal(cs.ResultType)
		if err != nil {
			return nil, fmt.Errorf("marshal constructor result type: %w", err)
		}
		result.Constructors[name] = &ctorSchemeJSON{
			TypeName:   cs.TypeName,
			CtorName:   cs.CtorName,
			FieldTypes: fieldTypes,
			ResultType: resultType,
			Arity:      cs.Arity,
		}
	}

	// TypeAliases
	if len(ifc.TypeAliases) > 0 {
		result.TypeAliases = make(map[string]json.RawMessage)
		for name, t := range ifc.TypeAliases {
			raw, err := json.Marshal(t)
			if err != nil {
				return nil, fmt.Errorf("marshal type alias %s: %w", name, err)
			}
			result.TypeAliases[name] = raw
		}
	}

	// AliasParams (M-XMOD-ALIAS-POLY): params for parameterized aliases.
	if len(ifc.AliasParams) > 0 {
		result.AliasParams = make(map[string][]string, len(ifc.AliasParams))
		for name, params := range ifc.AliasParams {
			result.AliasParams[name] = params
		}
	}

	ifcTypes, err := iface.MarshalIFCTypes(ifc.IFCTypes)
	if err != nil {
		return nil, err
	}
	result.IFCTypes = ifcTypes

	if rx := ifc.Reexported; rx != nil {
		items, err := marshalIfaceFull(rx.Items)
		if err != nil {
			return nil, fmt.Errorf("marshal re-exports: %w", err)
		}
		result.Reexports = &reexportsJSON{Origins: rx.Origins, Items: items}
	}

	return json.Marshal(result)
}

func unmarshalIfaceFull(data []byte) (*iface.Iface, error) {
	var d ifaceFullJSON
	if err := json.Unmarshal(data, &d); err != nil {
		return nil, err
	}

	if d.Schema != iface.SchemaVersion || d.Exports == nil {
		return nil, fmt.Errorf("incompatible or missing IFC interface metadata; recompile module from source")
	}

	ifc := &iface.Iface{
		Module:       d.Module,
		Schema:       d.Schema,
		Digest:       d.Digest,
		Exports:      make(map[string]*iface.IfaceItem),
		Constructors: make(map[string]*iface.ConstructorScheme),
		Types:        d.Types,
		TypeAliases:  make(map[string]types.Type),
		AliasParams:  make(map[string][]string),
		DerivedEq:    d.DerivedEq,
		Tier:         d.Tier,
	}

	// Exports
	for name, item := range d.Exports {
		if item == nil {
			return nil, fmt.Errorf("missing interface export %s", name)
		}
		scheme, err := types.UnmarshalScheme(item.Type)
		if err != nil {
			return nil, fmt.Errorf("unmarshal scheme for %s: %w", name, err)
		}
		ifc.Exports[name] = &iface.IfaceItem{
			IFC:             item.IFC,
			Name:            item.Name,
			Type:            scheme,
			Purity:          item.Purity,
			Ref:             core.GlobalRef{Module: item.Module, Name: item.Symbol},
			Tier:            item.Tier,
			ReplacedBy:      item.ReplacedBy,
			DeprecationNote: item.DeprecationNote,
			Contracts:       item.Contracts,
		}
	}

	// Constructors
	for name, cs := range d.Constructors {
		fieldTypes := make([]types.Type, len(cs.FieldTypes))
		for i, raw := range cs.FieldTypes {
			t, err := types.UnmarshalType(raw)
			if err != nil {
				return nil, fmt.Errorf("unmarshal constructor field type: %w", err)
			}
			fieldTypes[i] = t
		}
		resultType, err := types.UnmarshalType(cs.ResultType)
		if err != nil {
			return nil, fmt.Errorf("unmarshal constructor result type: %w", err)
		}
		ifc.Constructors[name] = &iface.ConstructorScheme{
			TypeName:   cs.TypeName,
			CtorName:   cs.CtorName,
			FieldTypes: fieldTypes,
			ResultType: resultType,
			Arity:      cs.Arity,
		}
	}

	// TypeAliases
	for name, raw := range d.TypeAliases {
		t, err := types.UnmarshalType(raw)
		if err != nil {
			return nil, fmt.Errorf("unmarshal type alias %s: %w", name, err)
		}
		ifc.TypeAliases[name] = t
	}

	// AliasParams (M-XMOD-ALIAS-POLY)
	for name, params := range d.AliasParams {
		ifc.AliasParams[name] = params
	}

	ifcTypes, err := iface.UnmarshalIFCTypes(d.IFCTypes)
	if err != nil {
		return nil, err
	}
	ifc.IFCTypes = ifcTypes

	if d.Reexports != nil {
		items, err := unmarshalIfaceFull(d.Reexports.Items)
		if err != nil {
			return nil, fmt.Errorf("unmarshal re-exports: %w", err)
		}
		ifc.Reexported = &iface.Reexports{Origins: d.Reexports.Origins, Items: items}
	}

	if err := ifc.ValidateIFC(); err != nil {
		return nil, err
	}
	return ifc, nil
}

// --- ConstructorInfo JSON serialization ---

type constructorInfoJSON struct {
	TypeName       string            `json:"type_name"`
	CtorName       string            `json:"ctor_name"`
	Arity          int               `json:"arity"`
	TypeParamCount int               `json:"type_param_count"`
	TypeParamNames []string          `json:"type_param_names,omitempty"`
	FieldTypes     []json.RawMessage `json:"field_types,omitempty"`
}

func marshalConstructors(ctors map[string]*ConstructorInfo) ([]byte, error) {
	m := make(map[string]*constructorInfoJSON)
	for name, ci := range ctors {
		fieldTypes := make([]json.RawMessage, len(ci.InternalFieldTypes))
		for i, ft := range ci.InternalFieldTypes {
			raw, err := json.Marshal(ft)
			if err != nil {
				return nil, err
			}
			fieldTypes[i] = raw
		}
		m[name] = &constructorInfoJSON{
			TypeName:       ci.TypeName,
			CtorName:       ci.CtorName,
			Arity:          ci.Arity,
			TypeParamCount: ci.TypeParamCount,
			TypeParamNames: ci.TypeParamNames,
			FieldTypes:     fieldTypes,
		}
	}
	return json.Marshal(m)
}

func unmarshalConstructors(data []byte) (map[string]*ConstructorInfo, error) {
	var m map[string]*constructorInfoJSON
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}

	result := make(map[string]*ConstructorInfo)
	for name, cij := range m {
		fieldTypes := make([]types.Type, len(cij.FieldTypes))
		for i, raw := range cij.FieldTypes {
			t, err := types.UnmarshalType(raw)
			if err != nil {
				return nil, err
			}
			fieldTypes[i] = t
		}
		result[name] = &ConstructorInfo{
			TypeName:           cij.TypeName,
			CtorName:           cij.CtorName,
			Arity:              cij.Arity,
			TypeParamCount:     cij.TypeParamCount,
			TypeParamNames:     cij.TypeParamNames,
			InternalFieldTypes: fieldTypes,
			// Note: FieldTypes ([]ast.Type) is not cached — it's only used during
			// interface building, which we skip on cache hit.
		}
	}
	return result, nil
}
