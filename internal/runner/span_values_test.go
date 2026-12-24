package runner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/pkg/ai"
)

// With Cloud Trace as the only exporter there is no trace collector, which is
// what knows the labelled calls. The spans must not show a secret all the same,
// neither as an argument nor in the text of an error.
func TestCloudTraceSpansHideLabelledValues(t *testing.T) {
	noProviderKeys(t)
	t.Setenv("OTLP_GOOGLE_CLOUD_PROJECT", "fake-project")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	exp := tracetest.NewInMemoryExporter()
	old := otel.GetTracerProvider()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSyncer(exp)))
	defer otel.SetTracerProvider(old)

	const labelled, plain = `secret("op://Fake/item/field", "a test")`, `"PLAIN_PATH"`
	for _, tc := range []struct{ name, value, marker, values, want string }{
		{"labelled", labelled, secretMarker, "", "<redacted:labelled program>"},
		{"values off", plain, "PLAIN_PATH", "off", "<redacted:values off>"},
		{"control", plain, "PLAIN_PATH", "", "PLAIN_PATH"},
	} {
		for _, evaluator := range []bool{false, true} {
			for entry, code := range map[string]int{"looks": 0, "reads": 1} {
				t.Setenv("AILANG_TRACE_VALUES", tc.values)
				exp.Reset()
				v := &vault{}
				opts := Options{Entry: entry, Caps: "IO,FS,Secret", ArgsJSON: "null", Evaluator: evaluator, Quiet: true}
				opts.Filename = filepath.Join(t.TempDir(), "spans.ail")
				opts.AIHandler = func(ctx *effects.EffContext, _ *ai.AIRoutingPolicy, _ *ai.Attribution) error {
					ctx.Secret = &effects.SecretContext{Resolver: v, Approver: v}
					return nil
				}
				imports, row := "", "IO, FS"
				if tc.value == labelled {
					imports, row = "import std/secret (secret)", "IO, FS, Secret" // labels the program, used or not
				}
				src := strings.NewReplacer("IMPORT", imports, "VALUE", tc.value, "EFFECTS", row).Replace(`module spans
IMPORT
import std/fs (readFile, fileExists)
import std/io (println)
export func looks() -> () ! {EFFECTS} { let k = VALUE; println(show(fileExists("/nonexistent/${k}/f"))) }
export func reads() -> () ! {EFFECTS} { let k = VALUE; println(readFile("/nonexistent/${k}/f")) }
`)
				if err := os.WriteFile(opts.Filename, []byte(src), 0o600); err != nil {
					t.Fatal(err)
				}
				if r := runWithDefault(t, true, opts); r.code != code {
					t.Fatalf("%s, %s: exit code %d, want %d: %s", tc.name, entry, r.code, code, r.errOut)
				}
				var spans []string
				for _, s := range exp.GetSpans() {
					if !strings.HasPrefix(s.Name, "effect.FS.") {
						continue
					}
					text := s.Name + " " + s.Status.Description
					for _, a := range s.Attributes {
						text += " " + a.Value.Emit()
					}
					for _, e := range s.Events {
						for _, a := range e.Attributes {
							text += " " + a.Value.Emit()
						}
					}
					spans = append(spans, text)
				}
				all := strings.Join(spans, "\n")
				if len(spans) != 1 || !strings.Contains(all, tc.want) || (tc.want != tc.marker && strings.Contains(all, tc.marker)) {
					t.Errorf("%s, %s, evaluator=%v: FS spans %q, want %q in one span", tc.name, entry, evaluator, spans, tc.want)
				}
			}
		}
	}
}
