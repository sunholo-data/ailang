package apiserver

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/sunholo-data/ailang/internal/eval"
)

// FunctionCallRequest is the JSON body for calling an AILANG function.
// Use "args" for positional arguments (array), or provide a flat JSON object
// which is passed as a single record argument.
type FunctionCallRequest struct {
	Args []interface{} `json:"args,omitempty"`
}

// FunctionCallResponse is the JSON response from a function call.
//
// For error responses, the flat `Error` field is preserved for backward
// compatibility, and new clients should prefer the structured `ErrorDetail`
// envelope which carries a stable error code and optional did-you-mean hints.
// The flat `Error` string always mirrors `ErrorDetail.Message` when both are set.
type FunctionCallResponse struct {
	Result      interface{}        `json:"result,omitempty"`
	Error       string             `json:"error,omitempty"`
	ErrorDetail *RouterErrorDetail `json:"error_detail,omitempty"`
	Module      string             `json:"module"`
	Func        string             `json:"func"`
	ElapsedMs   int64              `json:"elapsed_ms"`
}

// handleFunctionCall is the generic handler for calling any AILANG exported function.
// URL pattern: POST /api/{modulePath}/{functionName}
func (s *Server) handleFunctionCall(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" && r.Method != "GET" {
		writeRouterError(w, http.StatusMethodNotAllowed,
			ErrCodeMethodNotAllowed,
			"use GET with query params or POST with JSON body to call functions",
			"", nil)
		return
	}

	// Parse module path and function name from URL
	// /api/ecommerce/api/handlers/successResponse
	// → module: "ecommerce/api/handlers", func: "successResponse"
	path := strings.TrimPrefix(r.URL.Path, "/api/")
	path = strings.TrimSuffix(path, "/")

	if path == "" || strings.HasPrefix(path, "_") {
		writeRouterError(w, http.StatusNotFound, ErrCodeRouteNotFound, "not found", "", nil)
		return
	}

	// Split into module path and function name (last segment is function)
	lastSlash := strings.LastIndex(path, "/")
	if lastSlash < 0 {
		writeRouterError(w, http.StatusBadRequest,
			ErrCodeRouteNotFound,
			"invalid path: expected /api/{module}/{function}",
			"", nil)
		return
	}

	modulePath := path[:lastSlash]
	funcName := path[lastSlash+1:]

	// Validate module exists. s.modules is keyed by PhysicalPath; look
	// up by the URL-shaped RelPath projection instead.
	// M-SERVEAPI-ENTRY-SURFACE D2: auto-generated /api/{module}/{func} endpoints
	// project entry modules only (unless --include-imports is set). Dependency
	// modules' @route exports remain served by registerCustomRoutes / findRouteByPath.
	s.mu.RLock()
	modInfo, ok := s.findModuleByRelPath(modulePath)
	if ok && !s.includeImports && !modInfo.Entry {
		ok = false
	}
	s.mu.RUnlock()

	if !ok {
		// Fallback 1: check if the URL matches a custom @route from a package
		// module. Package modules use paths like "pkg/owner/repo/mod" which
		// don't match the URL-based module/function parsing above.
		if route := s.findRouteByPath(r.URL.Path); route != nil {
			if r.Method == route.Method || r.Method == "OPTIONS" {
				s.callFunction(w, r, route.Module, route.Function, callOpts{
					Raw:          route.IsRaw,
					Nowrap:       route.IsNowrap,
					ParamNames:   route.ParamNames,
					ParamTypes:   route.ParamTypes,
					ParamZeros:   route.ParamZeros,
					ParamSchemas: route.ParamSchemas,
				})
				return
			}
		}

		// 3-way discrimination for the 404 response:
		//
		//   Case A: server has @routes registered and none matched.
		//     → ROUTE_NOT_FOUND with did-you-mean suggestions. This is the
		//       common case for route-driven deployments (e.g. docparse).
		//
		//   Case C: server has zero @routes (legacy module/func-only server)
		//       AND the parsed modulePath doesn't resolve.
		//     → MODULE_NOT_LOADED. Preserves historical behavior for non-
		//       @route deployments that dispatch via /api/{module}/{func}.
		customRoutes := s.getCustomRoutes()
		if len(customRoutes) > 0 {
			suggestedFix, available := suggestRoutes(r.Method, r.URL.Path, customRoutes)
			msg := fmt.Sprintf("No route registered for %s %s", r.Method, r.URL.Path)
			writeRouterError(w, http.StatusNotFound, ErrCodeRouteNotFound, msg, suggestedFix, available)
			return
		}
		// Case C: legacy module/func dispatch on a no-@route server.
		writeRouterErrorWithDispatch(w, http.StatusNotFound,
			ErrCodeModuleNotLoaded,
			fmt.Sprintf("module %q not loaded", modulePath),
			"Ensure the module is reachable from an --entry file or passed via --load",
			modulePath, funcName)
		return
	}

	// Validate function exists in module and get param names
	var foundExport *ExportInfo
	for i := range modInfo.Exports {
		if modInfo.Exports[i].Name == funcName {
			foundExport = &modInfo.Exports[i]
			break
		}
	}
	if foundExport == nil {
		exports := make([]string, len(modInfo.Exports))
		for i, e := range modInfo.Exports {
			exports[i] = e.Name
		}
		writeRouterErrorWithDispatch(w, http.StatusNotFound,
			ErrCodeFunctionNotFound,
			fmt.Sprintf("function %q not found in module %q (available: %v)", funcName, modulePath, exports),
			"",
			modulePath, funcName)
		return
	}

	// Check if function is hidden from HTTP via @noexpose or --routes-only.
	// Intentionally use the same FUNCTION_NOT_FOUND code so @noexpose stays
	// indistinguishable from a genuinely missing function.
	if !s.isExposed(*foundExport) {
		writeRouterErrorWithDispatch(w, http.StatusNotFound,
			ErrCodeFunctionNotFound,
			fmt.Sprintf("function %q not found in module %q", funcName, modulePath),
			"",
			modulePath, funcName)
		return
	}

	// Delegate to shared function caller with param names for named binding.
	// The module path and function name handed on are the LOADED module's and
	// export's own, not the URL's: they are equal by the lookups above, but only
	// the loaded values are server-owned, so nothing a client typed reaches the
	// engine's module loader (CodeQL go/path-injection).
	s.callFunction(w, r, modInfo.Path, foundExport.Name, callOpts{ParamNames: foundExport.ParamNames, ParamTypes: foundExport.ParamTypes, ParamZeros: foundExport.ParamZeros, ParamSchemas: foundExport.ParamSchemas})
}

