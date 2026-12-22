// Package cli implements AILANG's Internal-tier and message-plane CLI commands
// (coordinator, mission, chains, observatory, eval, messages, daemon, server,
// doctor, cache, micro-rag, pi, rig-gate, access-approvals, etc.).
//
// In default builds (ailang-ops), cmd/ailang/ops_default.go imports this
// package and registers its commands and S1/S7/S8 hooks. In language-only
// builds (-tags ailang_lang), this package is not imported at all and
// cmd/ailang/ops_absent.go delegates ops invocations to the companion
// ailang-ops binary (M-PLATFORM-SPLIT M3b/M4).
package cli
