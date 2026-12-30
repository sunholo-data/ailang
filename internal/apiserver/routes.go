package apiserver

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"sort"
	"strings"

	"github.com/petermattis/goid"
	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/eval"
)

// goroutineID returns the current goroutine ID for debug logging.
// Uses goid package (~3ns) instead of runtime.Stack (~500ns).
func goroutineID() int {
	return int(goid.Get())
}

// RouteEntry represents a custom route defined by a @route annotation.
type RouteEntry struct {
	Method       string   // "GET", "POST", etc.
	Path         string   // "/general/v0/general"
	Module       string   // module path
	Function     string   // function name
	IsRaw        bool     // @raw: pass full HttpRequest record instead of parsed args
	IsNowrap     bool     // @nowrap: skip FunctionCallResponse envelope, return raw JSON
	ParamNames   []string // parameter names for named JSON binding
	ParamTypes   []string // parameter type strings for zero-value padding
	ParamSchemas []ParamSchema
	ParamZeros   []any    // declared-record zeros (param_zero.go)
	IsWS         bool     // @route("WS", ...): WebSocket upgrade route
	Effects      []string // declared effect row (WS routes)
	WSReq        []string // WS routes: the req record fields the handler declares
	WSReqIssue   string   // WS routes: why the declared req record is refused
}

// extractParamInfo populates ExportInfo.ParamNames and ExportInfo.ParamTypes
// from the parsed AST for all exported functions. This enables named JSON
// parameter binding and zero-value padding for missing parameters.
func extractParamInfo(modInfo *ModuleInfo, file *ast.File) {
	aliases := recordAliases(file)
	for _, fn := range file.Funcs {
		if !fn.IsExport {
			continue
		}
		names := make([]string, len(fn.Params))
		types := make([]string, len(fn.Params))
		for i, p := range fn.Params {
			names[i] = p.Name
			types[i] = paramTypeToString(p.Type)
		}
		for i := range modInfo.Exports {
			if modInfo.Exports[i].Name == fn.Name {
				modInfo.Exports[i].ParamNames = names
				modInfo.Exports[i].ParamTypes = types
				modInfo.Exports[i].ParamSchemas = extractParamSchemas(fn.Params, aliases)
				modInfo.Exports[i].ParamZeros = extractParamZeros(fn.Params, aliases)
				break
			}
		}
	}
}

// paramTypeToString converts an ast.Type to a simple type name string
// used for zero-value padding of missing parameters.
func paramTypeToString(t ast.Type) string {
	if t == nil {
		return "unknown"
	}
	switch v := t.(type) {
	case *ast.SimpleType:
		return v.Name
	case *ast.ListType:
		return "list"
	case *ast.ArrayType:
		return "array"
	case *ast.RecordType:
		return "record"
	case *ast.TypeApp:
		// [T] parses as list[T]; without this a list param read "unknown":
		// its MCP schema said "string" and @optional refused its zero.
		if len(v.Args) == 1 && v.Constructor == "list" {
			return "list"
		}
		if len(v.Args) == 1 && v.Constructor == "Array" {
			return "array"
		}
		return "unknown"
	case *ast.LabelledType:
		// IFC label/refinement — delegate to base type for name extraction.
		return v.Base.String()
	default:
		return "unknown"
	}
}

