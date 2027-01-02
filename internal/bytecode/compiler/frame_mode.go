package compiler

import (
	"maps"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/gen/stmt"
)

// frameModeOf carries a function's declared frame (lower/frame_modes.go)
// onto its prototype, where the VM pushes it on entry (#2797).
func frameModeOf(m *stmt.FrameMode) *bytecode.FrameMode {
	if m == nil {
		return nil
	}
	return &bytecode.FrameMode{
		Limits:    maps.Clone(m.Limits),
		Mins:      maps.Clone(m.Mins),
		RandMode:  m.RandMode,
		ClockMode: m.ClockMode,
		FSMode:    m.FSMode,
		NetMode:   m.NetMode,
		NetScope:  m.NetScope,
	}
}
