package strutil

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestLazyRegexp(t *testing.T) {
	re := NewLazyRegexp(`^a+$`)
	if !re.Get().MatchString("aa") || re.Get().MatchString("b") {
		t.Error("the pattern does not match what it says")
	}
	if first := re.Get(); first != re.Get() {
		t.Error("the pattern is compiled again for each use")
	}
	defer func() {
		if recover() == nil {
			t.Error("a wrong pattern must fail at once in a test")
		}
	}()
	NewLazyRegexp(`(`)
}

// A package variable with regexp.MustCompile costs every run of ailang, also
// `ailang run` of a program that needs no pattern. Seven of them took 2 ms.
func TestNoRegexpIsCompiledAtStartUp(t *testing.T) {
	root := filepath.Join("..", "..")
	cmd := exec.Command("go", "list", "-deps", "-f", "{{if not .Standard}}{{.Dir}}{{end}}", "./cmd/ailang")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list: %v", err)
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		t.Fatal(err)
	}
	if abs, err = filepath.EvalSymlinks(abs); err != nil {
		t.Fatal(err)
	}
	atStart := regexp.MustCompile(`(?m)^(?:var |\t)\w+\s*(?:\*regexp\.Regexp\s*)?= regexp\.MustCompile\(.*`)
	files := 0
	for _, dir := range strings.Fields(string(out)) {
		if !strings.HasPrefix(dir, abs+string(filepath.Separator)) {
			continue
		}
		names, _ := filepath.Glob(filepath.Join(dir, "*.go"))
		for _, name := range names {
			if strings.HasSuffix(name, "_test.go") {
				continue
			}
			src, err := os.ReadFile(name)
			if err != nil {
				t.Fatal(err)
			}
			files++
			for _, line := range atStart.FindAllString(string(src), -1) {
				t.Errorf("%s: use strutil.NewLazyRegexp: %s", name, line)
			}
		}
	}
	if files < 500 {
		t.Errorf("looked at %d files only", files)
	}
}