// extractRouteAnnotations populates ExportInfo.RouteMethod/RoutePath from
// @route annotations found in the parsed AST.
func extractRouteAnnotations(modInfo *ModuleInfo, file *ast.File) {
	for _, fn := range file.Funcs {
		routeAnn := fn.GetAnnotation("route")
		if routeAnn == nil || len(routeAnn.Args) < 2 {
			continue
		}
		methodLit, ok1 := routeAnn.Args[0].(*ast.Literal)
		pathLit, ok2 := routeAnn.Args[1].(*ast.Literal)
		if !ok1 || !ok2 || methodLit.Kind != ast.StringLit || pathLit.Kind != ast.StringLit {
			continue
		}
		method := methodLit.Value.(string)
		path := pathLit.Value.(string)
		isRaw := fn.GetAnnotation("raw") != nil
		isNowrap := fn.GetAnnotation("nowrap") != nil
		var effs []string
		for _, e := range fn.Effects {
			if !e.IsRowVar {
				effs = append(effs, e.Name)
			}
		}

		// Find matching export and set route info
		for i := range modInfo.Exports {
			if modInfo.Exports[i].Name == fn.Name {
				modInfo.Exports[i].RouteMethod = method
				modInfo.Exports[i].RoutePath = path
				modInfo.Exports[i].IsRaw = isRaw
				modInfo.Exports[i].IsNowrap = isNowrap
				modInfo.Exports[i].IsWS = method == "WS"
				modInfo.Exports[i].Effects = effs
				if method != "WS" {
					modInfo.Exports[i].ResponseHeadersIssue = declaredResponseHeadersIssue(fn, file)
				}
				if method == "WS" {
					modInfo.Exports[i].WSReq, modInfo.Exports[i].WSReqIssue = extractWSReq(fn)
				}
				modInfo.Exports[i].IsNoExpose = false // @route overrides @noexpose
				flags := ""
				if isRaw {
					flags += " raw"
				}
				if isNowrap {
					flags += " nowrap"
				}
				if flags != "" {
					log.Printf("    Route: %s %s -> %s (%s)", method, path, fn.Name, strings.TrimSpace(flags))
				} else {
					log.Printf("    Route: %s %s -> %s", method, path, fn.Name)
				}
				break
			}
		}
	}
}

// extractDocComments reads the source file and extracts -- comment lines
// immediately preceding each exported function declaration. The collected
// comment text (with leading "-- " stripped) is stored in ExportInfo.DocComment.
func extractDocComments(modInfo *ModuleInfo, file *ast.File, filePath string) {
	src, err := os.ReadFile(filePath)
	if err != nil {
		return // best-effort: no source = no doc comments
	}
	lines := strings.Split(string(src), "\n")

	for _, fn := range file.Funcs {
		if !fn.IsExport {
			continue
		}
		// fn.Pos.Line is 1-based. Scan backwards from the line before the func.
		funcLine := fn.Pos.Line - 1 // convert to 0-based index
		if funcLine <= 0 || funcLine > len(lines) {
			continue
		}

		// Skip annotation lines (@route, @raw, etc.) above the func
		scanLine := funcLine - 1
		for scanLine >= 0 {
			trimmed := strings.TrimSpace(lines[scanLine])
			if strings.HasPrefix(trimmed, "@") {
				scanLine--
				continue
			}
			break
		}

		// Collect consecutive -- comment lines
		var commentLines []string
		for scanLine >= 0 {
			trimmed := strings.TrimSpace(lines[scanLine])
			if strings.HasPrefix(trimmed, "--") {
				// Strip "-- " or "--" prefix
				text := strings.TrimPrefix(trimmed, "-- ")
				if text == trimmed {
					text = strings.TrimPrefix(trimmed, "--")
				}
				commentLines = append([]string{text}, commentLines...)
				scanLine--
			} else {
				break
			}
		}

		if len(commentLines) == 0 {
			continue
		}

		doc := strings.Join(commentLines, "\n")
		for i := range modInfo.Exports {
			if modInfo.Exports[i].Name == fn.Name {
				modInfo.Exports[i].DocComment = doc
				break
			}
		}
	}
}

// extractMCPNameAnnotations populates ExportInfo.MCPName from @mcp_name("name")
// annotations found in the parsed AST. Author-supplied names override AILANG's
// auto-generated MCP tool names.
func extractMCPNameAnnotations(modInfo *ModuleInfo, file *ast.File) {
	for _, fn := range file.Funcs {
		ann := fn.GetAnnotation("mcp_name")
		if ann == nil || len(ann.Args) < 1 {
			continue
		}
		nameLit, ok := ann.Args[0].(*ast.Literal)
		if !ok || nameLit.Kind != ast.StringLit {
			continue
		}
		mcpName := nameLit.Value.(string)
		for i := range modInfo.Exports {
			if modInfo.Exports[i].Name == fn.Name {
				modInfo.Exports[i].MCPName = mcpName
				break
			}
		}
	}
}

