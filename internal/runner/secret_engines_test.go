package runner

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/pkg/ai"
)

// M-VM-FULL-COVERAGE, package E: std/secret on the VM. The resolver returns a
// marker, and no run may print it: not in its output, an error, the messages of
// --verbose, or a trace. The evaluator is the reference for everything else.

const secretMarker = "MARKER_FAKE_NOT_A_REAL_SECRET_77"

const vaultProgram = `module vault
import std/secret (secret)
import std/io (println, exit)
import std/string (length)
import std/net (httpRequestWith)
import std/ai (stepWithStream, StreamChunk)
import std/list (map)

func key() -> string<secret> ! {Secret} = secret("op://Fake/item/field", "a test")
pure func sink(n: int, k: string<secret>) -> int = if n == 0 then length(k) else 1 + sink(n - 1, k)
func show1(k: string<secret>, c: StreamChunk) -> () ! {IO} = println(show(1 / (length(k) - 32)))
func twice() -> int ! {Secret @limit=1} { let a = key(); let b = key(); length(a) + length(b) }

export func reads(u: string) -> () ! {IO, Secret} { let k = key(); println(show(length(k))) }
export func direct(u: string) -> () ! {IO, Secret} { let k = _secret_read("op://Fake/item/field", ""); println(show(length(k))) }
export func sends(u: string) -> () ! {IO, Secret, Net} { let k = key(); match httpRequestWith("POST", u, [{ name: "Authorization", value: "Bearer ${k}" }], k, { timeoutMs: 20000 }) { Ok(r) => println(show(r.status)), Err(_) => println("no") } }
export func asks(u: string) -> () ! {IO, Secret, AI} { let k = key(); let r = stepWithStream("", [{ role: "user", content: k, tool_calls: [], tool_call_id: "", media: [] }], [], [], \c. show1(k, c)); println("asked") }
export func divides(u: string) -> () ! {IO, Secret} { let k = key(); println("got it"); println(show(1 / (length(k) - 32))) }
export func dividesInMap(u: string) -> () ! {IO, Secret} { let k = key(); println(show(map(\x. x / (length(k) - 32), [1, 2]))) }
export func recurses(u: string) -> () ! {IO, Secret} { let k = key(); println(show(sink(1000000, k))) }
export func exits(u: string) -> () ! {IO, Secret} { let k = key(); exit(length(k) - 29) }
export func overBudget(u: string) -> () ! {IO, Secret} { println(show(twice())) }
`

// vault is one run's 1Password.
type vault struct {
	fail, deny error
	reads      int
	audit      []string
}

func (v *vault) Read(context.Context, string) (string, error) {
	v.reads++
	if v.fail != nil {
		return "", v.fail
	}
	return secretMarker, nil
}

func (v *vault) Approve(context.Context, string, string) error { return v.deny }

type vaultRun struct {
	engineRun
	reads    int
	audit    string
	received string // what the web server or the AI provider got
}

func runVault(t *testing.T, opts Options, v *vault) vaultRun {
	t.Helper()
	var received []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received = append(received, r.Header.Get("Authorization"))
	}))
	defer srv.Close()
	script := &scriptedAI{StubAIHandler: effects.NewStubAIHandler()}
	opts.Filename = filepath.Join(t.TempDir(), "vault.ail")
	if err := os.WriteFile(opts.Filename, []byte(vaultProgram), 0o600); err != nil {
		t.Fatal(err)
	}
	opts.ArgsJSON = fmt.Sprintf("%q", srv.URL)
	opts.Net = NetOptions{AllowHTTP: true, AllowLocalhost: true}
	opts.AIHandler = func(ctx *effects.EffContext, _ *ai.AIRoutingPolicy, _ *ai.Attribution) error {
		ctx.AI = effects.NewAIContext(script)
		ctx.Secret = &effects.SecretContext{Resolver: v, Approver: v, Audit: func(ev effects.SecretAuditEvent) {
			v.audit = append(v.audit, fmt.Sprintf("%+v", ev))
		}}
		return nil
	}
	r := vaultRun{engineRun: runWithDefault(t, true, opts)}
	r.reads, r.audit, r.received = v.reads, strings.Join(v.audit, "\n"), strings.Join(append(received, script.requests...), "\n")
	for _, s := range []*string{&r.out, &r.errOut} {
		if strings.Contains(*s, secretMarker) {
			t.Errorf("%s with %+v shows the secret:\n%s", opts.Entry, SelectEngine(opts, true), *s)
		}
		*s = strings.ReplaceAll(*s, strings.TrimPrefix(filepath.Dir(opts.Filename), "/"), "DIR")
		*s = traceNoise.ReplaceAllString(*s, "")
	}
	if strings.Contains(r.audit, secretMarker) {
		t.Errorf("%s: the audit log has the secret:\n%s", opts.Entry, r.audit)
	}
	return r
}

