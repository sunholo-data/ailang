package apiserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/httpjson"
	"github.com/sunholo-data/ailang/serveapi/protocol"
)

// _auth on HTTP routes.
//
// callFunction is the one place every HTTP call to an export passes through:
// its @route path, the automatic /api/{module}/{function} address, and the
// package-route fallback. The check lives there and keys on the declared
// parameter, so it belongs to the export and not to a path.

// authParamIndex is the position of _auth in names, or -1.
func authParamIndex(names []string) int {
	for i, n := range names {
		if n == authParam {
			return i
		}
	}
	return -1
}

// admitRoute verifies the caller's Bearer token with the service's
// @mcp_token_verifier before anything else of the request is read. It returns
// the _auth value, or false after writing the refusal: 401 for a missing or
// rejected token, 503 when the verifier fails, times out or is saturated.
func (s *Server) admitRoute(w http.ResponseWriter, r *http.Request) (map[string]any, bool) {
	s.routeGateOnce.Do(func() {
		s.routeGate = protocol.NewIdentityGate(s.verifyRouteToken, nil, 0, 0)
	})
	id, ok := s.routeGate.AdmitCallIdentity(w, r, nil)
	if !ok {
		return nil, false
	}
	if id == nil || id.Subject == "" { // the gate promises this; never bind an empty identity
		httpjson.Write(w, http.StatusServiceUnavailable, FunctionCallResponse{Error: "no verified identity for this call"})
		return nil, false
	}
	return identityValue(id), true
}

// verifyRouteToken resolves the verifier on each call, so a server that has
// lost it refuses (503) instead of using an old one.
func (s *Server) verifyRouteToken(ctx context.Context, token string) (*protocol.Identity, error) {
	v, err := resolveTokenVerifier(s.modulesByPath())
	if err != nil {
		return nil, err
	}
	return s.callIdentityVerifier(ctx, v, token)
}

// modulesByPath is GetModules keyed by the path the engine is called with.
func (s *Server) modulesByPath() map[string]*ModuleInfo {
	out := map[string]*ModuleInfo{}
	for _, info := range s.GetModules() {
		if info != nil {
			out[info.Path] = info
		}
	}
	return out
}

// clientAuthIssue says how the request tries to supply _auth itself ("" = it
// does not). bindRouteIdentity overwrites the slot in any case; refusing tells
// the caller that the value has no effect, and shows a forgery attempt as one.
// r.MultipartForm must already be parsed for a multipart request.
func clientAuthIssue(r *http.Request, body []byte, slot int) string {
	const refused = "_auth comes from the verified token and cannot be sent by the client"
	positional := fmt.Sprintf("%s: pass arguments by name, or at most %d in args", refused, slot)
	query := r.URL.Query()
	if query.Has(authParam) || r.PathValue(authParam) != "" {
		return refused
	}
	if len(query["args"]) > slot {
		return positional
	}
	if f := r.MultipartForm; f != nil {
		if _, ok := f.Value[authParam]; ok {
			return refused
		}
		if _, ok := f.File[authParam]; ok {
			return refused
		}
	}
	if len(body) == 0 {
		return ""
	}
	var named map[string]json.RawMessage
	if json.Unmarshal(body, &named) == nil {
		if _, ok := named[authParam]; ok {
			return refused
		}
	}
	var call FunctionCallRequest
	if json.Unmarshal(body, &call) == nil && len(call.Args) > slot {
		return positional
	}
	return ""
}

// bindRouteIdentity puts the verified identity in the _auth slot, whatever the
// argument parser left there. Arguments the request did not supply get their
// declared zero value, as for any other route.
func bindRouteIdentity(opt callOpts, args []any, slot int, identity map[string]any) []any {
	for i := len(args); i < len(opt.ParamNames); i++ {
		args = append(args, paramZero(opt.ParamTypes, opt.ParamZeros, i))
	}
	args[slot] = identity
	return args
}

// refuseRoute writes a 400 or 503 in the response envelope routes use.
func refuseRoute(w http.ResponseWriter, status int, modulePath, funcName, msg string) {
	httpjson.Write(w, status, FunctionCallResponse{Module: modulePath, Func: funcName, Error: msg})
}

// restartIssue is why a module must not be called until a restart ("" = it
// may be). See reloadAccessIssue.
func (s *Server) restartIssue(modulePath string) string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if info, ok := s.findModuleByRelPath(modulePath); ok {
		return info.restartIssue
	}
	return ""
}

// reloadAccessIssue refuses a hot reload that changes who may call an export.
// Registered metadata is not recomputed on reload, so a function that gained
// _auth would still be called as if it had none, and its identity would be
// read from the request. Such a module is out of service until a restart.
func (s *Server) reloadAccessIssue(path string, file *ast.File) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	info, ok := s.modules[path]
	if !ok || file == nil || info.File == nil {
		return nil
	}
	info.restartIssue = ""
	for _, fn := range file.Funcs {
		if fn == nil || !fn.IsExport {
			continue
		}
		for _, old := range info.File.Funcs {
			if old != nil && old.IsExport && old.Name == fn.Name && callerRule(old) != callerRule(fn) {
				info.restartIssue = fmt.Sprintf("%s.%s changed who may call it; restart the server", info.Path, fn.Name)
				return errors.New(info.restartIssue)
			}
		}
	}
	return nil
}

// callerRule is the part of a function's declaration that decides who may call
// it: where _auth is, and its @access.
func callerRule(fn *ast.FuncDecl) string {
	slot := -1
	for i, p := range fn.Params {
		if p.Name == authParam {
			slot = i
		}
	}
	access := ""
	if ann := fn.GetAnnotation(accessAnnotation); ann != nil {
		access = fmt.Sprint(stringLitArgs(ann))
	}
	return fmt.Sprintf("%d %s", slot, access)
}
