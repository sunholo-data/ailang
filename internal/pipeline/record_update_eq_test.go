package pipeline

import (
	"strings"
	"testing"
)

func TestRecordUpdateLambdaEq(t *testing.T) {
	const local = `module one
import std/list (map)
export type Gap = { key: string, size: float } deriving (Eq)
pure func gaps() -> [Gap] = []
export pure func f() -> bool = map(\g. { g | key: "b" }, gaps()) == []
`
	runNominalRowsCold(t, []nominalCase{
		{name: "map", files: map[string]string{"one.ail": local}, entry: "one.ail"},
		{name: "without Eq", files: map[string]string{"one.ail": strings.Replace(local, " deriving (Eq)", "", 1)}, entry: "one.ail", reject: []string{"No instance for Eq"}},
		{name: "imported result", entry: "q/use.ail", files: map[string]string{
			"q/types.ail": `module q/types
import std/list (filterMap)
import std/option (Option, Some, None)
import std/result (Result, Ok, Err)
export type Gap = { key: string, size: float, reason: string } deriving (Eq)
export type Box = { gaps: [Gap] }
pure func pair(o: string) -> Option[Gap] = Some({ key: o, size: 1.0, reason: "" })
export pure func box() -> Result[Box, string] {
  let all = filterMap(\o. pair(o), ["a"])
  let named = filterMap(\g. if g.size > 0.0 then Some({ g | reason: g.key }) else None, all)
  Ok({ gaps: named })
}
`,
			"q/use.ail": `module q/use
import std/result (Result, Ok, Err)
import q/types (box)
export pure func f() -> bool = match box() { Ok(b) => b.gaps == [], Err(_) => false }
`,
		}},
	})
}

func TestRecordUpdateLambdaRequiresRecord(t *testing.T) {
	const wrapped = `module m
type W = W({ x: int })
export pure func f(w: W) -> W {
  let update = \r. { r | x: 1 }
  update(w)
}
`
	wantCode(t, checkModule(t, wrapped), "TC_NEWTYPE_001", "W")
	const missing = `module m
export pure func f(w: { x: int }) -> { x: int } {
  let update = \r. { r | x: 1, y: 2 }
  update(w)
}
`
	wantCode(t, checkModule(t, missing), "TC_REC_001", "field 'y'")
}
