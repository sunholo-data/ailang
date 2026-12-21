package main

import (
	"github.com/sunholo-data/ailang/internal/observatory"
)

func init() {
	// S1 (M-PLATFORM-SPLIT): register the observatory startup health probe from
	// the ops side so cmd/ailang/commands.go stays independent of observatory.
	// In the language-only build (-tags ailang_lang), this file is excluded and
	// probeObservatoryHealth remains a no-op (language builds have no platform commands).
	probeObservatoryHealth = func() {
		observatory.CheckHealth(observatory.DefaultDatabasePath())
	}
}