// camelToSnake converts a camelCase string to snake_case.
// e.g., "outputFormat" -> "output_format", "maxSize" -> "max_size"
func camelToSnake(s string) string {
	var result strings.Builder
	for i, r := range s {
		if r >= 'A' && r <= 'Z' {
			if i > 0 {
				result.WriteByte('_')
			}
			result.WriteRune(r + ('a' - 'A'))
		} else {
			result.WriteRune(r)
		}
	}
	return result.String()
}

// zeroValueForType returns the zero-value for a given AILANG type name.
// Used to pad missing named parameters so functions receive typed defaults
// instead of unit values that crash on type-specific operations.
func zeroValueForType(typeName string) interface{} {
	switch typeName {
	case "string":
		return ""
	case "int":
		return &eval.IntValue{Value: 0}
	case "float":
		return &eval.FloatValue{Value: 0}
	case "bool":
		return false
	case "array":
		return eval.NewArray(nil)
	case "list":
		return []interface{}{}
	case "record":
		return map[string]interface{}{}
	default:
		return nil // unknown types remain nil → unit (current behavior)
	}
}

// parseNamedArgs maps JSON object keys to function parameter names and returns
// positional args in parameter order. Returns nil if no parameters match.
//
// Matching rules:
//  1. Exact match: JSON key matches param name exactly
//  2. Snake-case match: JSON key matches camelToSnake(paramName)
//
// Unmatched JSON keys are silently ignored (forward-compatible).
// Missing parameters are padded with type-appropriate zero-values when
// paramTypes is available, enabling functions to validate inputs instead
// of crashing on unit values.
func parseNamedArgs(body map[string]interface{}, paramNames []string, paramTypes []string, paramZeros []any) []interface{} {
	if len(paramNames) == 0 {
		return nil
	}
	args := make([]interface{}, len(paramNames))
	matched := 0
	for i, name := range paramNames {
		// Try exact match first
		if val, ok := body[name]; ok {
			args[i] = val
			matched++
			continue
		}
		// Try snake_case version of camelCase param name
		snake := camelToSnake(name)
		if snake != name {
			if val, ok := body[snake]; ok {
				args[i] = val
				matched++
				continue
			}
		}
		// Pad missing param with type-appropriate zero-value
		if i < len(paramTypes) {
			args[i] = paramZero(paramTypes, paramZeros, i)
		}
	}
	if matched == 0 {
		return nil // no matches, caller should fall back
	}
	return args
}

