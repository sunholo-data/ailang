package runner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const engineResultsProgram = `module engineresults
import std/list (map, takeMap, takeFlatMap)
import std/bytes (fromString)
import std/xml (parseFold)
import std/net (NetError, httpRequest, httpRequestWith, httpRequestBytes, httpRequestBytesWith, Transport, DisallowedHost, InvalidHeader, BodyTooLarge)

export func foldFails(n: int) -> string = show(parseFold("<r><a/><a/></r>", "a", 0, \acc x. 10 / acc))
export func foldFailsInside(n: int) -> string = show(parseFold("<a/>", "a", [0], \acc x. map(\y. _list_head([]), acc)))
export func foldMalformed(n: int) -> string = show(parseFold("<r><a>1</a><a>2</r>", "a", 0, \acc x. acc + 1))
-- The handler sees the first element before the damage after it is read.
export func foldInOrder(n: int) -> string = show(parseFold("<r><a>1</a><a>2</r>", "a", 0, \acc x. 10 / acc))
export func foldOk(n: int) -> string = show(parseFold("<r><a/><b><a/></b><a/></r>", "a", 0, \acc x. acc + 1))

export func takeHuge(n: int) -> string = show((takeMap(9223372036854775807, \x. x, [1, 2]), takeFlatMap(9223372036854775807, \x. [x, x], [1, 2])))
export func takeNegative(n: int) -> string = show((takeMap(-9223372036854775807, \x. x, [1, 2]), takeFlatMap(-1, \x. [x, x], [1, 2])))

func why[a](r: Result[a, NetError]) -> string = match r {
  Ok(_) => "ok",
  Err(Transport(m)) => "transport ${m}",
  Err(DisallowedHost(m)) => "host ${m}",
  Err(InvalidHeader(m)) => "header ${m}",
  Err(BodyTooLarge(m)) => "large ${m}"
}
export func badMethod(n: int) -> string ! {Net} = why(httpRequest("BREW", "http://127.0.0.1:9/", [], ""))
export func badMethodBytes(n: int) -> string ! {Net} = why(httpRequestBytes("brew", "http://127.0.0.1:9/", [], fromString("x")))
export func badMethodWith(n: int) -> string ! {Net} = why(httpRequestWith("BREW", "http://127.0.0.1:9/", [], "", {timeoutMs: 1000}))
export func badMethodBytesWith(n: int) -> string ! {Net} = why(httpRequestBytesWith("BREW", "http://127.0.0.1:9/", [], fromString("x"), {timeoutMs: 1000}))
`

// Results that v1.6.0 got wrong on one engine or on both.
func TestEnginesGiveTheDocumentedResult(t *testing.T) {
	file := filepath.Join(t.TempDir(), "engineresults.ail")
	if err := os.WriteFile(file, []byte(engineResultsProgram), 0o600); err != nil {
		t.Fatal(err)
	}
	const method = "transport unsupported HTTP method: BREW (supported: GET, POST, PUT, PATCH, DELETE, HEAD)"
	for _, tc := range []struct{ entry, want string }{
		{"foldFails", `Err("fold handler error: RT001: integer division by zero at `},
		{"foldFailsInside", `Err("fold handler error: _list_map: callback error at index 0: _list_head: empty list")`},
		{"foldMalformed", `Err("fold handler error: XML syntax error on line 1: element <a> closed by </r>")`},
		{"foldInOrder", `Err("fold handler error: RT001: integer division by zero at `},
		{"foldOk", "Ok(3)"},
		{"takeHuge", "([1, 2], [1, 1, 2, 2])"},
		{"takeNegative", "([], [])"},
		{"badMethod", method},
		{"badMethodBytes", method},
		{"badMethodWith", method},
		{"badMethodBytesWith", method},
	} {
		onVM := runWithDefault(t, true, Options{Filename: file, Entry: tc.entry, Caps: "Net", Quiet: true})
		onEval := runWithDefault(t, true, Options{Filename: file, Entry: tc.entry, Caps: "Net", Quiet: true, Evaluator: true})
		if onVM.out != onEval.out || onVM.code != onEval.code {
			t.Errorf("%s: the engines differ:\n  default     %+v\n  --evaluator %+v", tc.entry, onVM, onEval)
		}
		if !strings.HasPrefix(onVM.out, tc.want) {
			t.Errorf("%s = %+v, want %s", tc.entry, onVM, tc.want)
		}
	}
}
