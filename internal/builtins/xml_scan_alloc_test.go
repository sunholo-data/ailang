package builtins

import (
	"testing"

	"github.com/sunholo-data/ailang/internal/eval"
)

// A scan shares one arena between its matches. With an arena per match, 1,000
// small elements allocated 28 MB instead of 1 MB. B/op is stable; time is not.
func TestXMLScanSharesOneArena(t *testing.T) {
	if testing.Short() {
		t.Skip("runs two benchmarks")
	}
	const limit = 4 << 20
	for name, bench := range map[string]func(*testing.B){
		"parseElements": func(b *testing.B) { benchmarkParseElements(b, 1000) },
		"parseFold":     func(b *testing.B) { benchmarkParseFold(b, 1000) },
	} {
		if got := testing.Benchmark(bench).AllocedBytesPerOp(); got == 0 || got > limit {
			t.Errorf("%s allocates %d bytes for 1,000 small elements, want 1 to %d", name, got, limit)
		}
	}
}

// Every match must keep its own content when later matches reuse the arena.
func TestXMLScanMatchesStayDistinct(t *testing.T) {
	const n = 300 // more than four slabs
	res, err := xmlParseElementsImpl(xmlFoldTestCtx(), []eval.Value{
		&eval.StringValue{Value: generateLargeXML(n)},
		&eval.StringValue{Value: "si"},
		&eval.IntValue{Value: n},
	})
	if err != nil {
		t.Fatal(err)
	}
	list := res.(*eval.TaggedValue).Fields[0].(*eval.ListValue)
	seen := map[string]bool{}
	for _, e := range list.Elements {
		seen[e.String()] = true
	}
	if len(list.Elements) != n || len(seen) != n {
		t.Errorf("got %d matches, %d distinct, want %d", len(list.Elements), len(seen), n)
	}
}
