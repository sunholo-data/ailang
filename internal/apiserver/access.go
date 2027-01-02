package apiserver

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/sunholo-data/ailang/internal/ast"
)

// Every export reachable over HTTP
// has one access class, and a public server says which exports have none.

const accessAnnotation = "access"

// The access classes, as /api/_meta reports them.
const (
	accessVerified   = "verified"   // _auth: the server checked who is calling
	accessPublic     = "public"     // @access("public"): anyone may call it
	accessHandler    = "handler"    // @access("handler"): the function checks the request itself
	accessSharedKey  = "shared_key" // --api-key-header/--api-key-env: a key for the whole service
	accessUndeclared = "undeclared" // nothing says who may call it
)

// extractAccessAnnotations records @access. The parser has checked its value.
func extractAccessAnnotations(modInfo *ModuleInfo, file *ast.File) error {
	for _, fn := range file.Funcs {
		declared := ""
		for _, ann := range fn.Annotations {
			if ann.Name != accessAnnotation {
				continue
			}
			if declared != "" {
				return fmt.Errorf("%s.%s: more than one @access; an export has one access class", modInfo.Path, fn.Name)
			}
			if v := stringLitArgs(ann); len(v) == 1 {
				declared = v[0]
			}
		}
		if declared == "" {
			continue
		}
		for i := range modInfo.Exports {
			e := &modInfo.Exports[i]
			if e.Name != fn.Name {
				continue
			}
			if e.NeedsIdentity {
				return fmt.Errorf("%s.%s: @access(%q) with _auth: _auth already says that only a verified caller may call it; remove @access", modInfo.Path, fn.Name, declared)
			}
			e.DeclaredAccess = declared
		}
	}
	return nil
}

// accessClass is export's one access class on this server.
func (s *Server) accessClass(export ExportInfo) string {
	switch {
	case export.NeedsIdentity:
		return accessVerified
	case export.DeclaredAccess != "":
		return export.DeclaredAccess
	case export.MCPAuth == mcpAuthNoAuth && s.onConnect(export):
		return accessPublic
	case s.apiKeyHeader != "" && s.apiKeyEnv != "" && !s.openOnConnect(export) &&
		!apiKeyExempt(export.RoutePath) && !s.isOpenUIResource(export):
		return accessSharedKey
	}
	return accessUndeclared
}

// openOnConnect reports whether export is an ungated tool on /mcp/connect/,
// which the service-wide API key does not cover. @mcp_auth("noauth") declares
// exactly that (accessPublic), so it does not count as undeclared.
func (s *Server) openOnConnect(export ExportInfo) bool {
	return !s.mcpConnectOnly && export.MCPAuth == "" && s.onConnect(export)
}

// onConnect reports whether export is a tool on /mcp/connect/.
func (s *Server) onConnect(export ExportInfo) bool {
	return s.mcpEnabled && loadedExportMember(s.routesOnly, export) && !export.IsNoMCP && !export.IsAgentOnly &&
		hasListedSurface(s.modules)
}

// isOpenUIResource reports whether export is an @mcp_ui_resource that MCP
// serves over HTTP. resources/read runs its function for anyone, with no token
// and, on /mcp/connect/, no API key.
func (s *Server) isOpenUIResource(export ExportInfo) bool {
	return s.mcpEnabled && export.UIResource != ""
}

// undeclaredExports names, sorted, every export that HTTP can reach and that
// does not say who may call it. It covers WebSocket routes, MCP UI resources and
// the --a2a-message handler, which isHTTPServed does not.
func (s *Server) undeclaredExports() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	names := map[string]bool{}
	for _, info := range s.modules {
		for _, e := range info.Exports {
			reachable := s.isHTTPServed(e) || (e.IsWS && !s.connectOnlyHidden(e)) || s.isOpenUIResource(e)
			if reachable && s.accessClass(e) == accessUndeclared {
				names[info.Path+"/"+e.Name] = true
			}
		}
	}
	// Under --mcp-connect-only /a2a/ is behind the Bearer gate.
	if h := s.a2aHandlerFn; h != nil && !s.mcpConnectOnly && s.accessClass(h.export) == accessUndeclared {
		names[h.modPath+"/"+h.export.Name] = true
	}
	out := make([]string, 0, len(names))
	for n := range names {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

const howToDeclareAccess = `take _auth (a verified caller), or add @access("public") (anyone) or @access("handler") (the function checks the request itself)`

// ValidateAccess is --require-access: a server does not start while an export
// it serves over HTTP has no access class. Loopback is not exempt: behind a
// reverse proxy, a server on loopback is public and cannot tell. Run it after
// ValidateA2A, which resolves the --a2a-message handler.
func (s *Server) ValidateAccess() error {
	if !s.requireAccess {
		return nil
	}
	if s.watch {
		return errors.New("--require-access cannot be combined with --watch: a reload could add an endpoint after the check")
	}
	if names := s.undeclaredExports(); len(names) > 0 {
		return fmt.Errorf("--require-access: %d export(s) served on %s do not say who may call them:\n  - %s\nFor each one, %s",
			len(names), s.bindHost(), strings.Join(names, "\n  - "), howToDeclareAccess)
	}
	return nil
}

// publicAddressWarnings are the startup lines for a server on a public
// address: exports with no access class, and file or network access with no
// limit. A loopback server gets none.
func (s *Server) publicAddressWarnings() []string {
	if isLoopbackHost(s.bindHost()) {
		return nil
	}
	var out []string
	if names := s.undeclaredExports(); len(names) > 0 {
		out = append(out, fmt.Sprintf("  WARNING: %d export(s) on a public address do not say who may call them: %s. For each one, %s. --require-access refuses to start instead.",
			len(names), strings.Join(names, ", "), howToDeclareAccess))
	}
	if s.effCtx == nil {
		return out
	}
	if s.effCtx.HasCap("FS") && s.effCtx.Env.Sandbox == "" {
		out = append(out, "  WARNING: FS is granted on a public address without a sandbox: handlers can open any file this process can. Set AILANG_FS_SANDBOX to the one directory they need.")
	}
	if s.effCtx.HasCap("Net") && (s.effCtx.Net == nil || len(s.effCtx.Net.AllowedDomains) == 0) {
		out = append(out, "  WARNING: Net is granted on a public address for every host, including internal ones. List the hosts handlers need with --net-allow-domains; a handler that fetches addresses sent by users should declare Net[scope=public].")
	}
	return out
}
