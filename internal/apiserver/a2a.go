package apiserver

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/sunholo-data/ailang/internal/httpjson"
	"github.com/sunholo-data/ailang/pkg/embed"
	"github.com/sunholo-data/ailang/serveapi/protocol"
)

// handleA2AAgentCard serves the A2A Agent Card at /.well-known/agent.json.
func (s *Server) handleA2AAgentCard(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" {
		httpjson.Write(w, http.StatusMethodNotAllowed, map[string]string{"error": "GET only"})
		return
	}

	card := s.buildAgentCard(r)
	s.addA2ASecurity(r.Context(), card)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(card)
}

// buildAgentCard creates an A2A Agent Card from loaded modules.
func (s *Server) buildAgentCard(r *http.Request) map[string]any {
	s.mu.RLock()
	defer s.mu.RUnlock()

	// Build skills list from loaded modules.
	var skills []map[string]any

	// Iterate over RelPath projections (info.Path), not the PhysicalPath
	// keys, so the A2A skill IDs match the public URL shape.
	modByRel := make(map[string]*ModuleInfo, len(s.modules))
	modPaths := make([]string, 0, len(s.modules))
	for _, info := range s.modules {
		if info == nil {
			continue
		}
		modByRel[info.Path] = info
		modPaths = append(modPaths, info.Path)
	}
	sort.Strings(modPaths)

	for _, modPath := range modPaths {
		modInfo := modByRel[modPath]
		for _, export := range modInfo.Exports {
			if export.Arity < 0 {
				continue
			}
			if !s.isExposed(export) {
				continue
			}

			skillID := modPath + "." + export.Name
			skillID = strings.ReplaceAll(skillID, "/", ".")

			desc := export.Type
			if export.Pure {
				desc += " [pure]"
			}

			tags := []string{modPath}
			if export.Pure {
				tags = append(tags, "pure")
			}

			skills = append(skills, map[string]any{
				"id":          skillID,
				"name":        export.Name,
				"description": desc,
				"tags":        tags,
				"examples":    []string{},
			})
		}
	}

	// The JSON-RPC endpoint as the caller reached the server: behind a TLS
	// proxy (Cloud Run) X-Forwarded-Proto says https, so the card never
	// advertises http (Aitana F22).
	base := protocol.PublicBaseURL(r)
	card := map[string]any{
		"protocolVersion":    a2aProtocolVersion,
		"name":               "AILANG Function Server",
		"description":        "AILANG module exports as callable functions via A2A protocol",
		"url":                base + "/a2a/",
		"preferredTransport": "JSONRPC",
		"version":            s.serverIdentity().Version,
		"capabilities": map[string]any{
			"streaming":              false,
			"pushNotifications":      false,
			"stateTransitionHistory": false,
		},
		"defaultInputModes":  []string{"application/json"},
		"defaultOutputModes": []string{"application/json"},
		"skills":             skills,
	}
	// A message handler makes this an agent: one skill (the handler), text in
	// and out, streamed.
	if h := s.a2aHandlerFn; h != nil {
		id := s.serverIdentity()
		card["name"] = id.Name
		if id.Title != "" {
			card["name"] = id.Title
		}
		card["description"] = s.a2aSkill(h)["description"]
		card["capabilities"].(map[string]any)["streaming"] = true
		card["defaultInputModes"] = []string{"text/plain"}
		card["defaultOutputModes"] = []string{"text/plain"}
		card["skills"] = []map[string]any{s.a2aSkill(h)}
	}
	if icon := s.serverIdentity().Icon; icon != "" {
		if strings.HasPrefix(icon, "/") {
			icon = base + icon
		}
		card["iconUrl"] = icon
	}
	return card
}

// handleA2ATask handles JSON-RPC 2.0 requests at /a2a/, one log line each.
func (s *Server) handleA2ATask(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		httpjson.Write(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST only"})
		return
	}
	t0 := time.Now()
	method, out := s.dispatchA2A(w, r)
	logA2ARequest(method, out, time.Since(t0))
}

// dispatchA2A runs one JSON-RPC request and says what came of it.
func (s *Server) dispatchA2A(w http.ResponseWriter, r *http.Request) (string, a2aOutcome) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		a2aError(w, nil, -32700, "failed to read request body")
		return "", a2aOutcome{result: "bad_request"}
	}

	var req a2aRequest
	if err := json.Unmarshal(body, &req); err != nil {
		a2aError(w, nil, -32700, "invalid JSON: "+err.Error())
		return "", a2aOutcome{result: "bad_request"}
	}

	if req.JSONRPC != "2.0" {
		a2aError(w, req.ID, -32600, "expected jsonrpc: \"2.0\"")
		return req.Method, a2aOutcome{result: "bad_request"}
	}

	switch req.Method {
	case "tasks/send":
		s.handleA2ATaskSend(w, &req)
		return req.Method, a2aOutcome{result: "answered"}
	case "message/send":
		return req.Method, s.handleA2AMessageSend(w, r, &req)
	case "message/stream":
		return req.Method, s.handleA2AMessageStream(w, r, &req)
	case "tasks/get":
		return req.Method, s.handleA2ATasksGet(w, &req)
	default:
		a2aError(w, req.ID, -32601, "method not found: "+req.Method)
		return req.Method, a2aOutcome{result: "unknown_method"}
	}
}

