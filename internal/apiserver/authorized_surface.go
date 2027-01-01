package apiserver

import "fmt"

func loadedExportMember(routesOnly bool, export ExportInfo) bool {
	// A WebSocket route is served only by its upgrade handler: it is not an
	// HTTP function, an OpenAPI operation, an MCP tool or an A2A skill.
	if export.IsNoExpose || export.IsWS {
		return false
	}
	// --routes-only keeps undeclared helpers off every surface; @route and an
	// _auth param are both explicit declarations. Most _auth exports are gated
	// MCP tools with no @route, so without this a --routes-only service could
	// never serve one (the executor runs both).
	return !routesOnly || export.RoutePath != "" || export.NeedsIdentity
}

// isExposed is the projection of the loaded-export gateway for surfaces with no
// verified caller: A2A today, and any transport added later. It is the gateway
// narrowed by connectOnlyHidden and by NeedsIdentity; the MCP surfaces use
// loadedExportMember, and plain HTTP uses isHTTPServed.
//
// An export that declares _auth is never here: _auth binds only from a
// verified identity. The MCP agent surface omits it in registerTools.
func (s *Server) isExposed(export ExportInfo) bool {
	return loadedExportMember(s.routesOnly, export) && !s.connectOnlyHidden(export) && !export.NeedsIdentity
}

// isHTTPServed is isExposed for plain HTTP: function dispatch, OpenAPI, _meta
// and the startup banner. HTTP differs in one way: callFunction verifies the
// caller of an _auth export (route_identity.go), so one that asks for an HTTP
// address with @route gets it. An _auth export without @route stays MCP-only.
func (s *Server) isHTTPServed(export ExportInfo) bool {
	if !export.NeedsIdentity {
		return s.isExposed(export)
	}
	return export.RoutePath != "" && loadedExportMember(s.routesOnly, export) && !s.connectOnlyHidden(export)
}

// hasAutoAddress reports whether export answers at the automatic
// /api/{module}/{function} address. Under --routes-only nothing does. A @raw
// export never does: only its @route path builds the request record it takes,
// so here the client's JSON would stand in for that record.
func (s *Server) hasAutoAddress(export ExportInfo) bool {
	return !s.routesOnly && !export.IsRaw && s.isHTTPServed(export)
}

// connectOnlyHidden reports whether --mcp-connect-only keeps export off plain
// HTTP. Under that flag a tool is reachable only through the gated
// /mcp/connect/, so HTTP serves @nomcp exports alone (the OAuth and sign-in
// routes). Without it, an executor tool with an @route would be callable by
// anyone as POST /api/... on a public service.
func (s *Server) connectOnlyHidden(export ExportInfo) bool {
	return s.mcpConnectOnly && !export.IsNoMCP
}

// routesOnlyHint returns a banner line when @route exports and auto-exposed
// exports coexist without --routes-only: the operator may not know the plain
// exports are served too. It is a hint, not a default flip
// (M-SERVEAPI-OPERATOR-SURFACE D3).
func (s *Server) routesOnlyHint() string {
	if s.routesOnly {
		return ""
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	routed, auto := 0, 0
	for _, mod := range s.modules {
		for _, exp := range mod.Exports {
			switch {
			case exp.RoutePath != "":
				routed++
			case exp.Arity >= 0 && loadedExportMember(false, exp):
				auto++
			}
		}
	}
	if routed == 0 || auto == 0 {
		return ""
	}
	return fmt.Sprintf("  Note: %d @route endpoint(s) and %d auto-generated /api/ endpoint(s) are both served; pass --routes-only to serve only the @route ones", routed, auto)
}
