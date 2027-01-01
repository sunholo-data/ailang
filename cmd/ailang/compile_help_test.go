package main

import (
	"strings"
	"testing"
)

func TestCompileModesInHelpAndPrompt(t *testing.T) {
	bin := buildAilang(t)
	for _, args := range [][]string{{"--help"}, {"run", "--help"}, {"prompt"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			stdout, stderr, code := runAilangBin(t, bin, args...)
			if code != 0 {
				t.Fatalf("exit %d: %s", code, stderr)
			}
			for _, mode := range []string{"on", "off", "always"} {
				if !strings.Contains(stdout+stderr, "AILANG_COMPILE="+mode) {
					t.Errorf("missing AILANG_COMPILE=%s", mode)
				}
			}
		})
	}
}
