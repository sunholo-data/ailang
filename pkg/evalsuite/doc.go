// Package evalsuite provides the narrow public Go facade over AILANG's
// benchmark harness, analysis, and baseline reporting packages
// (internal/evalsuite/*).
//
// Both public tools (cmd/ailang-eval) and external/private consumers
// (e.g., sunholo-data/ailang-ops fleet eval commands and tools/finetune)
// import this package so internal/evalsuite/* remains encapsulated while
// legally accessible across Go module boundaries (M-PLATFORM-SPLIT Phase 3).
package evalsuite
