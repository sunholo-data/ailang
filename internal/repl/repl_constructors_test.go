package repl

import (
	"strings"
	"testing"
)

func TestPromptConstructors(t *testing.T) {
	for _, tc := range []struct{ setup, expr, want string }{
		{"import std/option (Option, Some, None)", "Some(3)", "Some(3) :: Option Int"},
		{":import std/option (Option, Some, None)", "match Some(3) { Some(x) => x, None => 0 }", "3 :: Int"},
		{"type Color = Red | Green", "Red", "Red :: Color"},
		{"type Box[a] = Wrap(a)", "Wrap(42)", "Wrap(42) :: Box Int"},
	} {
		session := newSession()
		session.input(tc.setup, "")
		setup := session.out.String()
		session.out.Reset()
		session.input(tc.expr, "")
		got := ansi.ReplaceAllString(session.out.String(), "")
		if strings.Contains(setup, "Error") || !strings.Contains(got, tc.want) {
			t.Errorf("%s => %q, %s => %q, want %q", tc.setup, setup, tc.expr, got, tc.want)
		}
	}
}

func TestPromptConstructorScope(t *testing.T) {
	session := newSession()
	for _, step := range []struct{ input, want string }{
		{":import std/option (Some)", "Imported 1"},
		{"None", "undefined variable: None"},
		{"Some(1)", "Some(1) :: Option Int"},
		{"type Color = Red | Green", "Color"},
		{":type Red", "Color"},
		{"type Shape = Dot | Painted(Color)", "Shape"},
		{"Painted(Red)", "Painted(Red) :: Shape"},
		{"type Color = Blue | Pink", "already declared"},
		{"Green", "Green :: Color"},
		{":reset", "Environment reset"},
		{"Red", "undefined variable: Red"},
		{"Some(1)", "undefined variable: Some"},
		{"type Color = Blue | Pink", "Color"},
		{"Blue", "Blue :: Color"},
	} {
		session.out.Reset()
		session.input(step.input, "")
		if got := ansi.ReplaceAllString(session.out.String(), ""); !strings.Contains(got, step.want) {
			t.Errorf("%s => %q, want %q", step.input, got, step.want)
		}
	}
}
