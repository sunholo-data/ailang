// Package protocol defines the stdlib-only contracts and wire helpers shared by
// AILANG protocol hosts. The dependency guarantee is enforced by
// `make check-protocol-closure`.
package protocol

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
)

// Compiled on first use, as strutil.LazyRegexp does; this package imports the
// standard library only.
var mcpToolNameRegex = sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`) })

type ToolDescriptor struct {
	Name         string
	Title        string // MCP `title`: human-readable display name ("" = omitted)
	Description  string
	InputSchema  json.RawMessage
	OutputSchema json.RawMessage
	Tags         []string
	Examples     []string
	Annotations  *ToolAnnotations // MCP behaviour hints (nil = omitted); see ResolveToolHints
	// Auth is the tool's auth scheme: "" / ToolAuthNoAuth (open) or
	// ToolAuthOAuth2 (a tools/call needs a Bearer token the BearerGate admits).
	Auth string
}

type AuthorizedSurface struct {
	tools  []ToolDescriptor
	byName map[string]int
}

func CallerSurface(descriptors []ToolDescriptor) (*AuthorizedSurface, error) {
	tools := make([]ToolDescriptor, len(descriptors))
	for i, descriptor := range descriptors {
		tool := cloneToolDescriptor(descriptor)
		if err := validateToolDescriptor(tool); err != nil {
			return nil, fmt.Errorf("tool descriptor %d: %w", i, err)
		}
		tools[i] = tool
	}
	sort.Slice(tools, func(i, j int) bool { return tools[i].Name < tools[j].Name })
	byName := make(map[string]int, len(tools))
	for i, tool := range tools {
		if _, exists := byName[tool.Name]; exists {
			return nil, fmt.Errorf("duplicate tool name %q", tool.Name)
		}
		byName[tool.Name] = i
	}
	return &AuthorizedSurface{tools: tools, byName: byName}, nil
}

func validateToolDescriptor(tool ToolDescriptor) error {
	if err := ValidateMCPName(tool.Name); err != nil {
		return err
	}
	switch tool.Auth {
	case ToolAuthNone, ToolAuthNoAuth, ToolAuthOAuth2:
	default:
		return fmt.Errorf("tool %q: unknown auth scheme %q", tool.Name, tool.Auth)
	}
	if tool.InputSchema == nil {
		return fmt.Errorf("tool %q: input schema is required", tool.Name)
	}
	var input map[string]any
	if err := json.Unmarshal(tool.InputSchema, &input); err != nil {
		return fmt.Errorf("tool %q: invalid input schema: %w", tool.Name, err)
	}
	if input == nil || input["type"] != "object" {
		return fmt.Errorf("tool %q: input schema must have type object", tool.Name)
	}
	if err := validateHeaderAnnotations(input); err != nil {
		return fmt.Errorf("tool %q: invalid parameter header annotations: %w", tool.Name, err)
	}
	if tool.OutputSchema != nil {
		var output any
		if err := json.Unmarshal(tool.OutputSchema, &output); err != nil {
			return fmt.Errorf("tool %q: invalid output schema: %w", tool.Name, err)
		}
	}
	return nil
}

func validateHeaderAnnotations(schema map[string]any) error {
	seen := make(map[string]bool)
	var walk func(map[string]any, string) error
	walk = func(node map[string]any, prefix string) error {
		properties, _ := node["properties"].(map[string]any)
		for name, value := range properties {
			property, _ := value.(map[string]any)
			path := name
			if prefix != "" {
				path = prefix + "." + name
			}
			if annotation, ok := property["x-mcp-header"]; ok {
				typeName, _ := property["type"].(string)
				if typeName != "string" && typeName != "integer" && typeName != "boolean" {
					return fmt.Errorf("property %q: x-mcp-header requires a primitive type", path)
				}
				header, ok := annotation.(string)
				if !ok || header == "" || !validHTTPFieldName(header) {
					return fmt.Errorf("property %q: invalid x-mcp-header value", path)
				}
				key := strings.ToLower(header)
				if seen[key] {
					return fmt.Errorf("property %q: duplicate x-mcp-header value %q", path, header)
				}
				seen[key] = true
			}
			if err := walk(property, path); err != nil {
				return err
			}
		}
		return nil
	}
	return walk(schema, "")
}

func validHTTPFieldName(name string) bool {
	for _, c := range name {
		if !((c >= '0' && c <= '9') || (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || strings.ContainsRune("!#$%&'*+-.^_`|~", c)) {
			return false
		}
	}
	return name != ""
}

func cloneToolDescriptor(tool ToolDescriptor) ToolDescriptor {
	tool.InputSchema = append(json.RawMessage(nil), tool.InputSchema...)
	tool.OutputSchema = append(json.RawMessage(nil), tool.OutputSchema...)
	tool.Tags = append([]string(nil), tool.Tags...)
	tool.Examples = append([]string(nil), tool.Examples...)
	if tool.Annotations != nil {
		a := *tool.Annotations
		if a.DestructiveHint != nil {
			a.DestructiveHint = boolPtr(*a.DestructiveHint)
		}
		if a.OpenWorldHint != nil {
			a.OpenWorldHint = boolPtr(*a.OpenWorldHint)
		}
		tool.Annotations = &a
	}
	return tool
}

func (s *AuthorizedSurface) Lookup(name string) (ToolDescriptor, bool) {
	i, ok := s.byName[name]
	if !ok {
		return ToolDescriptor{}, false
	}
	return cloneToolDescriptor(s.tools[i]), true
}
func (s *AuthorizedSurface) All() []ToolDescriptor {
	result := make([]ToolDescriptor, len(s.tools))
	for i, tool := range s.tools {
		result[i] = cloneToolDescriptor(tool)
	}
	return result
}

func ValidateMCPName(name string) error {
	if !mcpToolNameRegex().MatchString(name) {
		return fmt.Errorf("MCP tool name %q is invalid: must match %s", name, mcpToolNameRegex().String())
	}
	return nil
}
