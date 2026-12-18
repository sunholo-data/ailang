package parser

import (
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/lexer"
)

func TestParPostfixIndex_InsideBlockNoFalsePAR017(t *testing.T) {
	src := `module test/m
export pure func f(r: string) -> string =
  if r == "" then ""
  else {
    let first = r[0];
    first
  }
`
	p := New(lexer.New(src, "test.ail"))
	p.ParseFile()
	errs := p.Errors()
	if len(errs) == 0 {
		t.Fatal("expected PAR_POSTFIX_INDEX error, got none")
	}
	var gotPostfix bool
	for _, err := range errs {
		if pe, ok := err.(*ParserError); ok {
			if pe.Code == "PAR_POSTFIX_INDEX" {
				gotPostfix = true
				msg := pe.Error()
				for _, want := range []string{"charAt", "substring", "nth", "nthOr", "get"} {
					if !strings.Contains(msg, want) {
						t.Errorf("PAR_POSTFIX_INDEX message missing %q:\n%s", want, msg)
					}
				}
			}
			if pe.Code == "PAR017" || pe.Code == "PAR_NO_PREFIX_PARSE" {
				t.Errorf("unexpected cascading %s error: %s", pe.Code, pe.Error())
			}
		}
	}
	if !gotPostfix {
		t.Fatalf("expected PAR_POSTFIX_INDEX, got: %v", errs)
	}
}

func TestParPostfixIndex_NewlineListLiteralInBlockStillValid(t *testing.T) {
	src := `module test/m
export pure func f(x: int) -> [int] = {
  let y = x + 1
  [x, y]
}
`
	p := New(lexer.New(src, "test.ail"))
	p.ParseFile()
	if errs := p.Errors(); len(errs) > 0 {
		t.Fatalf("newline-separated list literal in block must stay valid, got: %v", errs)
	}
}

func TestParNoPrefixParse_CommaAndFatArrowHintAndPrimaryExcerpt(t *testing.T) {
	src := `module test/m
export pure func f(x: int) -> int =
  match x {
    0 =>
      match x {
        0 => 1,
        _ => 2
      }
    },
    _ => 3
  }
`
	p := New(lexer.New(src, "test.ail"))
	p.ParseFile()
	errs := p.Errors()
	if len(errs) == 0 {
		t.Fatal("expected parse errors for stray comma / => after extra }, got none")
	}

	var firstPE *ParserError
	var secondaryCount int
	for _, err := range errs {
		pe, ok := err.(*ParserError)
		if !ok {
			continue
		}
		if firstPE == nil {
			firstPE = pe
		} else {
			secondaryCount++
			if pe.SourceExcerpt != "" {
				t.Errorf("secondary ParserError should not carry SourceExcerpt, got:\n%s", pe.SourceExcerpt)
			}
		}
		if pe.Code == "PAR_NO_PREFIX_PARSE" && (pe.NearToken.Type == lexer.COMMA || pe.NearToken.Type == lexer.FARROW) {
			if !strings.Contains(pe.Fix, `extra "}"`) {
				t.Errorf("expected early-close '}' hint on %s, got: %q", pe.NearToken.Type, pe.Fix)
			}
		}
	}
	if firstPE == nil {
		t.Fatal("expected at least one *ParserError")
	}
	if firstPE.SourceExcerpt == "" {
		t.Fatal("expected primary ParserError to carry a 3-line SourceExcerpt")
	}
	if !strings.Contains(firstPE.SourceExcerpt, "^") || !strings.Contains(firstPE.SourceExcerpt, "|") {
		t.Errorf("unexpected SourceExcerpt format:\n%s", firstPE.SourceExcerpt)
	}
	if !strings.Contains(firstPE.Error(), firstPE.SourceExcerpt) {
		t.Errorf("ParserError.Error() should render SourceExcerpt:\n%s", firstPE.Error())
	}
	_ = secondaryCount
}
