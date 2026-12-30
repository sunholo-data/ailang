package apiserver

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// M-SERVEAPI-ENTRY-SURFACE: entry vs dependency module classification,
// surface projection, --mcp-include resolution, and startup diagnostics.

func normalizePhysicalPath(p string) (string, error) {
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		abs = resolved
	}
	return filepath.Clean(abs), nil
}

// recordEntryPaths classifies the operator's CLI path arguments before any
// module compiles, so registerModule sees the full entry set even when an
// earlier file imports a later CLI argument (M-SERVEAPI-ENTRY-SURFACE D1).
func (s *Server) recordEntryPaths(paths []string) error {
	for _, p := range paths {
		info, err := os.Stat(p)
		if err != nil {
			return fmt.Errorf("cannot access %s: %w", p, err)
		}
		abs, err := normalizePhysicalPath(p)
		if err != nil {
			return fmt.Errorf("failed to resolve %s: %w", p, err)
		}
		s.mu.Lock()
		if info.IsDir() {
			s.addNamedDirLocked(abs)
		} else {
			if s.namedFiles == nil {
				s.namedFiles = make(map[string]bool)
			}
			s.namedFiles[abs] = true
		}
		s.mu.Unlock()
	}
	return nil
}

// recordEntryDir marks dir as a named directory for direct LoadProject callers.
func (s *Server) recordEntryDir(dir string) {
	abs, err := normalizePhysicalPath(dir)
	if err != nil {
		return
	}
	s.mu.Lock()
	s.addNamedDirLocked(abs)
	s.mu.Unlock()
}

func (s *Server) addNamedDirLocked(cleanAbs string) {
	withSep := cleanAbs + string(filepath.Separator)
	for _, existing := range s.namedDirs {
		if existing == withSep {
			return
		}
	}
	s.namedDirs = append(s.namedDirs, withSep)
}

// isEntryPath reports whether physicalPath was named directly or lives under a
// named directory.
func (s *Server) isEntryPath(physicalPath string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.namedFiles[physicalPath] {
		return true
	}
	return underAnyDir(physicalPath, s.namedDirs)
}

func underAnyDir(physicalPath string, namedDirs []string) bool {
	for _, dirWithSep := range namedDirs {
		if strings.HasPrefix(physicalPath, dirWithSep) {
			return true
		}
	}
	return false
}

// surfaceMember reports whether export of mod belongs on the auto-generated
// surface (HTTP, OpenAPI, introspection). Entry modules and --include-imports
// use loadedExportMember; dependency modules admit only explicit @route
// declarations (M-SERVEAPI-ENTRY-SURFACE D2).
func (s *Server) surfaceMember(mod *ModuleInfo, export ExportInfo) bool {
	if s.includeImports || (mod != nil && mod.Entry) {
		return loadedExportMember(s.routesOnly, export)
	}
	if export.IsNoExpose || export.IsWS {
		return false
	}
	return export.RoutePath != ""
}

// isModuleExportExposed is the HTTP/OpenAPI/introspection projection of
// surfaceMember, narrowed by --mcp-connect-only and _auth identity rules.
func (s *Server) isModuleExportExposed(mod *ModuleInfo, export ExportInfo) bool {
	return s.surfaceMember(mod, export) && !s.connectOnlyHidden(export) && !export.NeedsIdentity
}

// ValidateMCPInclude verifies every --mcp-include argument matches a loaded
// module. Unmatched targets fail startup loudly (M-SERVEAPI-ENTRY-SURFACE D4).
func (s *Server) ValidateMCPInclude() error {
	_, err := s.resolveMCPInclude()
	return err
}