func TestSecretsMatchOnBothEngines(t *testing.T) {
	noProviderKeys(t)
	const all = "IO,Secret,Net,AI"
	for _, tc := range []struct {
		name, entry, caps, want string
		code, reads             int
		fail, deny              error
	}{
		{name: "reads", entry: "reads", want: "32\n", reads: 1},
		{name: "direct", entry: "direct", want: "32\n", reads: 1},
		{name: "sends", entry: "sends", want: "200\n", reads: 1},
		{name: "asks", entry: "asks", want: "asked\n", reads: 1},
		{name: "divides", entry: "divides", want: "division by zero", code: 1, reads: 1},
		{name: "divides in map", entry: "dividesInMap", want: "division by zero", code: 1, reads: 1},
		{name: "recurses", entry: "recurses", want: "RT_REC_003", code: 1, reads: 1},
		{name: "exits", entry: "exits", code: 3, reads: 1},
		{name: "over budget", entry: "overBudget", want: "'Secret' budget exhausted", code: 1, reads: 1},
		{name: "denied", entry: "reads", want: "E_SECRET_DENIED: not today", code: 1, deny: errors.New("not today")},
		{name: "unavailable", entry: "reads", want: "E_SECRET_UNAVAILABLE: locked", code: 1, reads: 1, fail: errors.New("locked")},
		{name: "no capability", entry: "reads", caps: "IO", want: "'Secret' requires capability", code: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.caps == "" {
				tc.caps = all
			}
			run := func(o Options) vaultRun {
				o.Entry, o.Caps = tc.entry, tc.caps
				return runVault(t, o, &vault{fail: tc.fail, deny: tc.deny})
			}
			evaluator := run(Options{Evaluator: true, Quiet: true, BudgetReport: "json"})
			if evaluator.code != tc.code || evaluator.reads != tc.reads || !strings.Contains(evaluator.out+evaluator.errOut, tc.want) {
				t.Errorf("exit %d after %d reads, want %d, %d and %q:\n%s%s", evaluator.code, evaluator.reads, tc.code, tc.reads, tc.want, evaluator.out, evaluator.errOut)
			}
			vm := run(Options{BytecodeMode: true, StrictBytecode: true, Quiet: true, BudgetReport: "json"})
			vm.errOut = vmErrorPlace.ReplaceAllString(vm.errOut, "")
			if vm != evaluator {
				t.Errorf("the run differs\nVM:        %+v\nevaluator: %+v", vm, evaluator)
			}
			// --verbose adds messages that differ between the engines.
			verbose := run(Options{BytecodeMode: true, StrictBytecode: true})
			if verbose.code != tc.code || !strings.Contains(verbose.errOut, "via bytecode VM") {
				t.Errorf("--verbose: %+v", verbose)
			}
			if tc.code == 1 && tc.name != "recurses" && !strings.Contains(verbose.errOut, "stopped at ip") {
				t.Errorf("--verbose does not say where the VM stopped: %+v", verbose)
			}
		})
	}
}

// Only the evaluator can hide a labelled value from a trace, so a traced run
// uses it (vmTraceLabelGuard), and --strict-bytecode refuses before any effect.
func TestSecretsStayOutOfTraces(t *testing.T) {
	noProviderKeys(t)
	for _, entry := range []string{"reads", "direct", "sends", "asks", "dividesInMap"} {
		for _, tier := range []string{"standard", "deep"} {
			run := func(o Options) vaultRun {
				o.Entry, o.Caps, o.EmitTrace, o.TraceTier, o.Quiet = entry, "IO,Secret,Net,AI", "jsonl", tier, true
				return runVault(t, o, &vault{})
			}
			want := run(Options{Evaluator: true})
			if !strings.Contains(want.out, "module_end") {
				t.Errorf("%s: no trace: %+v", entry, want)
			}
			if got := run(Options{}); got != want {
				t.Errorf("%s, %s trace: the default run differs\ngot  %+v\nwant %+v", entry, tier, got, want)
			}
			got := run(Options{BytecodeMode: true, StrictBytecode: true})
			if got.code != 1 || got.reads != 0 || !strings.Contains(got.errOut, "M-TRACE-LABEL-AWARE") {
				t.Errorf("%s, %s trace: --strict-bytecode must refuse before it reads the secret: %+v", entry, tier, got)
			}
		}
	}
	// The control: the values did reach the server and the provider.
	for entry, want := range map[string]string{"sends": "Bearer " + secretMarker, "asks": secretMarker} {
		r := runVault(t, Options{Entry: entry, Caps: "IO,Secret,Net,AI", Quiet: true}, &vault{})
		if !strings.Contains(r.received, want) {
			t.Errorf("%s sent %q", entry, r.received)
		}
	}
}