// extractMCPToolMetaAnnotations populates ExportInfo.MCPTitle and MCPHints
// from @mcp_title("...") and @mcp_hints("...", ...). Values are recorded as
// written; registerTools validates the hint vocabulary via
// protocol.ResolveToolHints, where an invalid list is an author error.
//
// Purity remains the checked interface value copied by extractModuleInfo.
func extractMCPToolMetaAnnotations(modInfo *ModuleInfo, file *ast.File) {
	aliases := recordAliases(file)
	for _, fn := range file.Funcs {
		title := fn.GetAnnotation("mcp_title")
		hints := fn.GetAnnotation("mcp_hints")
		auth := fn.GetAnnotation("mcp_auth")
		secret := fn.GetAnnotation("mcp_secret")
		for i := range modInfo.Exports {
			if modInfo.Exports[i].Name != fn.Name {
				continue
			}
			if title != nil {
				if names := stringLitArgs(title); len(names) == 1 {
					modInfo.Exports[i].MCPTitle = names[0]
				}
			}
			if hints != nil {
				modInfo.Exports[i].MCPHints = stringLitArgs(hints)
				modInfo.Exports[i].HasMCPHints = true
			}
			if auth != nil {
				if v := stringLitArgs(auth); len(v) == 1 {
					modInfo.Exports[i].MCPAuth = v[0]
				}
			}
			if secret != nil {
				modInfo.Exports[i].MCPSecret = stringLitArgs(secret)
			}
			modInfo.Exports[i].IsAgentOnly = fn.GetAnnotation("mcp_agent_only") != nil
			modInfo.Exports[i].IsExperimental = fn.IsExperimental()
			if fn.GetAnnotation("mcp_token_verifier") != nil {
				e := &modInfo.Exports[i]
				e.IsTokenVerifier = true
				e.IsNoMCP = true
				if e.RoutePath == "" {
					e.IsNoExpose = true
				}
				e.VerifierSigOK, e.VerifierIdentity = verifierSignature(fn, aliases)
			}
			break
		}
	}
}

// stringLitArgs returns an annotation's string-literal args in order.
func stringLitArgs(ann *ast.Annotation) []string {
	var out []string
	for _, a := range ann.Args {
		if lit, ok := a.(*ast.Literal); ok && lit.Kind == ast.StringLit {
			out = append(out, lit.Value.(string))
		}
	}
	return out
}

// extractOptionalAnnotations populates ExportInfo.Optional from
// @optional("param", ...) annotations. Names are recorded as written;
// validateOptionalParams checks them against the signature at MCP registration.
func extractOptionalAnnotations(modInfo *ModuleInfo, file *ast.File) {
	for _, fn := range file.Funcs {
		ann := fn.GetAnnotation("optional")
		if ann == nil {
			continue
		}
		var names []string
		for _, a := range ann.Args {
			if lit, ok := a.(*ast.Literal); ok && lit.Kind == ast.StringLit {
				names = append(names, lit.Value.(string))
			}
		}
		for i := range modInfo.Exports {
			if modInfo.Exports[i].Name == fn.Name {
				modInfo.Exports[i].Optional = names
				break
			}
		}
	}
}

// extractNoExposeAnnotations marks exported functions with @noexpose as hidden
// from HTTP endpoints. Functions with @route are never hidden (route overrides noexpose).
func extractNoExposeAnnotations(modInfo *ModuleInfo, file *ast.File) {
	for _, fn := range file.Funcs {
		if fn.GetAnnotation("noexpose") == nil {
			continue
		}
		for i := range modInfo.Exports {
			if modInfo.Exports[i].Name == fn.Name && modInfo.Exports[i].RoutePath == "" {
				modInfo.Exports[i].IsNoExpose = true
				break
			}
		}
	}
}

