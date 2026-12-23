package pkgmeta

import (
	"github.com/sunholo-data/ailang/internal/iface"
	"github.com/sunholo-data/ailang/internal/pkg"
)

// ContractsMarker mirrors internal/iface.ContractsMarker so external modules
// can verify signature-section parity without importing internal/iface.
const ContractsMarker = iface.ContractsMarker

// Package metadata, manifest, lockfile, and registry types.
type (
	PackageManifest = pkg.PackageManifest
	LockFile        = pkg.LockFile
	LockedPackage   = pkg.LockedPackage
	ResolvedPackage = pkg.ResolvedPackage
	RegistryIndex   = pkg.RegistryIndex
	IndexEntry      = pkg.IndexEntry
	RegistryClient  = pkg.RegistryClient
	VersionHistory  = pkg.VersionHistory
	HistoryEntry    = pkg.HistoryEntry
	Authority       = pkg.Authority
)

// Constants re-exported from internal/pkg.
const (
	VersionHistorySchema     = pkg.VersionHistorySchema
	DefaultCascadeMaxCostUSD = pkg.DefaultCascadeMaxCostUSD
	AuthHomeWrite            = pkg.AuthHomeWrite
	AuthNetwork              = pkg.AuthNetwork
	OperatorRemedy           = pkg.OperatorRemedy
	ManifestFile             = pkg.ManifestFile
)

// Manifest, lockfile, registry, and authority functions.
var (
	FindManifest             = pkg.FindManifest
	LoadManifest             = pkg.LoadManifest
	LoadManifestFile         = pkg.LoadManifestFile
	LoadLockFile             = pkg.LoadLockFile
	NewPackageLoader         = pkg.NewPackageLoader
	NewRegistryClient        = pkg.NewRegistryClient
	BumpSemver               = pkg.BumpSemver
	ParseRepositoryURL       = pkg.ParseRepositoryURL
	PackageAgentID           = pkg.PackageAgentID
	PreviousPublishedVersion = pkg.PreviousPublishedVersion
	Require                  = pkg.Require
)
