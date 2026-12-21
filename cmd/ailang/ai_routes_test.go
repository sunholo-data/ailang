package main

import (
	"testing"
)

func TestParseAIRoutes(t *testing.T) {
	routes, err := parseAIRoutes([]string{"google=gemini-2.5-flash-image", "ollama=qwen3"})
	if err != nil {
		t.Fatalf("valid routes: %v", err)
	}
	if len(routes) != 2 || routes[0].Provider != "gemini" || routes[0].Model != "gemini-2.5-flash-image" || routes[1].Provider != "ollama" {
		t.Fatalf("routes = %+v", routes)
	}

	for _, bad := range [][]string{
		{"gemini"},
		{"=model"},
		{"gemini="},
		{"google=a", "gemini=b"},
	} {
		if _, err := parseAIRoutes(bad); err == nil {
			t.Errorf("parseAIRoutes(%v): expected error, got nil", bad)
		}
	}
}

func TestAIHostRejectsAIRoute(t *testing.T) {
	_, err := (aiSetup{Host: "unix:///tmp/h.sock", Routes: []string{"gemini=gemini-2.5-flash-image"}}).hostHandler()
	if err == nil {
		t.Fatal("expected error when combining --ai-host and --ai-route")
	}
}
