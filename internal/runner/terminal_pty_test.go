package runner

import (
	"errors"
	"fmt"
	"os"

	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
	"os/exec"
	"runtime"
	"testing"
	"time"
)

// terminalPTYBudget is one PTY probe's own deadline: the harness waits at
// most 12s for each expected screen and a few seconds for the exit.
const terminalPTYBudget = 30 * time.Second

// signalledTooEarly is the harness's exit code when the program ended with 130
// on the first SIGINT. That is right when no readEvent is waiting, and the
// harness cannot see when one is: READY is printed just before. So the probe
// runs again, and a SIGINT that is never delivered fails every attempt.
const signalledTooEarly = 75

// This exercises the actual CLI boundary, not a mock terminal or direct host call.
// Python's standard-library pty supplies the same harness on macOS and Linux.
func TestTerminalCLIPTYLifecycle(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("native terminals support macOS/Linux")
	}
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Fatalf("python3 required for native terminal lifecycle controls: %v", err)
	}
	binary, root := ailangCLIBinary(t)
	for _, backend := range []string{"eval", "strict", "host"} {
		for _, scenario := range []string{"normal", "exit", "error", "sigint", "sigint_double", "sigterm", "budget", "panic"} {
			if (backend == "host") != (scenario == "panic") {
				continue
			}
			t.Run(backend+"/"+scenario, func(t *testing.T) {
				for attempt := 1; ; attempt++ {
					output, err := runCLIProbe(t, terminalPTYBudget, nil, python, "-c", terminalPTYHarness, binary, root, backend, scenario, os.Args[0])
					if err == nil {
						return
					}
					var exit *exec.ExitError
					if errors.As(err, &exit) && exit.ExitCode() == signalledTooEarly && attempt < 5 {
						t.Logf("attempt %d: SIGINT came before readEvent", attempt)
						continue
					}
					t.Fatalf("PTY, attempt %d: %v\n%s", attempt, err, output)
				}
			})
		}
	}
}

