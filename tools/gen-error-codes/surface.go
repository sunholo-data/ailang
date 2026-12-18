package main

import (
	"encoding/json"
	"sort"
)

// The error-code part of the 1.x stable-surface gate (m-v1-release-gates §4.7).
//
// .surface-golden/error_codes.json records every code in the registry with its
// category. Every registry code is Stable (stability.md, "Error codes"): it is
// never removed and never moves to another category in 1.x, so a CI script or
// an agent that matches on it keeps working. Its summary and fix hint are
// wording and may change. tools/stable_surface/ compares the file with the same
// file at the last final release; TestErrorCodeSurfaceGolden keeps it fresh.

const errorCodeSurfacePath = ".surface-golden/error_codes.json"

type surfaceSnapshot struct {
	Schema  string        `json:"schema"`
	Surface string        `json:"surface"`
	Items   []surfaceItem `json:"items"`
}

type surfaceItem struct {
	Name  string            `json:"name"`
	Tier  string            `json:"tier"`
	Attrs map[string]string `json:"attrs,omitempty"`
}

func renderErrorCodeSurface(records []ErrorRecord) ([]byte, error) {
	sorted := append([]ErrorRecord(nil), records...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Code < sorted[j].Code })
	snap := surfaceSnapshot{Schema: "ailang.surface/v1", Surface: "error_codes"}
	for _, r := range sorted {
		snap.Items = append(snap.Items, surfaceItem{Name: r.Code, Tier: "stable", Attrs: map[string]string{"category": r.Category}})
	}
	raw, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(raw, '\n'), nil
}