// handleA2ATaskSend handles tasks/send - executes an AILANG function.
func (s *Server) handleA2ATaskSend(w http.ResponseWriter, req *a2aRequest) {
	var params a2aTaskSendParams
	if err := json.Unmarshal(req.Params, &params); err != nil {
		a2aError(w, req.ID, -32602, "invalid params: "+err.Error())
		return
	}

	// Determine which function to call from metadata.skill_id or message text.
	skillID := ""
	if params.Metadata != nil {
		if sid, ok := params.Metadata["skill_id"].(string); ok {
			skillID = sid
		}
	}

	if skillID == "" {
		a2aError(w, req.ID, -32602, "missing metadata.skill_id (format: module.path.function)")
		return
	}

	// Parse skill_id into module path and function name.
	// e.g., "api.math.add" → module="api/math", func="add"
	parts := strings.Split(skillID, ".")
	if len(parts) < 2 {
		a2aError(w, req.ID, -32602, "invalid skill_id format: expected module.function")
		return
	}

	funcName := parts[len(parts)-1]
	modulePath := strings.Join(parts[:len(parts)-1], "/")

	// Verify module and function exist.
	s.mu.RLock()
	modInfo, ok := s.findModuleByRelPath(modulePath)
	s.mu.RUnlock()
	if !ok {
		a2aError(w, req.ID, -32602, fmt.Sprintf("module %q not loaded", modulePath))
		return
	}

	var found bool
	var target ExportInfo
	for _, e := range modInfo.Exports {
		if e.Name == funcName {
			found = s.isExposed(e)
			target = e
			break
		}
	}
	if !found {
		a2aError(w, req.ID, -32602, fmt.Sprintf("function %q not found in module %q", funcName, modulePath))
		return
	}

	// Extract arguments from message parts.
	// Supports: data parts with {"args": [...]}, or text parts with JSON content.
	var args []any
	if params.Message.Parts != nil {
		for _, part := range params.Message.Parts {
			if args != nil {
				break // already found args
			}
			if part.Type == "data" && part.Data != nil {
				if argsSlice, ok := part.Data["args"].([]any); ok {
					args = argsSlice
				}
			} else if part.Type == "text" && part.Text != "" {
				// Try parsing text as JSON args (e.g., {"args": [1, 2]} or [1, 2]).
				var textArgs struct {
					Args []any `json:"args"`
				}
				if err := json.Unmarshal([]byte(part.Text), &textArgs); err == nil && textArgs.Args != nil {
					args = textArgs.Args
				} else {
					// Try as raw JSON array.
					var rawArgs []any
					if err := json.Unmarshal([]byte(part.Text), &rawArgs); err == nil {
						args = rawArgs
					}
				}
			}
		}
	}

	args, bindErr := bindCallArgs(target, args)
	if bindErr != nil {
		a2aError(w, req.ID, -32602, fmt.Sprintf("invalid arguments: %v", bindErr))
		return
	}
	// Call with already typed values.
	result, callErr := s.engine.Call(modulePath, funcName, args...)

	taskID := params.ID
	if taskID == "" {
		taskID = fmt.Sprintf("task-%d", time.Now().UnixNano())
	}

	if callErr != nil && !isCleanExit(callErr) {
		log.Printf("[A2A] %s/%s failed: %v", modulePath, funcName, callErr)
		a2aResult(w, req.ID, map[string]any{
			"id":     taskID,
			"status": map[string]any{"state": "failed", "message": s.failureText(callErr)},
		})
		return
	}

	var goResult any
	if callErr == nil {
		var err error
		goResult, err = embed.ToGo(result)
		if err != nil {
			err = fmt.Errorf("result conversion: %w", err)
			log.Printf("[A2A] %s/%s failed: %v", modulePath, funcName, err)
			a2aResult(w, req.ID, map[string]any{
				"id":     taskID,
				"status": map[string]any{"state": "failed", "message": s.failureText(err)},
			})
			return
		}
	}

	resultJSON, _ := json.Marshal(goResult)
	a2aResult(w, req.ID, map[string]any{
		"id":     taskID,
		"status": map[string]any{"state": "completed"},
		"artifacts": []map[string]any{
			{
				"parts": []map[string]any{
					{"type": "data", "data": map[string]any{"result": goResult}},
					{"type": "text", "text": string(resultJSON)},
				},
			},
		},
	})
}
