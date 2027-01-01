package protocol

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

// ErrNotJSON is ToolCalls' error for a body that is not one JSON value. Every
// other ToolCalls error is about valid JSON.
var ErrNotJSON = errors.New("the body is not valid JSON")

// Limits on what ToolCalls reads. It runs before the token check, so anyone can
// make it work; no MCP client comes near these.
const (
	maxBatchMessages = 1000
	maxObjectFields  = 100 // of a message or its params; arguments are not counted
)

// ToolCall is one tools/call in a JSON-RPC body: the tool and the request id.
type ToolCall struct {
	Name string
	ID   json.RawMessage
}

// ToolCalls returns every tools/call in a JSON-RPC body, a single message or a
// batch, in order. A gate decides from this what the body will run, and a
// different parser then runs it, so a body that two parsers can read
// differently is an error and must be refused: encoding/json matches keys in
// any letter case and keeps the last of a repeated key, and others do not.
//
// A gate must not be the only check. The dispatcher refuses a gated tool that
// the gate did not admit, whatever was parsed here.
func ToolCalls(body []byte) ([]ToolCall, error) {
	trimmed := bytes.TrimSpace(body)
	if !json.Valid(trimmed) {
		return nil, ErrNotJSON
	}
	var msgs []json.RawMessage
	if trimmed[0] != '[' {
		msgs = []json.RawMessage{trimmed}
	} else if err := json.Unmarshal(trimmed, &msgs); err != nil {
		// msgs must be nil here: Unmarshal writes into the memory of elements
		// that are already there, which would be the body itself.
		return nil, ErrNotJSON
	}
	if len(msgs) > maxBatchMessages {
		return nil, fmt.Errorf("a batch may hold at most %d messages", maxBatchMessages)
	}
	var calls []ToolCall
	for _, raw := range msgs {
		msg, err := exactFields(raw, "jsonrpc", "id", "method", "params")
		if err != nil {
			return nil, err
		}
		if string(msg["method"]) == "" {
			continue // a response
		}
		method, err := stringField(msg, "method")
		if err != nil {
			return nil, err
		}
		if method != "tools/call" {
			continue
		}
		params, err := exactFields(msg["params"], "name", "arguments")
		if err != nil {
			return nil, fmt.Errorf("params: %w", err)
		}
		name, err := stringField(params, "name")
		if err != nil {
			return nil, fmt.Errorf("params: %w", err)
		}
		calls = append(calls, ToolCall{Name: name, ID: msg["id"]})
	}
	return calls, nil
}

// exactFields reads the named fields of a JSON object. It refuses a repeated
// one and one spelled in another letter case; other fields are ignored.
func exactFields(raw json.RawMessage, names ...string) (map[string]json.RawMessage, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return nil, errors.New("expected a JSON object")
	}
	out := map[string]json.RawMessage{}
	for n := 0; dec.More(); n++ {
		if n == maxObjectFields {
			return nil, fmt.Errorf("an object may hold at most %d fields", maxObjectFields)
		}
		tok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key, _ := tok.(string) // an object key is always a string
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil && !errors.Is(err, io.EOF) {
			return nil, err
		}
		for _, name := range names {
			if !strings.EqualFold(key, name) {
				continue
			}
			if key != name {
				return nil, fmt.Errorf("field %q must be spelled %q", key, name)
			}
			if _, repeated := out[name]; repeated {
				return nil, fmt.Errorf("field %q is repeated", name)
			}
			out[name] = value
		}
	}
	return out, nil
}

func stringField(fields map[string]json.RawMessage, name string) (string, error) {
	var s *string
	if err := json.Unmarshal(fields[name], &s); err != nil || s == nil {
		return "", fmt.Errorf("field %q must be a string", name)
	}
	return *s, nil
}
