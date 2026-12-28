package testing

import (
	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/lexer"
)

type sourceLineRange struct {
	start int
	end   int
}

// stripTestBlocks removes the test and property blocks from the source of a module.
// Purity is checked on the functions for tests, rather than inferred from syntax. It
// also returns, for each kept line (index i = stripped line i+1), its 1-based line in
// source: removed blocks shift every later line, and named_batch.go maps the
// positions in errors back.
func (e *Executor) stripTestBlocks(source string, file *ast.File) (string, []int) {
	lines := splitLines(source)
	return stripSourceLines(lines, testAndPropertySkipRanges(lines, file))
}

func stripSourceLines(sourceLines []string, skipRanges []sourceLineRange) (string, []int) {
	lines := make([]string, 0, len(sourceLines))
	orig := make([]int, 0, len(sourceLines))
	for i, line := range sourceLines {
		if !lineInRanges(i+1, skipRanges) {
			lines = append(lines, line)
			orig = append(orig, i+1)
		}
	}
	return joinLines(lines), orig
}

// testAndPropertySkipRanges finds each test/property block's closing line by
// matching LBRACE/RBRACE tokens from the real lexer, so a brace inside a string
// literal, an interpolation or a comment is not counted (#1821: a raw rune scan
// saw `"{a"` as an opening brace, stopped short, and left the block's tail in
// the stripped source as a parse error).
func testAndPropertySkipRanges(sourceLines []string, file *ast.File) []sourceLineRange {
	var braces []lexer.Token
	collected := false
	var ranges []sourceLineRange
	for _, decl := range file.Decls {
		var startLine int
		switch d := decl.(type) {
		case *ast.TestDecl:
			startLine = d.Pos.Line
		case *ast.PropertyDecl:
			startLine = d.Pos.Line
		default:
			continue
		}
		if !collected {
			braces = braceTokens(joinLines(sourceLines))
			collected = true
		}
		ranges = append(ranges, sourceLineRange{start: startLine, end: blockEndLine(braces, startLine)})
	}
	return ranges
}

// braceTokens lexes source and keeps only its LBRACE/RBRACE tokens, in order.
func braceTokens(source string) []lexer.Token {
	var out []lexer.Token
	l := lexer.New(source, "")
	for {
		tok := l.NextToken()
		if tok.Type == lexer.EOF {
			return out
		}
		if tok.Type == lexer.LBRACE || tok.Type == lexer.RBRACE {
			out = append(out, tok)
		}
	}
}

// blockEndLine returns the line of the brace closing the first block opened at
// or after startLine. An unterminated block yields startLine, as before.
func blockEndLine(braces []lexer.Token, startLine int) int {
	depth := 0
	for _, tok := range braces {
		if tok.Line < startLine {
			continue
		}
		if tok.Type == lexer.LBRACE {
			depth++
			continue
		}
		if depth == 0 {
			continue
		}
		depth--
		if depth == 0 {
			return tok.Line
		}
	}
	return startLine
}

func lineInRanges(line int, ranges []sourceLineRange) bool {
	for _, r := range ranges {
		if line >= r.start && line <= r.end {
			return true
		}
	}
	return false
}