const terminalPTYHarness = `
import os, pty, termios, fcntl, struct, subprocess, select, time, signal, sys, tempfile
binary, root, backend, scenario, helper = sys.argv[1:]
action = {
 'normal': 'let first = readEvent(session, -1); match first { Ok(Key(Up)) => println("UP"), _ => println("OTHER") }; let second = readEvent(session, -1); match second { Ok(Resize(size)) => println("RESIZE"), _ => println("OTHER") }; Completed(7)',
 'exit': 'let ev = readEvent(session, -1); exit(7)',
 'error': 'let ev = readEvent(session, -1); println(show(1 / 0))',
 'panic': '()',
 'budget': 'let ev = readEvent(session, -1); println("OVER_BUDGET")',
 'sigint': 'let ev = readEvent(session, -1); match ev { Ok(Interrupted) => println("GOT_INTERRUPTED"), _ => println("OTHER") }; ()',
 'sigint_double': 'let ev = readEvent(session, -1); match ev { Ok(Interrupted) => { println("GOT_INTERRUPTED"); let ev2 = readEvent(session, -1); () }, _ => () }',
 'sigterm': 'let ev = readEvent(session, -1); ()',
}[scenario]
ending = 'match result { Ok(Completed(7)) => println("DONE"), _ => println("ERROR") }' if scenario == 'normal' else 'match result { Ok(_) => println("DONE"), Err(_) => println("ERROR") }'
effects = '{IO @limit=3}' if scenario == 'budget' else '{IO}'
source = 'module terminal_probe\nimport std/terminal (withTerminal, readEvent, Key, Up, Resize, Interrupted)\nimport std/result (Ok, Err)\nimport std/io (println, exit)\ntype Outcome = Completed(int)\nexport func main() -> () ! ' + effects + ' = { let result = withTerminal({alternate_screen: true, hide_cursor: true}, \\session. { println("READY"); ' + action + ' }); ' + ending + ' }\n'
with tempfile.TemporaryDirectory() as work:
 file = os.path.join(work, 'terminal_probe.ail')
 with open(file, 'w') as f: f.write(source)
 master, slave = pty.openpty()
 fcntl.ioctl(slave, termios.TIOCSWINSZ, struct.pack('HHHH', 24, 80, 0, 0))
 before = termios.tcgetattr(slave)
 command = [binary, 'run', '--stdlib-path', os.path.join(root, 'std'), '--caps', 'IO', '--entry', 'main']
 if backend == 'eval': command += ['--evaluator']
 if backend == 'strict': command += ['--bytecode', '--strict-bytecode']
 command += [file]
 environment = dict(os.environ)
 if scenario == 'panic':
  command = [helper, '-test.run=^TestTerminalPTYPanicChild$']
  environment['AILANG_TEST_TERMINAL_PANIC_CHILD'] = '1'
 process = subprocess.Popen(command, cwd=work, env=environment, stdin=slave, stdout=slave, stderr=subprocess.PIPE)
 output = b''
 def until(needle):
  global output
  deadline = time.monotonic() + 12
  while needle not in output and time.monotonic() < deadline:
   if select.select([master], [], [], .05)[0]: output += os.read(master, 65536)
   if process.poll() is not None: break
  if needle == b'GOT_INTERRUPTED' and needle not in output and process.poll() == 130: sys.exit(75)
  assert needle in output, (needle, output, process.poll(), process.stderr.read() if process.poll() is not None else b'')
 try:
  until(b'READY')
  active = termios.tcgetattr(slave)
  assert not active[3] & termios.ICANON and not active[3] & termios.ECHO
  assert active[3] & termios.ISIG
  if scenario == 'normal':
   os.write(master, b'\x1b[A'); until(b'UP')
   fcntl.ioctl(slave, termios.TIOCSWINSZ, struct.pack('HHHH', 8, 20, 0, 0)); until(b'RESIZE')
  elif scenario == 'sigint':
   os.kill(process.pid, signal.SIGINT); until(b'GOT_INTERRUPTED')
  elif scenario == 'sigint_double':
   os.kill(process.pid, signal.SIGINT); until(b'GOT_INTERRUPTED')
   os.kill(process.pid, signal.SIGINT)
  elif scenario == 'sigterm':
   os.kill(process.pid, signal.SIGTERM)
  else: os.write(master, b'x')
  process.wait(timeout=12)
  while select.select([master], [], [], .05)[0]: output += os.read(master, 65536)
  expected = {'normal': 0, 'exit': 7, 'error': 1, 'sigint': 0, 'sigint_double': 130, 'sigterm': 143, 'panic': '()',
 'budget': 1, 'panic': 0}[scenario]
  assert process.returncode == expected, (process.returncode, expected, output, process.stderr.read())
  if scenario == 'normal': assert b'DONE' in output, output
  if scenario == 'budget': assert b'OVER_BUDGET' not in output, output
  after = termios.tcgetattr(slave)
  # macOS sets transient PENDIN when restoring canonical processing. It is
  # kernel input-reprocessing bookkeeping, not a changed user terminal mode.
  pending = getattr(termios, 'PENDIN', 0)
  before[3] &= ~pending; after[3] &= ~pending
  assert before == after, (before, after)
  assert b'\x1b[?25h' in output and b'\x1b[?1049l' in output, output
 finally:
  if process.poll() is None: process.kill(); process.wait()
  os.close(master); os.close(slave)
`

// Subprocess callback panic proves restoration on a real descriptor before the
// outer host catches the panic. AILANG runtime failures otherwise return errors.
func TestTerminalPTYPanicChild(t *testing.T) {
	if os.Getenv("AILANG_TEST_TERMINAL_PANIC_CHILD") != "1" {
		return
	}
	ctx := effects.NewEffContext(nil)
	ctx.Grant(effects.Capability{Name: "IO"})
	ctx.IOReader, ctx.IOWriter = os.Stdin, os.Stdout
	ctx.TerminalSignalExit = os.Exit
	ctx.FnCaller = func(_ eval.Value, handle eval.Value) (eval.Value, error) {
		fmt.Fprintln(os.Stdout, "READY")
		if _, err := effects.TerminalReadEvent(ctx, []eval.Value{handle, &eval.IntValue{Value: -1}}); err != nil {
			t.Fatal(err)
		}
		panic("terminal panic fixture")
	}
	var caught any
	func() {
		defer func() { caught = recover() }()
		result, err := effects.TerminalWith(ctx, []eval.Value{&eval.RecordValue{Fields: map[string]eval.Value{"alternate_screen": &eval.BoolValue{Value: true}, "hide_cursor": &eval.BoolValue{Value: true}}}, &eval.UnitValue{}})
		t.Fatalf("panic scope returned: %v %v", result, err)
	}()
	if caught != "terminal panic fixture" {
		t.Fatalf("panic = %v", caught)
	}
	fmt.Fprintln(os.Stdout, "RECOVERED")
}