// extractNoMCPAnnotations marks exported functions with @nomcp as hidden from
// the MCP tool surface (tools/list and tools/call). Unlike @noexpose, @nomcp is
// NOT reset by @route — the flag is set UNCONDITIONALLY so a @route @nomcp
// handler is still served over HTTP/OpenAPI/A2A while being absent from MCP.
func extractNoMCPAnnotations(modInfo *ModuleInfo, file *ast.File) {
	for _, fn := range file.Funcs {
		if fn.GetAnnotation("nomcp") == nil {
			continue
		}
		for i := range modInfo.Exports {
			if modInfo.Exports[i].Name == fn.Name {
				modInfo.Exports[i].IsNoMCP = true
				break
			}
		}
	}
}

// extractMCPOptInAnnotations marks exported functions with @mcp as opted into
// the MCP tool surface even when their module is loaded as a dependency
// (M-SERVEAPI-ENTRY-SURFACE D3). Combining @mcp and @nomcp on the same export
// is a hard registration error.
func extractMCPOptInAnnotations(modInfo *ModuleInfo, file *ast.File) error {
	for _, fn := range file.Funcs {
		if fn.GetAnnotation("mcp") == nil {
			continue
		}
		for i := range modInfo.Exports {
			if modInfo.Exports[i].Name == fn.Name {
				if modInfo.Exports[i].IsNoMCP {
					return fmt.Errorf("%s.%s: @mcp and @nomcp cannot be combined on the same export", modInfo.Path, fn.Name)
				}
				modInfo.Exports[i].IsMCP = true
				break
			}
		}
	}
	return nil
}

// isValidJSONObjectOrArray checks if a string is a valid JSON object ({...}) or array ([...]).
// Only these compound types are unwrapped — bare strings, numbers, and booleans are NOT.
func isValidJSONObjectOrArray(s string) bool {
	s = strings.TrimSpace(s)
	if len(s) < 2 {
		return false
	}
	if s[0] != '{' && s[0] != '[' {
		return false
	}
	return json.Valid([]byte(s))
}

// findRouteByPath finds a custom route matching the given URL path.
// Used as a fallback in the catch-all handler for package module routes.
func (s *Server) findRouteByPath(urlPath string) *RouteEntry {
	s.mu.RLock()
	defer s.mu.RUnlock()

	for _, mod := range s.modules {
		for _, exp := range mod.Exports {
			if exp.RoutePath == urlPath && !s.connectOnlyHidden(exp) {
				return &RouteEntry{
					Method:       exp.RouteMethod,
					Path:         exp.RoutePath,
					Module:       mod.Path,
					Function:     exp.Name,
					IsRaw:        exp.IsRaw,
					IsNowrap:     exp.IsNowrap,
					ParamNames:   exp.ParamNames,
					ParamTypes:   exp.ParamTypes,
					ParamZeros:   exp.ParamZeros,
					ParamSchemas: exp.ParamSchemas,
				}
			}
		}
	}
	return nil
}

// getCustomRoutes returns all custom routes from loaded modules.
func (s *Server) getCustomRoutes() []RouteEntry {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var routes []RouteEntry
	for _, mod := range s.modules {
		for _, exp := range mod.Exports {
			if exp.RoutePath != "" && !s.connectOnlyHidden(exp) {
				routes = append(routes, RouteEntry{
					Method:       exp.RouteMethod,
					Path:         exp.RoutePath,
					Module:       mod.Path,
					Function:     exp.Name,
					IsRaw:        exp.IsRaw,
					IsNowrap:     exp.IsNowrap,
					ParamNames:   exp.ParamNames,
					ParamTypes:   exp.ParamTypes,
					ParamZeros:   exp.ParamZeros,
					ParamSchemas: exp.ParamSchemas,
					IsWS:         exp.IsWS,
					Effects:      exp.Effects,
					WSReq:        exp.WSReq,
					WSReqIssue:   exp.WSReqIssue,
				})
			}
		}
	}
	return routes
}

