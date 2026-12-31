package runner

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/trace"
)

func TestExplicitSpansInDefaultJSONL(t *testing.T) {
	unsetenv(t, "AILANG_TRACE")
	unsetenv(t, "AILANG_NO_TRACE")
	unsetenv(t, "AILANG_TRACE_VALUES")
	file := writeProgram(t, "explicit.ail", `module explicit
import std/trace (spanStart, spanEnd)
export func main() -> () ! {Trace} {
  spanStart("work");
  spanEnd("work")
}
`)
	for _, engine := range []string{"vm", "evaluator"} {
		t.Run(engine, func(t *testing.T) {
			r := runWithDefault(t, true, Options{
				Filename: file, Entry: "main", ArgsJSON: "null", Caps: "Trace", EmitTrace: "jsonl", Quiet: true,
				BytecodeMode: engine == "vm", StrictBytecode: engine == "vm", Evaluator: engine == "evaluator",
			})
			if r.code != 0 {
				t.Fatalf("run failed: %+v", r)
			}
			var spans []trace.TraceEvent
			for line := range strings.SplitSeq(strings.TrimSpace(r.out), "\n") {
				var event trace.TraceEvent
				if err := json.Unmarshal([]byte(line), &event); err != nil {
					t.Fatalf("invalid trace line %q: %v", line, err)
				}
				if event.Function != nil {
					spans = append(spans, event)
				}
			}
			if len(spans) != 2 || spans[0].Event != trace.EventFunctionEnter || spans[1].Event != trace.EventFunctionExit ||
				spans[0].Function.Name != "work" || spans[1].Function.Name != "work" || spans[0].SpanID != spans[1].SpanID {
				t.Fatalf("expected only the explicit span in the default trace: %s", r.out)
			}
		})
	}
}
