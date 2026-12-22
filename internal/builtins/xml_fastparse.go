package builtins

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/sunholo-data/ailang/internal/eval"
)

// fastParseXml parses well-formed XML directly from input without going through
// encoding/xml.Decoder's per-token heap allocations.
//
// It returns (result, true) when it completed the parse (including depth-limit
// and node-limit errors, and empty documents), or (nil, false) when it encounters
// syntax errors, <!DOCTYPE>, unknown named entities, or duplicate namespace
// prefixes mapping to the same URI, in which case the caller falls back to
// encoding/xml.Decoder for identical error messages and edge-case semantics.
func fastParseXml(input string, limited bool, maxNodes int) (eval.Value, bool) {
	if len(input) == 0 {
		return xmlMakeErr("XML parse error: empty document"), true
	}

	arena := newXmlParseArena()
	defer arena.release()

	sc := arena.scratch
	p := xmlFastParser{
		s:        input,
		n:        len(input),
		arena:    arena,
		sc:       sc,
		limited:  limited,
		maxNodes: maxNodes,
	}

	children, limitErr, ok := p.parseTree()
	if !ok {
		return nil, false
	}
	if limitErr != nil {
		return xmlMakeErr(fmt.Sprintf("XML parse error: %v", limitErr)), true
	}
	if len(children) == 0 {
		return xmlMakeErr("XML parse error: empty document"), true
	}
	if len(children) == 1 {
		return xmlMakeOk(children[0]), true
	}
	return xmlMakeOk(arena.makeElement("", nil, children)), true
}

type xmlFastOpen struct {
	tag      string
	attrBase int
	base     int
	preserve bool
}

type xmlFastParser struct {
	s         string
	n         int
	pos       int
	arena     *xmlParseArena
	sc        *xmlScratch
	limited   bool
	maxNodes  int
	nodeCount int
}

