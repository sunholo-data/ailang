package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/sunholo-data/ailang/internal/iface"
	"github.com/sunholo-data/ailang/internal/pipeline"
)

// outputInterfaceDiff implements `ailang iface --diff <a.ail> <b.ail>`.
//
// Machine-to-machine contract (M-DECISION-ENTROPY-MONITOR Rev-2):
//   - ALWAYS emits exactly one structured JSON verdict on stdout (ending with one newline).
//   - ALWAYS exits 0, including when one or both inputs fail to parse/typecheck or are missing.
//   - NEVER writes raw compiler diagnostics to stdout (human-readable notes go to stderr only).
func outputInterfaceDiff(aPath, bPath string, relaxModules bool) {
	// Guard stdout while compiling so no compiler/loader diagnostic can corrupt
	// the single JSON verdict emitted to stdout.
	origStdout := os.Stdout
	os.Stdout = os.Stderr
	verdict, aErr, bErr := buildInterfaceDiff(context.Background(), aPath, bPath, relaxModules)
	os.Stdout = origStdout

	if aErr != nil {
		fmt.Fprintf(os.Stderr, "iface --diff: side a (%s): %v\n", aPath, aErr)
	}
	if bErr != nil {
		fmt.Fprintf(os.Stderr, "iface --diff: side b (%s): %v\n", bPath, bErr)
	}

	jsonBytes, err := verdict.ToJSON()
	if err != nil {
		// Marshaling a plain struct should never fail; if it ever does, fail loudly.
		fmt.Fprintf(os.Stderr, "%s: serialize interface diff: %v\n", red("Error"), err)
		os.Exit(1)
	}
	fmt.Println(string(jsonBytes))
}

func buildInterfaceDiff(ctx context.Context, aPath, bPath string, relaxModules bool) (*iface.IfaceDiff, error, error) {
	aIface, aStatus, aErr := loadInterfaceForDiff(ctx, aPath, relaxModules)
	bIface, bStatus, bErr := loadInterfaceForDiff(ctx, bPath, relaxModules)

	if aStatus != iface.StatusAvailable || bStatus != iface.StatusAvailable {
		return iface.UnavailableDiff(aPath, bPath, aStatus, bStatus), aErr, bErr
	}

	verdict := iface.DiffInterfaces(aIface, bIface)
	verdict.A = aPath
	verdict.B = bPath
	return verdict, nil, nil
}

func loadInterfaceForDiff(ctx context.Context, modulePath string, relaxModules bool) (*iface.InterfaceJSON, iface.SideStatus, error) {
	jsonBytes, err := pipeline.BuildCanonicalJSONRelaxed(ctx, outputInterfacePackageDir, modulePath, relaxModules)
	if err != nil {
		if isSnapshotMissing(modulePath, err) {
			return nil, iface.StatusSnapshotMissing, err
		}
		return nil, iface.StatusCompileFailed, err
	}

	var parsed iface.InterfaceJSON
	if err := json.Unmarshal(jsonBytes, &parsed); err != nil {
		return nil, iface.StatusCompileFailed, fmt.Errorf("decode interface JSON: %w", err)
	}
	return &parsed, iface.StatusAvailable, nil
}

// isSnapshotMissing returns true only when the requested input file itself is
// absent on disk (and not an existing file that failed due to a missing import).
func isSnapshotMissing(modulePath string, buildErr error) bool {
	if !errors.Is(buildErr, os.ErrNotExist) {
		return false
	}
	filename := strings.ReplaceAll(modulePath, "/", string(filepath.Separator))
	if !strings.HasSuffix(filename, ".ail") {
		filename += ".ail"
	}
	_, statErr := os.Stat(filename)
	return errors.Is(statErr, os.ErrNotExist)
}
