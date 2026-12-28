package builtins

import (
	"fmt"

	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/types"
)

// Core-4 (v1.8.0): FS metadata, copy, glob, temp files, and bounded streaming folds.
// All builtins dispatch to the FS effect ops registered in internal/effects/fs_extra.go.

func init() {
	registerFSExtra()
}

func fsFileInfoType(T *types.Builder) types.Type {
	return T.Record(
		types.Field("size", T.Int()),
		types.Field("modTimeMs", T.Int()),
		types.Field("isDir", T.Bool()),
		types.Field("isRegular", T.Bool()),
		types.Field("mode", T.Int()),
	)
}

func registerFSExtra() {
	// _fs_stat
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module: "std/fs", Name: "_fs_stat", NumArgs: 1, IsPure: false, Effect: "FS",
		Type: func() types.Type {
			T := types.NewBuilder()
			return T.Func(T.String()).Returns(T.App("Result", fsFileInfoType(T), T.String())).Effects("FS")
		},
		Impl: func(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
			return effects.Call(ctx, "FS", "stat", args)
		},
		Metadata: &BuiltinMetadata{
			Description: "Inspect file or directory metadata (size, modTimeMs, isDir, isRegular, mode)",
			Params:      []ParamDoc{{Name: "path", Description: "Path to inspect"}},
			Returns:     "Result[FileInfo, string] - Ok(metadata record) or Err(message)",
			Examples: []Example{
				{Code: `_fs_stat("data.csv")`, Description: "Returns Ok({ size, modTimeMs, isDir, isRegular, mode })"},
			},
			LongDesc:  "Follows symlinks inside the sandbox root. mode holds Unix permission bits (info.Mode().Perm()). Respects AILANG_FS_SANDBOX.",
			SeeAlso:   []string{"_fs_exists", "_fs_isDir", "_fs_isFile"},
			Since:     "v1.8.0",
			Stability: StabilityExperimental,
			Tags:      []string{"fs", "stat", "metadata", "size", "mtime"},
			Category:  "fs",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _fs_stat: %v", err))
	}

	// _fs_copyFile
	err = RegisterEffectBuiltin(BuiltinSpec{
		Module: "std/fs", Name: "_fs_copyFile", NumArgs: 2, IsPure: false, Effect: "FS",
		Type: func() types.Type {
			T := types.NewBuilder()
			return T.Func(T.String(), T.String()).Returns(T.App("Result", T.Int(), T.String())).Effects("FS")
		},
		Impl: func(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
			return effects.Call(ctx, "FS", "copyFile", args)
		},
		Metadata: &BuiltinMetadata{
			Description: "Stream-copy a file from src to dst, returning bytes copied",
			Params: []ParamDoc{
				{Name: "src", Description: "Source file path"},
				{Name: "dst", Description: "Destination file path (created or truncated, mode 0644)"},
			},
			Returns: "Result[int, string] - Ok(bytesCopied) or Err(message)",
			Examples: []Example{
				{Code: `_fs_copyFile("a.csv", "b.csv")`, Description: "Copies a.csv to b.csv and returns byte count"},
			},
			LongDesc:  "Copies using a 32 KiB buffer without loading the whole file into memory. Refuses directories, identical src/dst, protected destinations, and transfers exceeding FSMaxBytes. Respects AILANG_FS_SANDBOX for both paths.",
			SeeAlso:   []string{"_fs_renameResult", "_fs_writeFileResult"},
			Since:     "v1.8.0",
			Stability: StabilityExperimental,
			Tags:      []string{"fs", "copy", "file", "streaming"},
			Category:  "fs",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _fs_copyFile: %v", err))
	}

	// _fs_glob
	err = RegisterEffectBuiltin(BuiltinSpec{
		Module: "std/fs", Name: "_fs_glob", NumArgs: 1, IsPure: false, Effect: "FS",
		Type: func() types.Type {
			T := types.NewBuilder()
			return T.Func(T.String()).Returns(T.App("Result", T.List(T.String()), T.String())).Effects("FS")
		},
		Impl: func(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
			return effects.Call(ctx, "FS", "glob", args)
		},
		Metadata: &BuiltinMetadata{
			Description: "Find paths matching a glob pattern, sorted deterministically",
			Params:      []ParamDoc{{Name: "pattern", Description: "Glob pattern supporting *, ?, and [...]"}},
			Returns:     "Result[[string], string] - Ok(sorted matching paths) or Err(message)",
			Examples: []Example{
				{Code: `_fs_glob("src/*.ail")`, Description: "Returns sorted list of matching .ail files"},
			},
			LongDesc:  "Matches Go path.Match / filepath.Glob syntax (no **). When AILANG_FS_SANDBOX is active, walks the confined root handle segment-by-segment so escapes fail inside the kernel.",
			SeeAlso:   []string{"_fs_listDir"},
			Since:     "v1.8.0",
			Stability: StabilityExperimental,
			Tags:      []string{"fs", "glob", "pattern", "search"},
			Category:  "fs",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _fs_glob: %v", err))
	}

	// _fs_tempDir (unit-argument model)
	err = RegisterEffectBuiltin(BuiltinSpec{
		Module: "std/fs", Name: "_fs_tempDir", NumArgs: 1, IsPure: false, Effect: "FS",
		Type: func() types.Type {
			T := types.NewBuilder()
			return T.Func(T.Unit()).Returns(T.String()).Effects("FS")
		},
		Impl: func(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
			return effects.Call(ctx, "FS", "tempDir", args)
		},
		Metadata: &BuiltinMetadata{
			Description: "Return the directory for temporary files (sandbox root when sandboxed, else os.TempDir())",
			Params:      []ParamDoc{},
			Returns:     "string - path to temp directory",
			Examples: []Example{
				{Code: `_fs_tempDir()`, Description: "Returns os.TempDir() or active sandbox root"},
			},
			LongDesc:  "When AILANG_FS_SANDBOX is set, returns the cleaned sandbox root without mutating disk. Otherwise returns os.TempDir().",
			SeeAlso:   []string{"_fs_createTemp"},
			Since:     "v1.8.0",
			Stability: StabilityExperimental,
			Tags:      []string{"fs", "temp", "tmpdir"},
			Category:  "fs",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _fs_tempDir: %v", err))
	}

	// _fs_createTemp
	err = RegisterEffectBuiltin(BuiltinSpec{
		Module: "std/fs", Name: "_fs_createTemp", NumArgs: 2, IsPure: false, Effect: "FS",
		Type: func() types.Type {
			T := types.NewBuilder()
			return T.Func(T.String(), T.String()).Returns(T.App("Result", T.String(), T.String())).Effects("FS")
		},
		Impl: func(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
			return effects.Call(ctx, "FS", "createTemp", args)
		},
		Metadata: &BuiltinMetadata{
			Description: "Create a unique temporary file (mode 0600) and return its path",
			Params: []ParamDoc{
				{Name: "dir", Description: "Directory for the temp file (empty uses tempDir())"},
				{Name: "prefix", Description: "Filename prefix; optional '*' is replaced with random hex"},
			},
			Returns: "Result[string, string] - Ok(created path) or Err(message)",
			Examples: []Example{
				{Code: `_fs_createTemp("", "run-*.tmp")`, Description: "Creates a unique temp file and returns its path"},
			},
			LongDesc:  "Uses crypto/rand with O_CREATE|O_EXCL (mode 0600). Rejects path separators or '..' in prefix. Respects AILANG_FS_SANDBOX and fs_deny_write.",
			SeeAlso:   []string{"_fs_tempDir", "_fs_removeFileResult"},
			Since:     "v1.8.0",
			Stability: StabilityExperimental,
			Tags:      []string{"fs", "temp", "file", "unique"},
			Category:  "fs",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _fs_createTemp: %v", err))
	}

	// _fs_foldLinesStep
	err = RegisterEffectBuiltin(BuiltinSpec{
		Module: "std/fs", Name: "_fs_foldLinesStep", NumArgs: 3, IsPure: false, Effect: "FS",
		Type: func() types.Type {
			T := types.NewBuilder()
			a := T.Var("a")
			stepType := T.App("FoldStep", a)
			fn := T.Func(a, T.String()).Returns(stepType).Build()
			return T.Func(T.String(), a, fn).Returns(T.App("Result", a, T.String())).Effects("FS")
		},
		Impl: func(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
			return effects.Call(ctx, "FS", "foldLinesStep", args)
		},
		Metadata: &BuiltinMetadata{
			Description: "Stream a file line-by-line with early termination via FoldStep[a]",
			Params: []ParamDoc{
				{Name: "path", Description: "File path to stream"},
				{Name: "init", Description: "Initial accumulator value"},
				{Name: "step", Description: "Callback (acc, line) -> FoldStep[acc]"},
			},
			Returns: "Result[a, string] - Ok(final accumulator) or Err(message)",
			Examples: []Example{
				{Code: `_fs_foldLinesStep("big.log", 0, \n, line. if n >= 10 then Stop(n) else Continue(n + 1))`, Description: "Counts up to 10 lines without reading the entire file"},
			},
			LongDesc:  "Uses bufio.Reader.ReadString('\\n') so memory is O(longest line + accumulator) with no 64 KiB scanner limit. Strips trailing '\\n'/'\\r', replaces invalid UTF-8 with U+FFFD, and closes the file immediately on Stop(acc). Respects AILANG_FS_SANDBOX.",
			SeeAlso:   []string{"_fs_foldChunksStep", "_xml_parseFoldStep"},
			Since:     "v1.8.0",
			Stability: StabilityExperimental,
			Tags:      []string{"fs", "streaming", "lines", "fold", "bounded"},
			Category:  "fs",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _fs_foldLinesStep: %v", err))
	}

	// _fs_foldChunksStep
	err = RegisterEffectBuiltin(BuiltinSpec{
		Module: "std/fs", Name: "_fs_foldChunksStep", NumArgs: 4, IsPure: false, Effect: "FS",
		Type: func() types.Type {
			T := types.NewBuilder()
			a := T.Var("a")
			stepType := T.App("FoldStep", a)
			fn := T.Func(a, T.Bytes()).Returns(stepType).Build()
			return T.Func(T.String(), T.Int(), a, fn).Returns(T.App("Result", a, T.String())).Effects("FS")
		},
		Impl: func(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
			return effects.Call(ctx, "FS", "foldChunksStep", args)
		},
		Metadata: &BuiltinMetadata{
			Description: "Stream a file in fixed-size byte chunks with early termination via FoldStep[a]",
			Params: []ParamDoc{
				{Name: "path", Description: "File path to stream"},
				{Name: "chunkSize", Description: "Chunk size in bytes (1..67108864)"},
				{Name: "init", Description: "Initial accumulator value"},
				{Name: "step", Description: "Callback (acc, chunk) -> FoldStep[acc]"},
			},
			Returns: "Result[a, string] - Ok(final accumulator) or Err(message)",
			Examples: []Example{
				{Code: `_fs_foldChunksStep("big.bin", 65536, 0, \n, chunk. Continue(n + length(chunk)))`, Description: "Streams 64 KiB chunks without loading the whole file"},
			},
			LongDesc:  "Reads with io.ReadFull so every chunk except possibly the final one has exactly chunkSize bytes. Each chunk is copied into an immutable bytes value. Stops immediately on Stop(acc). Respects AILANG_FS_SANDBOX.",
			SeeAlso:   []string{"_fs_foldLinesStep", "_fs_readFileRaw"},
			Since:     "v1.8.0",
			Stability: StabilityExperimental,
			Tags:      []string{"fs", "streaming", "chunks", "bytes", "fold", "bounded"},
			Category:  "fs",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _fs_foldChunksStep: %v", err))
	}
}