func (p *xmlFastParser) parseTree() ([]eval.Value, error, bool) {
	var stack [32]xmlFastOpen
	frames := stack[:0]
	preserve := false
	sc := p.sc

	for p.pos < p.n {
		if p.s[p.pos] != '<' {
			textStart := p.pos
			hasSpecial := false
			for p.pos < p.n {
				c := p.s[p.pos]
				if c == '<' {
					break
				}
				if c == '&' || c == '\r' {
					hasSpecial = true
				}
				p.pos++
			}
			raw := p.s[textStart:p.pos]
			var text string
			if !hasSpecial {
				if !preserve && isAllWhitespaceString(raw) {
					continue
				}
				text = raw
			} else {
				var ok bool
				text, ok = p.unescape(raw)
				if !ok {
					return nil, nil, false
				}
				if !preserve && isAllWhitespaceString(text) {
					continue
				}
			}
			if p.limited {
				p.nodeCount++
				if p.nodeCount > p.maxNodes {
					return nil, fmt.Errorf("node limit exceeded: %d nodes (max %d)", p.nodeCount, p.maxNodes), true
				}
			}
			tn, th := p.arena.makeTextHashed(text)
			sc.childStack = append(sc.childStack, tn)
			sc.childHashStack = append(sc.childHashStack, th)
			continue
		}

		if p.pos+1 >= p.n {
			return nil, nil, false
		}
		next := p.s[p.pos+1]
		switch next {
		case '/':
			if len(frames) == 0 {
				return nil, nil, false
			}
			p.pos += 2
			nameStart := p.pos
			for p.pos < p.n && isXmlNameChar(p.s[p.pos]) {
				p.pos++
			}
			if p.pos == nameStart {
				return nil, nil, false
			}
			endName := p.s[nameStart:p.pos]
			p.skipWS()
			if p.pos >= p.n || p.s[p.pos] != '>' {
				return nil, nil, false
			}
			p.pos++

			top := frames[len(frames)-1]
			if endName != top.tag {
				return nil, nil, false
			}
			frames = frames[:len(frames)-1]
			elem, eh := p.arena.makeElementFromScratch(
				top.tag,
				sc.attrStack[top.attrBase:],
				sc.attrHashStack[top.attrBase:],
				sc.childStack[top.base:],
				sc.childHashStack[top.base:],
			)
			sc.attrStack = sc.attrStack[:top.attrBase]
			sc.attrHashStack = sc.attrHashStack[:top.attrBase]
			sc.childStack = sc.childStack[:top.base]
			sc.childHashStack = sc.childHashStack[:top.base]
			sc.childStack = append(sc.childStack, elem)
			sc.childHashStack = append(sc.childHashStack, eh)
			if len(frames) == 0 {
				preserve = false
			} else {
				preserve = frames[len(frames)-1].preserve
			}

		case '!':
			if limitErr, ok := p.parseBangChecked(preserve); !ok {
				return nil, nil, false
			} else if limitErr != nil {
				return nil, limitErr, true
			}

		case '?':
			if !p.skipProcInst() {
				return nil, nil, false
			}

		default:
			// StartElement
			if len(frames)+1 > xmlMaxDepth {
				return nil, fmt.Errorf("maximum depth exceeded (%d)", xmlMaxDepth), true
			}
			p.pos++ // skip '<'
			nameStart := p.pos
			if !isXmlNameStartChar(next) {
				return nil, nil, false
			}
			p.pos++
			for p.pos < p.n && isXmlNameChar(p.s[p.pos]) {
				p.pos++
			}
			tag := p.s[nameStart:p.pos]

			sc.rawAttrs = sc.rawAttrs[:0]
			childPreserve := preserve
			selfClosing := false

			for {
				hadWS := p.skipWS()
				if p.pos >= p.n {
					return nil, nil, false
				}
				c := p.s[p.pos]
				if c == '>' {
					p.pos++
					break
				}
				if c == '/' {
					if p.pos+1 >= p.n || p.s[p.pos+1] != '>' {
						return nil, nil, false
					}
					p.pos += 2
					selfClosing = true
					break
				}
				if !hadWS {
					return nil, nil, false
				}
				if !isXmlNameStartChar(c) {
					return nil, nil, false
				}
				aStart := p.pos
				p.pos++
				for p.pos < p.n && isXmlNameChar(p.s[p.pos]) {
					p.pos++
				}
				aName := p.s[aStart:p.pos]
				p.skipWS()
				if p.pos >= p.n || p.s[p.pos] != '=' {
					return nil, nil, false
				}
				p.pos++
				p.skipWS()
				if p.pos >= p.n {
					return nil, nil, false
				}
				quote := p.s[p.pos]
				if quote != '"' && quote != '\'' {
					return nil, nil, false
				}
				p.pos++
				vStart := p.pos
				vSpecial := false
				for p.pos < p.n {
					vc := p.s[p.pos]
					if vc == quote {
						break
					}
					if vc == '<' {
						return nil, nil, false
					}
					if vc == '&' || vc == '\r' {
						vSpecial = true
					}
					p.pos++
				}
				if p.pos >= p.n {
					return nil, nil, false
				}
				rawVal := p.s[vStart:p.pos]
				p.pos++ // skip closing quote

				var aVal string
				if !vSpecial {
					aVal = rawVal
				} else {
					var ok bool
					aVal, ok = p.unescape(rawVal)
					if !ok {
						return nil, nil, false
					}
				}

				// Detect xmlns prefix collisions or rebindings where encoding/xml's
				// alphabetical prefix canonicalization could differ from raw source.
				if strings.HasPrefix(aName, "xmlns:") {
					prefix := aName[6:]
					if sc.nsURIs == nil {
						sc.nsURIs = make(map[string]string, 8)
						sc.uriToPrefix = make(map[string]string, 8)
					}
					if prev, exists := sc.nsURIs[prefix]; exists && prev != aVal {
						return nil, nil, false
					}
					if other, exists := sc.uriToPrefix[aVal]; exists && other != prefix {
						return nil, nil, false
					}
					sc.nsURIs[prefix] = aVal
					sc.uriToPrefix[aVal] = prefix
				} else if aName == "xml:space" {
					switch aVal {
					case "preserve":
						childPreserve = true
					case "default":
						childPreserve = false
					}
				}

				sc.rawAttrs = append(sc.rawAttrs, xmlRawAttr{name: aName, value: aVal})
			}

			if p.limited {
				p.nodeCount++
				if p.nodeCount > p.maxNodes {
					return nil, fmt.Errorf("node limit exceeded: %d nodes (max %d)", p.nodeCount, p.maxNodes), true
				}
			}

			attrBase := len(sc.attrStack)
			for _, ra := range sc.rawAttrs {
				av, ah := p.arena.makeAttrHashed(ra.name, ra.value)
				sc.attrStack = append(sc.attrStack, av)
				sc.attrHashStack = append(sc.attrHashStack, ah)
			}

			if selfClosing {
				elem, eh := p.arena.makeElementFromScratch(
					tag,
					sc.attrStack[attrBase:],
					sc.attrHashStack[attrBase:],
					nil,
					nil,
				)
				sc.attrStack = sc.attrStack[:attrBase]
				sc.attrHashStack = sc.attrHashStack[:attrBase]
				sc.childStack = append(sc.childStack, elem)
				sc.childHashStack = append(sc.childHashStack, eh)
			} else {
				frames = append(frames, xmlFastOpen{
					tag:      tag,
					attrBase: attrBase,
					base:     len(sc.childStack),
					preserve: childPreserve,
				})
				preserve = childPreserve
			}
		}
	}

	if len(frames) != 0 {
		return nil, nil, false
	}
	res := p.arena.copyValues(sc.childStack)
	sc.childStack = sc.childStack[:0]
	return res, nil, true
}

