// Package pkgmeta exposes a narrow public Go API for AILANG package metadata,
// manifests, lockfiles, registry indices, semver bumping, authority guards,
// and interface contract markers.
//
// External tooling (such as ailang-ops) imports pkg/pkgmeta instead of
// internal/pkg or internal/iface directly (M-PLATFORM-SPLIT Stage 3A).
package pkgmeta
