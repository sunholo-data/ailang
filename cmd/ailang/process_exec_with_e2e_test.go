package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestProcessExecWith_EvaluatorAndBytecodeParity(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix env/pwd test")
	}
	bin := buildAilang(t)
	dir := t.TempDir()
	sub := filepath.Join(dir, "work")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	subReal, err := filepath.EvalSymlinks(sub)
	if err != nil {
		t.Fatal(err)
	}

	progSrc := `module test/exec_with_parity

import std/io (println)
import std/bytes (toString)
import std/process (execWith)
import std/result (Ok, Err)

export func main() -> () ! {IO, Process} {
  let r1 = execWith({
    cmd: "env",
    args: [],
    env: [{ key: "PARITY_KEY", value: "parity_val" }],
    clearEnv: true,
    cwd: "",
    timeoutMs: 5000
  })
  match r1 {
    Ok(out) => println("ENV:${toString(out.stdout)}"),
    Err(_) => println("ENV:ERR")
  }
  let r2 = execWith({
    cmd: "pwd",
    args: [],
    env: [],
    clearEnv: false,
    cwd: ` + "`" + subReal + "`" + `,
    timeoutMs: 0
  })
  match r2 {
    Ok(out) => println("PWD:${toString(out.stdout)}"),
    Err(_) => println("PWD:ERR")
  }
}
`
	// Use regular double-quoted string literal for AILANG
	progSrc = strings.ReplaceAll(progSrc, "`"+subReal+"`", `"`+subReal+`"`)
	prog := writeAil(t, dir, "exec_with_parity.ail", progSrc)

	evalOut, evalErr, evalCode := runAilangBin(t, bin, "run", "--evaluator", "--quiet", "--caps", "IO,Process", prog)
	if evalCode != 0 {
		t.Fatalf("evaluator run failed (exit %d): stdout=%q stderr=%q", evalCode, evalOut, evalErr)
	}
	if !strings.Contains(evalOut, "PARITY_KEY=parity_val") || !strings.Contains(evalOut, "PWD:"+subReal) {
		t.Fatalf("unexpected evaluator output: %q", evalOut)
	}

	vmOut, vmErr, vmCode := runAilangBin(t, bin, "run", "--quiet", "--bytecode", "--strict-bytecode", "--caps", "IO,Process", prog)
	if vmCode != 0 {
		t.Fatalf("bytecode VM run failed (exit %d): stdout=%q stderr=%q", vmCode, vmOut, vmErr)
	}
	if vmOut != evalOut {
		t.Fatalf("evaluator vs bytecode VM output mismatch:\neval:\n%s\nvm:\n%s", evalOut, vmOut)
	}
}