// registerCustomRoutes adds custom route handlers to the mux.
// Custom routes are registered BEFORE the catch-all /api/ handler.
// builtinPaths contains paths already registered by buildRoutes(); any @route
// annotation that collides with a built-in path is skipped with a warning
// (Go 1.22+ ServeMux panics on duplicate patterns).
func (s *Server) registerCustomRoutes(mux *http.ServeMux, builtinPaths map[string]bool) {
	routes := s.getCustomRoutes()
	registered := map[string]bool{} // track registered paths to avoid Go 1.22+ duplicate panics
	for _, route := range routes {
		if builtinPaths[route.Path] {
			log.Printf("  WARNING: @route %s %s collides with built-in route, skipping (use built-in handler instead)", route.Method, route.Path)
			continue
		}
		if registered[route.Path] {
			log.Printf("  WARNING: @route %s %s already registered, skipping duplicate from %s", route.Method, route.Path, route.Module)
			continue
		}
		r := route // capture for closure
		if r.IsWS {
			// No corsWrap (CORS does not govern WebSockets; the Origin check
			// in wsHandler does) and no header-only authMiddleware (a browser
			// cannot set headers on new WebSocket()).
			mux.HandleFunc(r.Path, s.wsHandler(r))
			registered[route.Path] = true
			log.Printf("  WebSocket route: %s -> %s/%s", r.Path, r.Module, r.Function)
			continue
		}
		handler := func(w http.ResponseWriter, req *http.Request) {
			// Enforce HTTP method
			if req.Method != r.Method && req.Method != "OPTIONS" {
				writeRouterError(w, http.StatusMethodNotAllowed,
					ErrCodeMethodNotAllowed,
					fmt.Sprintf("this endpoint only accepts %s requests", r.Method),
					fmt.Sprintf("Use %s instead of %s", r.Method, req.Method),
					nil)
				return
			}
			s.callFunction(w, req, r.Module, r.Function, callOpts{Raw: r.IsRaw, Nowrap: r.IsNowrap, ParamNames: r.ParamNames, ParamTypes: r.ParamTypes, ParamZeros: r.ParamZeros, ParamSchemas: r.ParamSchemas})
		}
		mux.HandleFunc(r.Path, s.corsWrap(s.authMiddleware(handler)))
		registered[route.Path] = true
		log.Printf("  Custom route: %s %s -> %s/%s", r.Method, r.Path, r.Module, r.Function)
	}
}

// buildHttpRequestRecord constructs a map representing an HttpRequest record
// from an http.Request and its already-read body. Used by @raw routes.
// Headers and query are JObject (Json ADT) so handlers can use std/json.get()
// for dynamic key access (e.g., hyphenated header names like "Stripe-Signature").
func buildHttpRequestRecord(r *http.Request, body []byte) map[string]interface{} {
	return map[string]interface{}{
		"body":    string(body),
		"headers": stringMapToJObject(r.Header),
		"method":  r.Method,
		"path":    r.URL.Path,
		"query":   stringMapToJObject(r.URL.Query()),
	}
}

// stringMapToJObject converts an http.Header or url.Values (map[string][]string)
// to a JObject TaggedValue: JObject(List[{key: string, value: JString(string)}]).
// Keys are emitted sorted so the handler sees the same object for the same
// request (Go map iteration order is random). http.Header keys arrive
// canonicalized, e.g. "Authorization", "X-Api-Key".
func stringMapToJObject(m map[string][]string) *eval.TaggedValue {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	kvPairs := make([]eval.Value, 0, len(m))
	for _, k := range keys {
		if v := m[k]; len(v) > 0 {
			kvPairs = append(kvPairs, &eval.RecordValue{
				Fields: map[string]eval.Value{
					"key": &eval.StringValue{Value: k},
					"value": &eval.TaggedValue{
						ModulePath: "std/json", TypeName: "Json", CtorName: "JString",
						Fields: []eval.Value{&eval.StringValue{Value: v[0]}},
					},
				},
			})
		}
	}
	return &eval.TaggedValue{
		ModulePath: "std/json", TypeName: "Json", CtorName: "JObject",
		Fields: []eval.Value{&eval.ListValue{Elements: kvPairs}},
	}
}
