package pkg

import (
	_ "embed"
	"fmt"
	"strings"
	"sync"
)

// SPDX licence expressions (https://spdx.github.io/spdx-spec/, annex on licence
// expressions) over a fixed copy of the identifier list, so publisher and
// registry give one answer without fetching anything.

//go:embed spdx/identifiers.txt
var spdxIdentifiers string

// licenceNotStated is SPDX's value for "no statement is made".
const licenceNotStated = "NOASSERTION"

// maxLicenceExpression bounds what the recursive parser is given.
const maxLicenceExpression = 1000

// spdxNames maps the lower-case form of each identifier to its spelling:
// SPDX matches identifiers without regard to case.
var spdxNames = sync.OnceValue(func() (names struct{ licences, exceptions map[string]string }) {
	names.licences, names.exceptions = map[string]string{}, map[string]string{}
	into := names.licences
	for _, line := range strings.Split(spdxIdentifiers, "\n") {
		line = strings.TrimSpace(line)
		switch {
		case line == "" || strings.HasPrefix(line, "#") || line == "[licences]":
		case line == "[exceptions]":
			into = names.exceptions
		default:
			into[strings.ToLower(line)] = line
		}
	}
	return names
})

// LicenceExpression is a parsed SPDX expression: a leaf (ID set) or a pair
// joined by AND or OR.
type LicenceExpression struct {
	ID        string // canonical spelling, or LicenseRef-… as written
	OrLater   bool   // the "+" suffix
	Exception string // after WITH

	Op          string // "AND" or "OR"; empty for a leaf
	Left, Right *LicenceExpression
}

// ParseLicenceExpression parses an SPDX expression whose identifiers are all on
// the list. LicenseRef-… names are allowed: SPDX defines them for a licence that
// has no identifier.
func ParseLicenceExpression(text string) (*LicenceExpression, error) {
	if strings.TrimSpace(text) == "" {
		return nil, fmt.Errorf("empty SPDX expression")
	}
	if len(text) > maxLicenceExpression {
		return nil, fmt.Errorf("SPDX expression is longer than %d characters", maxLicenceExpression)
	}
	spaced := strings.NewReplacer("(", " ( ", ")", " ) ").Replace(text)
	p := &licenceParser{tokens: strings.Fields(spaced)}
	expr, err := p.or()
	if err == nil && p.peek() != "" {
		err = fmt.Errorf("unexpected %q in SPDX expression", p.peek())
	}
	if err != nil {
		return nil, err
	}
	return expr, nil
}

type licenceParser struct {
	tokens []string
	pos    int
}

func (p *licenceParser) peek() string {
	if p.pos < len(p.tokens) {
		return p.tokens[p.pos]
	}
	return ""
}

// operator consumes op, which SPDX allows in all upper or all lower case.
func (p *licenceParser) operator(op string) bool {
	if t := p.peek(); t == op || t == strings.ToLower(op) {
		p.pos++
		return true
	}
	return false
}

func (p *licenceParser) or() (*LicenceExpression, error) { return p.joined("OR", p.and) }

func (p *licenceParser) and() (*LicenceExpression, error) { return p.joined("AND", p.leaf) }

func (p *licenceParser) joined(op string, next func() (*LicenceExpression, error)) (*LicenceExpression, error) {
	left, err := next()
	for err == nil && p.operator(op) {
		var right *LicenceExpression
		if right, err = next(); err == nil {
			left = &LicenceExpression{Op: op, Left: left, Right: right}
		}
	}
	return left, err
}

func (p *licenceParser) leaf() (*LicenceExpression, error) {
	token := p.peek()
	p.pos++
	if token == "(" {
		expr, err := p.or()
		if err != nil {
			return nil, err
		}
		if p.peek() != ")" {
			return nil, fmt.Errorf("missing ) in SPDX expression")
		}
		p.pos++
		return expr, nil
	}
	if token == "" || token == ")" || oneOf(strings.ToUpper(token), []string{"AND", "OR", "WITH"}) {
		return nil, fmt.Errorf("a licence identifier is missing in SPDX expression")
	}
	leaf := &LicenceExpression{ID: token}
	if !isLicenceRef(token) {
		id := token
		canonical, known := spdxNames().licences[strings.ToLower(id)]
		if !known {
			id = strings.TrimSuffix(token, "+")
			canonical, known = spdxNames().licences[strings.ToLower(id)]
			leaf.OrLater = known
		}
		if !known {
			return nil, fmt.Errorf("%q is not an SPDX licence identifier", token)
		}
		leaf.ID = canonical
	}
	if p.operator("WITH") {
		exception, known := spdxNames().exceptions[strings.ToLower(p.peek())]
		if !known {
			return nil, fmt.Errorf("%q is not an SPDX licence exception", p.peek())
		}
		p.pos++
		leaf.Exception = exception
	}
	return leaf, nil
}

// isLicenceRef reports whether id is [DocumentRef-x:]LicenseRef-y.
func isLicenceRef(id string) bool {
	if doc, ref, found := strings.Cut(id, ":"); found {
		if !hasSPDXRef(doc, "DocumentRef-") {
			return false
		}
		id = ref
	}
	return hasSPDXRef(id, "LicenseRef-")
}

func hasSPDXRef(s, prefix string) bool {
	name, found := strings.CutPrefix(s, prefix)
	return found && name != "" && strings.IndexFunc(name, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '.')
	}) < 0
}

// String renders the expression, with parentheses around nested pairs.
func (e *LicenceExpression) String() string {
	if e == nil {
		return ""
	}
	if e.Op != "" {
		side := func(s *LicenceExpression) string {
			if s.Op != "" && s.Op != e.Op {
				return "(" + s.String() + ")"
			}
			return s.String()
		}
		return side(e.Left) + " " + e.Op + " " + side(e.Right)
	}
	text := e.ID
	if e.OrLater {
		text += "+"
	}
	if e.Exception != "" {
		text += " WITH " + e.Exception
	}
	return text
}
