package iface

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"

	"github.com/sunholo-data/ailang/internal/types"
)

// ifcTypeDeclJSON is the cached form of one IFCTypeDecl.
type ifcTypeDeclJSON struct {
	Params []string          `json:"params,omitempty"`
	Body   json.RawMessage   `json:"body,omitempty"`
	Ctors  []ifcTypeCtorJSON `json:"ctors,omitempty"`
}

type ifcTypeCtorJSON struct {
	Name   string            `json:"name"`
	Fields []json.RawMessage `json:"fields,omitempty"`
}

// MarshalIFCTypes encodes an interface's IFCTypes for the compile cache (nil
// when it has none, so an unlabelled module's cache entry is unchanged).
func MarshalIFCTypes(decls map[string]*IFCTypeDecl) (json.RawMessage, error) {
	if len(decls) == 0 {
		return nil, nil
	}
	out := make(map[string]*ifcTypeDeclJSON, len(decls))
	for _, name := range sortedKeys(decls) {
		d := decls[name]
		if d == nil {
			continue
		}
		j := &ifcTypeDeclJSON{Params: d.Params}
		if d.Body != nil {
			raw, err := json.Marshal(d.Body)
			if err != nil {
				return nil, fmt.Errorf("marshal IFC type %s: %w", name, err)
			}
			j.Body = raw
		}
		for _, c := range d.Ctors {
			cj := ifcTypeCtorJSON{Name: c.Name}
			for _, f := range c.Fields {
				raw, err := json.Marshal(f)
				if err != nil {
					return nil, fmt.Errorf("marshal IFC type %s.%s: %w", name, c.Name, err)
				}
				cj.Fields = append(cj.Fields, raw)
			}
			j.Ctors = append(j.Ctors, cj)
		}
		out[name] = j
	}
	return json.Marshal(out)
}

// UnmarshalIFCTypes decodes MarshalIFCTypes' output (nil for none).
func UnmarshalIFCTypes(raw json.RawMessage) (map[string]*IFCTypeDecl, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var in map[string]*ifcTypeDeclJSON
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, fmt.Errorf("unmarshal IFC types: %w", err)
	}
	out := make(map[string]*IFCTypeDecl, len(in))
	for name, j := range in {
		if j == nil {
			return nil, fmt.Errorf("unmarshal IFC types: %s is empty", name)
		}
		d := &IFCTypeDecl{Params: j.Params}
		if len(j.Body) > 0 {
			t, err := types.UnmarshalType(j.Body)
			if err != nil {
				return nil, fmt.Errorf("unmarshal IFC type %s: %w", name, err)
			}
			d.Body = t
		}
		for _, cj := range j.Ctors {
			c := IFCTypeCtor{Name: cj.Name}
			for _, raw := range cj.Fields {
				t, err := types.UnmarshalType(raw)
				if err != nil {
					return nil, fmt.Errorf("unmarshal IFC type %s.%s: %w", name, cj.Name, err)
				}
				c.Fields = append(c.Fields, t)
			}
			d.Ctors = append(d.Ctors, c)
		}
		out[name] = d
	}
	return out, nil
}

// IFCTypesDigest hashes an interface's IFCTypes (labels rendered in place),
// "" when it has none. The interface digest leaves them out; the compile
// cache's dependency key adds this, so changing a label on a library type
// recompiles its importers.
func IFCTypesDigest(ifc *Iface) string {
	if ifc == nil || len(ifc.IFCTypes) == 0 {
		return ""
	}
	h := sha256.New()
	for _, name := range sortedKeys(ifc.IFCTypes) {
		d := ifc.IFCTypes[name]
		if d == nil {
			continue
		}
		// String(), not %v: fmt renders a type bounded (type_format.go).
		fmt.Fprintf(h, "%s%q=", name, d.Params)
		if d.Body != nil {
			fmt.Fprint(h, d.Body.String())
		}
		for _, c := range d.Ctors {
			fmt.Fprintf(h, "|%s(", c.Name)
			for _, f := range c.Fields {
				fmt.Fprintf(h, "%s;", f.String())
			}
			fmt.Fprint(h, ")")
		}
		fmt.Fprintln(h)
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}
