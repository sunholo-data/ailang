package runner

import (
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestListDirResultRecovery(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	file := writeProgram(t, "listing.ail", `module listing
import std/fs (listDirResult)
import std/result (Ok, Err)
import std/io (println)
export func main() -> () ! {FS, IO} = match listDirResult(`+strconv.Quote(missing)+`) {
  Ok(_) => println("unexpected success"),
  Err(_) => println("recovered")
}
`)
	for _, opts := range []Options{{BytecodeMode: true, StrictBytecode: true}, {Evaluator: true}} {
		opts.Filename, opts.Entry, opts.Caps, opts.ArgsJSON, opts.Quiet = file, "main", "IO,FS", "null", true
		r := runWithDefault(t, true, opts)
		if r.code != 0 || strings.TrimSpace(r.out) != "recovered" {
			t.Errorf("evaluator=%t: %+v", opts.Evaluator, r)
		}
	}
}