// parseArgsWithNames tries named JSON parameter binding before falling back to parseArgs.
//
// Precedence:
//  1. {"args": [...]} — positional (existing behavior, with zero-value padding)
//  2. JSON object with keys matching paramNames — named binding
//  3. Any other JSON value — single argument (existing behavior)
//
// Implementation lives in parseArgsWithNamesEx (argresolve.go); this wrapper
// preserves the (args, error) signature for callers and tests that don't
// need argument-source provenance.
func parseArgsWithNames(body []byte, paramNames []string, paramTypes []string, paramZeros []any) ([]interface{}, error) {
	args, _, err := parseArgsWithNamesEx(body, paramNames, paramTypes, paramZeros)
	return args, err
}

// parseArgs extracts function arguments from the JSON body.
// Supports two formats:
//  1. {"args": [arg1, arg2, ...]} - positional arguments
//  2. Any other JSON value - passed as a single argument
//  3. Empty body - no arguments
func parseArgs(body []byte) ([]interface{}, error) {
	if len(body) == 0 {
		return nil, nil
	}

	// Try the structured {"args": [...]} format first
	var req FunctionCallRequest
	if err := json.Unmarshal(body, &req); err == nil && req.Args != nil {
		return req.Args, nil
	}

	// Otherwise, try to parse as a raw JSON value and pass as single arg
	var singleArg interface{}
	if err := json.Unmarshal(body, &singleArg); err != nil {
		return nil, fmt.Errorf("invalid JSON: %w", err)
	}

	return []interface{}{singleArg}, nil
}

// parseQueryArgs extracts function arguments from URL query parameters.
// Supports two conventions:
//  1. Positional: ?args=val1&args=val2 → ["val1", "val2"]
//  2. Named: ?name=Alice&age=30 → [{name: "Alice", age: 30}] (single record arg)
func parseQueryArgs(query url.Values) []interface{} {
	if len(query) == 0 {
		return nil
	}

	// Convention 1: positional via ?args=...&args=...
	if positional, ok := query["args"]; ok {
		result := make([]interface{}, len(positional))
		for i, a := range positional {
			result[i] = tryParseJSON(a)
		}
		return result
	}

	// Convention 2: named params → single record arg
	record := make(map[string]interface{})
	for key, values := range query {
		if len(values) == 1 {
			record[key] = tryParseJSON(values[0])
		} else {
			parsed := make([]interface{}, len(values))
			for i, v := range values {
				parsed[i] = tryParseJSON(v)
			}
			record[key] = parsed
		}
	}
	if len(record) > 0 {
		return []interface{}{record}
	}
	return nil
}

// tryParseJSON attempts to parse a string as a JSON value (number, bool, null).
// Falls back to returning the string as-is.
func tryParseJSON(s string) interface{} {
	// Only try numeric parsing if the string looks like a plain number.
	// Go's strconv.ParseFloat accepts underscores as digit separators
	// (e.g., "2026_04" → 202604.0), which silently corrupts string args
	// that happen to contain underscores between digits.
	if looksNumeric(s) {
		// Try integer
		if i, err := strconv.ParseInt(s, 10, 64); err == nil {
			return float64(i) // JSON numbers are float64
		}
		// Try float
		if f, err := strconv.ParseFloat(s, 64); err == nil {
			return f
		}
	}
	// Try bool
	if b, err := strconv.ParseBool(s); err == nil {
		return b
	}
	// Try JSON object/array
	if (strings.HasPrefix(s, "{") && strings.HasSuffix(s, "}")) ||
		(strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]")) {
		var v interface{}
		if err := json.Unmarshal([]byte(s), &v); err == nil {
			return v
		}
	}
	return s
}

// looksNumeric returns true if s looks like a plain JSON number
// (digits, optional leading minus, optional decimal point, optional exponent).
// Rejects strings with underscores, letters (other than e/E for exponent), etc.
func looksNumeric(s string) bool {
	if len(s) == 0 {
		return false
	}
	for i, c := range s {
		switch {
		case c >= '0' && c <= '9':
			continue
		case c == '-' && i == 0:
			continue
		case c == '+' && i > 0:
			continue
		case c == '.':
			continue
		case (c == 'e' || c == 'E') && i > 0:
			continue
		default:
			return false
		}
	}
	return true
}

// writeJSON writes a JSON response with the given status code.
