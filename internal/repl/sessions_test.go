package repl

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/runtime/argdecode"
)

var updateSessions = flag.Bool("update-sessions", false, "record the output of testdata/sessions again")

// TestSessions replays recorded sessions of the prompt and of the browser API
// (TST-ONEENG-09). They were recorded on the evaluator, before the bytecode VM
// replaced it here.
//
// A file is a list of inputs, each with the output that follows it. An input
// starts with "> ", and the lines after it that start with "| " belong to it:
//
//	> 1 + 2                          an expression or a command of the prompt
//	> !load lib/a                    loads the module in the "| " lines
//	> !call lib/a.f [1, "x"]         calls an export, with JSON arguments
//	> !apply lib/a.mk [1] [2] [3]    calls the function it returns, twice
//	> !apply = [2]                   calls that same function again
func TestSessions(t *testing.T) {
	files, err := filepath.Glob("testdata/sessions/*.txt")
	if err != nil || len(files) == 0 {
		t.Fatalf("no sessions: %v", err)
	}
	for _, file := range files {
		t.Run(strings.TrimSuffix(filepath.Base(file), ".txt"), func(t *testing.T) {
			recorded, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			got := newSession().replay(string(recorded))
			if *updateSessions {
				if err := os.WriteFile(file, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, have := strings.Split(string(recorded), "\n"), strings.Split(got, "\n")
			for i := 0; i < len(want) || i < len(have); i++ {
				if i >= len(want) || i >= len(have) || want[i] != have[i] {
					from := max(0, i-3)
					t.Fatalf("line %d differs\nrecorded:\n%s\n\nnow:\n%s", i+1,
						strings.Join(want[min(from, len(want)):min(i+4, len(want))], "\n"),
						strings.Join(have[min(from, len(have)):min(i+4, len(have))], "\n"))
				}
			}
		})
	}
}

type session struct {
	repl *REPL
	reg  *ModuleRegistry
	out  bytes.Buffer
	last eval.Value // the function of the last !apply
}

func newSession() *session {
	s := &session{repl: New(), reg: NewModuleRegistry()}
	s.repl.SetRegistry(s.reg)
	s.reg.SetEffContext(s.repl.GetEffContext())
	s.repl.GetEffContext().IOWriter = &s.out
	s.repl.importModule("std/prelude", &bytes.Buffer{})
	return s
}

var ansi = regexp.MustCompile("\x1b\\[[0-9;]*m")

func (s *session) replay(recorded string) string {
	var out strings.Builder
	lines := strings.Split(recorded, "\n")
	for i := 0; i < len(lines); {
		if !strings.HasPrefix(lines[i], "> ") {
			if strings.HasPrefix(lines[i], "#") {
				fmt.Fprintln(&out, lines[i])
			}
			i++
			continue
		}
		input := strings.TrimPrefix(lines[i], "> ")
		fmt.Fprintln(&out, lines[i])
		var more []string
		for i++; i < len(lines) && (lines[i] == "|" || strings.HasPrefix(lines[i], "| ")); i++ {
			fmt.Fprintln(&out, lines[i])
			more = append(more, strings.TrimPrefix(strings.TrimPrefix(lines[i], "|"), " "))
		}
		s.out.Reset()
		s.input(input, strings.Join(more, "\n"))
		out.WriteString(ansi.ReplaceAllString(s.out.String(), ""))
	}
	return out.String()
}

func (s *session) input(input, more string) {
	show := func(v eval.Value, err error) {
		if err != nil {
			fmt.Fprintf(&s.out, "error: %v\n", err)
			return
		}
		fmt.Fprintln(&s.out, eval.Show(v))
	}
	verb, rest, _ := strings.Cut(input, " ")
	target, args, _ := strings.Cut(rest, " ")
	switch verb {
	case "!load":
		names, err := s.reg.LoadModule(target, more)
		if err != nil {
			fmt.Fprintf(&s.out, "error: %v\n", err)
			return
		}
		fmt.Fprintf(&s.out, "loaded, %d exports\n", len(names))
	case "!call":
		dot := strings.LastIndex(target, ".")
		argv, err := jsonArgs(args)
		if err != nil {
			show(nil, err)
			return
		}
		show(s.reg.InvokeExport(target[:dot], target[dot+1:], argv))
	case "!apply":
		calls := strings.Split(strings.ReplaceAll(args, "] [", "]\x00["), "\x00")
		if target != "=" {
			dot := strings.LastIndex(target, ".")
			argv, err := jsonArgs(calls[0])
			if err == nil {
				s.last, err = s.reg.InvokeExport(target[:dot], target[dot+1:], argv)
			}
			if err != nil {
				show(nil, err)
				return
			}
			calls = calls[1:]
		}
		for _, call := range calls {
			argv, err := jsonArgs(call)
			if err != nil {
				show(nil, err)
				return
			}
			show(s.repl.ApplyClosure(s.last, argv))
		}
	default:
		if strings.HasPrefix(input, ":") {
			s.repl.HandleCommand(input, &s.out)
		} else {
			s.repl.ProcessExpression(strings.TrimSuffix(input+"\n"+more, "\n"), &s.out)
		}
	}
}

func jsonArgs(text string) ([]eval.Value, error) {
	if text == "" {
		return nil, nil
	}
	v, err := argdecode.DecodeJSONUntyped(text)
	if err != nil {
		return nil, err
	}
	return v.(*eval.ListValue).Elements, nil
}
