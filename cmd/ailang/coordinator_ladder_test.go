//go:build !ailang_lang

package main

import (
	"flag"
	"reflect"
	"testing"

	"github.com/sunholo-data/ailang/internal/config"
)

// D1: an unattended session is told promotions are not its to answer.
func TestLadderDeciderRefusesUnattendedSessions(t *testing.T) {
	t.Setenv(config.EnvMissionControlActive, "")
	t.Setenv(config.EnvControllerID, "")
	t.Setenv(config.EnvTaskID, "")
	t.Setenv("USER", "mark")
	if who, err := ladderDecider(); err != nil || who != "mark" {
		t.Fatalf("attended: %q %v", who, err)
	}
	for _, env := range []string{config.EnvMissionControlActive, config.EnvControllerID, config.EnvTaskID} {
		t.Run(env, func(t *testing.T) {
			val := "1"
			if env == config.EnvControllerID {
				val = "claude:claude-fable-5-2"
			}
			t.Setenv(env, val)
			if _, err := ladderDecider(); err == nil {
				t.Fatalf("%s=%s may answer a promotion", env, val)
			}
		})
	}
}

func TestParseInterleaved(t *testing.T) {
	fs := flag.NewFlagSet("x", flag.ContinueOnError)
	reason := fs.String("reason", "", "")
	pos, err := parseInterleaved(fs, []string{"row", "--reason", "too soon", "promo-1"})
	if err != nil || !reflect.DeepEqual(pos, []string{"row", "promo-1"}) || *reason != "too soon" {
		t.Fatalf("pos %v reason %q err %v", pos, *reason, err)
	}
}