func (p *xmlFastParser) parseBangChecked(preserve bool) (error, bool) {
	if strings.HasPrefix(p.s[p.pos:], "<!--") {
		p.pos += 4
		start := p.pos
		end := strings.Index(p.s[p.pos:], "-->")
		if end < 0 {
			return nil, false
		}
		raw := p.s[start : start+end]
		if strings.Contains(raw, "--") {
			return nil, false
		}
		p.pos = start + end + 3
		content := raw
		if p.limited {
			p.nodeCount++
			if p.nodeCount > p.maxNodes {
				return fmt.Errorf("node limit exceeded: %d nodes (max %d)", p.nodeCount, p.maxNodes), true
			}
		}
		cn, ch := p.arena.makeCommentHashed(content)
		p.sc.childStack = append(p.sc.childStack, cn)
		p.sc.childHashStack = append(p.sc.childHashStack, ch)
		return nil, true
	}
	if strings.HasPrefix(p.s[p.pos:], "<![CDATA[") {
		p.pos += 9
		start := p.pos
		end := strings.Index(p.s[p.pos:], "]]>")
		if end < 0 {
			return nil, false
		}
		raw := p.s[start : start+end]
		p.pos = start + end + 3
		content := raw
		if strings.IndexByte(raw, '\r') >= 0 {
			content = normalizeXMLNewlines(raw, p.sc)
		}
		if preserve || !isAllWhitespaceString(content) {
			if p.limited {
				p.nodeCount++
				if p.nodeCount > p.maxNodes {
					return fmt.Errorf("node limit exceeded: %d nodes (max %d)", p.nodeCount, p.maxNodes), true
				}
			}
			tn, th := p.arena.makeTextHashed(content)
			p.sc.childStack = append(p.sc.childStack, tn)
			p.sc.childHashStack = append(p.sc.childHashStack, th)
		}
		return nil, true
	}
	// DOCTYPE or other directive: fall back to encoding/xml so DTD entities and
	// error behavior match identically.
	return nil, false
}

func (p *xmlFastParser) skipProcInst() bool {
	p.pos += 2 // skip '<?'
	end := strings.Index(p.s[p.pos:], "?>")
	if end < 0 {
		return false
	}
	p.pos += end + 2
	return true
}

func (p *xmlFastParser) skipWS() bool {
	start := p.pos
	for p.pos < p.n {
		c := p.s[p.pos]
		if c != ' ' && c != '\t' && c != '\n' && c != '\r' {
			break
		}
		p.pos++
	}
	return p.pos > start
}

func (p *xmlFastParser) unescape(raw string) (string, bool) {
	buf := p.sc.unescapeBuf[:0]
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if c == '\r' {
			if i+1 < len(raw) && raw[i+1] == '\n' {
				i++
			}
			buf = append(buf, '\n')
			continue
		}
		if c != '&' {
			buf = append(buf, c)
			continue
		}
		semi := strings.IndexByte(raw[i+1:], ';')
		if semi < 0 {
			return "", false
		}
		ent := raw[i+1 : i+1+semi]
		i += semi + 1
		switch ent {
		case "lt":
			buf = append(buf, '<')
		case "gt":
			buf = append(buf, '>')
		case "amp":
			buf = append(buf, '&')
		case "quot":
			buf = append(buf, '"')
		case "apos":
			buf = append(buf, '\'')
		default:
			if len(ent) >= 2 && ent[0] == '#' {
				var r int64
				var err error
				if ent[1] == 'x' || ent[1] == 'X' {
					r, err = strconv.ParseInt(ent[2:], 16, 32)
				} else {
					r, err = strconv.ParseInt(ent[1:], 10, 32)
				}
				if err != nil || !utf8.ValidRune(rune(r)) {
					return "", false
				}
				buf = utf8.AppendRune(buf, rune(r))
			} else {
				return "", false
			}
		}
	}
	p.sc.unescapeBuf = buf
	return string(buf), true
}

func normalizeXMLNewlines(raw string, sc *xmlScratch) string {
	buf := sc.unescapeBuf[:0]
	for i := 0; i < len(raw); i++ {
		if raw[i] == '\r' {
			if i+1 < len(raw) && raw[i+1] == '\n' {
				i++
			}
			buf = append(buf, '\n')
		} else {
			buf = append(buf, raw[i])
		}
	}
	sc.unescapeBuf = buf
	return string(buf)
}

func isAllWhitespaceString(data string) bool {
	for i := 0; i < len(data); i++ {
		b := data[i]
		if b != ' ' && b != '\t' && b != '\n' && b != '\r' {
			return false
		}
	}
	return true
}

func isXmlNameStartChar(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_' || c == ':'
}

func isXmlNameChar(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == ':' || c == '-' || c == '.'
}