// resolveMCPInclude maps each --mcp-include target to its matched module's
// RelPath (info.Path). Match order: RelPath, CanonicalID, DeclaredPath, then
// RelPath with a trailing ".ail" stripped.
func (s *Server) resolveMCPInclude() (map[string]bool, error) {
	if len(s.mcpIncludeArgs) == 0 {
		return nil, nil
	}
	modules := s.GetModules()
	matched := make(map[string]bool, len(s.mcpIncludeArgs))
	for _, raw := range s.mcpIncludeArgs {
		want := strings.TrimSpace(raw)
		if want == "" {
			return nil, fmt.Errorf("--mcp-include: module name cannot be empty")
		}
		target := matchMCPIncludeTarget(modules, want)
		if target == "" {
			loaded := make([]string, 0, len(modules))
			for _, info := range modules {
				if info != nil {
					loaded = append(loaded, info.Path)
				}
			}
			sort.Strings(loaded)
			return nil, fmt.Errorf("--mcp-include %q matched no loaded module (loaded: %s)", want, strings.Join(loaded, ", "))
		}
		matched[target] = true
	}
	return matched, nil
}

func matchMCPIncludeTarget(modules map[string]*ModuleInfo, want string) string {
	// 1. Exact RelPath (info.Path)
	for _, info := range modules {
		if info != nil && info.Path == want {
			return info.Path
		}
	}
	// 2. Exact CanonicalID
	for _, info := range modules {
		if info != nil && info.CanonicalID != "" && info.CanonicalID == want {
			return info.Path
		}
	}
	// 3. Exact DeclaredPath
	for _, info := range modules {
		if info != nil && info.DeclaredPath != "" && info.DeclaredPath == want {
			return info.Path
		}
	}
	// 4. Convenience: strip trailing ".ail" against RelPath
	if strings.HasSuffix(want, ".ail") {
		trimmed := filepath.ToSlash(strings.TrimSuffix(want, ".ail"))
		for _, info := range modules {
			if info != nil && info.Path == trimmed {
				return info.Path
			}
		}
	}
	return ""
}

// entrySurfaceBannerLines returns the boot-time surface summary lines:
//   - in default mode (D6): names entry modules and any dependency modules with
//     exports that are not auto-exposed, together with the opt-in controls;
//   - under --include-imports (D5): emits a WARN naming each dependency module
//     actually served across auto-generated surfaces.
func (s *Server) entrySurfaceBannerLines() []string {
	s.mu.RLock()
	var entries, deps []*ModuleInfo
	for _, m := range s.modules {
		if m == nil {
			continue
		}
		if m.Entry {
			entries = append(entries, m)
		} else if len(m.Exports) > 0 {
			deps = append(deps, m)
		}
	}
	s.mu.RUnlock()

	if len(deps) == 0 {
		return nil
	}

	sort.Slice(entries, func(i, j int) bool { return entries[i].Path < entries[j].Path })
	sort.Slice(deps, func(i, j int) bool { return deps[i].Path < deps[j].Path })

	if s.includeImports {
		parts := make([]string, 0, len(deps))
		for _, d := range deps {
			parts = append(parts, fmt.Sprintf("%s (%d exports)", d.Path, len(d.Exports)))
		}
		noun := "module"
		if len(deps) != 1 {
			noun = "modules"
		}
		return []string{
			fmt.Sprintf("  WARN: --include-imports: serving %d dependency %s: %s (on MCP+HTTP+OpenAPI+A2A)",
				len(deps), noun, strings.Join(parts, ", ")),
		}
	}

	var lines []string
	if len(entries) > 0 {
		entryParts := make([]string, 0, len(entries))
		for _, e := range entries {
			entryParts = append(entryParts, fmt.Sprintf("%s (%d exports)", e.Path, len(e.Exports)))
		}
		lines = append(lines, fmt.Sprintf("  Entry surface: %s", strings.Join(entryParts, ", ")))
	}
	depParts := make([]string, 0, len(deps))
	for _, d := range deps {
		depParts = append(depParts, fmt.Sprintf("%s (%d exports)", d.Path, len(d.Exports)))
	}
	lines = append(lines, fmt.Sprintf("  Loaded as dependencies (not exposed): %s — use @mcp on an export, --mcp-include <module>, or --include-imports",
		strings.Join(depParts, ", ")))
	return lines
}

func (s *Server) logEntrySurfaceSummary() {
	for _, line := range s.entrySurfaceBannerLines() {
		log.Println(line)
	}
}
