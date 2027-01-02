package builtins

import (
	"fmt"

	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/types"
)

// FS effect builtins for AILANG
// These provide filesystem operations with capability-based security

func init() {
	registerFS()
}

// ============================================================================
// FS Effect Builtins (_fs_readFile, _fs_readFileBytes, _fs_writeFile, _fs_writeFileBytes, _fs_exists)
// ============================================================================

func registerFS() {
	// _fs_readFile
	impl1 := func(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
		return effects.Call(ctx, "FS", "readFile", args)
	}
	type1 := func() types.Type {
		T := types.NewBuilder()
		return T.Func(T.String()).Returns(T.String()).Effects("FS")
	}
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module: "std/fs", Name: "_fs_readFile", NumArgs: 1, IsPure: false, Effect: "FS", Type: type1, Impl: impl1,

		Metadata: &BuiltinMetadata{
			Description: "Read entire file contents as a valid UTF-8 string",
			Params: []ParamDoc{
				{Name: "path", Description: "Path to file to read"},
			},
			Returns: "Valid UTF-8 string containing file contents (invalid UTF-8 replaced with U+FFFD)",
			Examples: []Example{
				{Code: `_fs_readFile("config.yaml")`, Description: "Reads config.yaml contents"},
			},
			LongDesc:  "Invalid UTF-8 byte sequences are replaced with U+FFFD; use _fs_readFileRaw (std/fs readFileRaw) for raw non-UTF-8 bytes. Respects AILANG_FS_SANDBOX environment variable for sandboxed execution.",
			SeeAlso:   []string{"_fs_readFileRaw", "_fs_writeFile", "_fs_exists"},
			Since:     "v0.2.0",
			Stability: StabilityStable,
			Tags:      []string{"fs", "file", "read", "io"},
			Category:  "fs",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _fs_readFile: %v", err))
	}

	// _fs_readFileBytes
	impl1b := func(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
		return effects.Call(ctx, "FS", "readFileBytes", args)
	}
	type1b := func() types.Type {
		T := types.NewBuilder()
		return T.Func(T.String()).Returns(
			T.App("Result", T.String(), T.String()),
		).Effects("FS")
	}
	err = RegisterEffectBuiltin(BuiltinSpec{
		Module: "std/fs", Name: "_fs_readFileBytes", NumArgs: 1, IsPure: false, Effect: "FS", Type: type1b, Impl: impl1b,

		Metadata: &BuiltinMetadata{
			Description: "Read entire file contents as a base64-encoded STRING (not bytes); use _fs_readFileRaw for raw bytes",
			Params: []ParamDoc{
				{Name: "path", Description: "Path to file to read"},
			},
			Returns: "Result[string, string] - Ok(base64 content) or Err(error message)",
			Examples: []Example{
				{Code: `_fs_readFileBytes("image.png")`, Description: "Returns Ok(base64-encoded content)"},
			},
			LongDesc:  "Reads binary file contents and returns them base64-encoded as text, so Ok holds a string, not bytes. Use _bytes_from_base64 to decode, or _fs_readFileRaw (std/fs readFileRaw) to get Result[bytes, string] directly. Respects AILANG_FS_SANDBOX.",
			SeeAlso:   []string{"_fs_readFileRaw", "_fs_readFile", "_bytes_from_base64", "_zip_readEntryBytes"},
			Since:     "v0.8.0",
			Stability: StabilityStable,
			Tags:      []string{"fs", "file", "read", "binary", "base64"},
			Category:  "fs",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _fs_readFileBytes: %v", err))
	}

	// _fs_writeFile
	impl2 := func(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
		return effects.Call(ctx, "FS", "writeFile", args)
	}
	type2 := func() types.Type {
		T := types.NewBuilder()
		return T.Func(T.String(), T.String()).Returns(T.Unit()).Effects("FS")
	}
	err = RegisterEffectBuiltin(BuiltinSpec{
		Module: "std/fs", Name: "_fs_writeFile", NumArgs: 2, IsPure: false, Effect: "FS", Type: type2, Impl: impl2,

		Metadata: &BuiltinMetadata{
			Description: "Write string content to a file (truncates if exists)",
			Params: []ParamDoc{
				{Name: "path", Description: "Path to file to write"},
				{Name: "content", Description: "String content to write"},
			},
			Returns: "Unit (no return value)",
			Examples: []Example{
				{Code: `_fs_writeFile("output.txt", "Hello, World!")`, Description: "Writes string to output.txt"},
			},
			LongDesc:  "Respects AILANG_FS_SANDBOX environment variable. File permissions: 0644 (owner: rw, group: r, others: r).",
			SeeAlso:   []string{"_fs_readFile"},
			Since:     "v0.2.0",
			Stability: StabilityStable,
			Tags:      []string{"fs", "file", "write", "io"},
			Category:  "fs",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _fs_writeFile: %v", err))
	}

	// _fs_writeFileBytes
	impl2b := func(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
		return effects.Call(ctx, "FS", "writeFileBytes", args)
	}
	type2b := func() types.Type {
		T := types.NewBuilder()
		return T.Func(T.String(), T.Bytes()).Returns(T.Unit()).Effects("FS")
	}
	err = RegisterEffectBuiltin(BuiltinSpec{
		Module: "std/fs", Name: "_fs_writeFileBytes", NumArgs: 2, IsPure: false, Effect: "FS", Type: type2b, Impl: impl2b,

		Metadata: &BuiltinMetadata{
			Description: "Write raw bytes to a file (truncates if exists)",
			Params: []ParamDoc{
				{Name: "path", Description: "Path to file to write"},
				{Name: "data", Description: "Bytes to write"},
			},
			Returns: "Unit (no return value)",
			Examples: []Example{
				{Code: `_fs_writeFileBytes("output.bin", _bytes_from_string("hello"))`, Description: "Writes bytes to output.bin"},
			},
			LongDesc:  "Writes raw byte data to disk. Use for binary files (PCM audio, images, WAV). Respects AILANG_FS_SANDBOX. File permissions: 0644.",
			SeeAlso:   []string{"_fs_readFileBytes", "_fs_writeFile", "_bytes_from_string"},
			Since:     "v0.8.2",
			Stability: StabilityStable,
			Tags:      []string{"fs", "file", "write", "binary", "bytes"},
			Category:  "fs",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _fs_writeFileBytes: %v", err))
	}

	// _fs_exists
	impl3 := func(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
		return effects.Call(ctx, "FS", "exists", args)
	}
	type3 := func() types.Type {
		T := types.NewBuilder()
		return T.Func(T.String()).Returns(T.Bool()).Effects("FS")
	}
	err = RegisterEffectBuiltin(BuiltinSpec{
		Module: "std/fs", Name: "_fs_exists", NumArgs: 1, IsPure: false, Effect: "FS", Type: type3, Impl: impl3,

		Metadata: &BuiltinMetadata{
			Description: "Check if file or directory exists",
			Params: []ParamDoc{
				{Name: "path", Description: "Path to check"},
			},
			Returns: "True if file/directory exists, false otherwise",
			Examples: []Example{
				{Code: `_fs_exists("/tmp")`, Description: "Returns true if /tmp exists"},
				{Code: `if _fs_exists("config.yaml") then _fs_readFile("config.yaml") else "default"`, Description: "Conditional file reading"},
			},
			LongDesc:  "Respects AILANG_FS_SANDBOX environment variable for sandboxed execution.",
			SeeAlso:   []string{"_fs_readFile", "_fs_writeFile"},
			Since:     "v0.3.25",
			Stability: StabilityStable,
			Tags:      []string{"fs", "file", "exists", "check"},
			Category:  "fs",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _fs_exists: %v", err))
	}

	// _fs_appendFile
	impl4 := func(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
		return effects.Call(ctx, "FS", "appendFile", args)
	}
	type4 := func() types.Type {
		T := types.NewBuilder()
		return T.Func(T.String(), T.String()).Returns(T.Unit()).Effects("FS")
	}
	err = RegisterEffectBuiltin(BuiltinSpec{
		Module: "std/fs", Name: "_fs_appendFile", NumArgs: 2, IsPure: false, Effect: "FS", Type: type4, Impl: impl4,

		Metadata: &BuiltinMetadata{
			Description: "Append string content to a file (creates if not exists)",
			Params: []ParamDoc{
				{Name: "path", Description: "Path to file to append to"},
				{Name: "content", Description: "String content to append"},
			},
			Returns: "Unit (no return value)",
			Examples: []Example{
				{Code: `_fs_appendFile("log.txt", "new line\n")`, Description: "Appends a line to log.txt"},
			},
			LongDesc:  "Appends to file without reading entire contents. O(1) per call. Respects AILANG_FS_SANDBOX. File permissions: 0644.",
			SeeAlso:   []string{"_fs_writeFile", "_fs_appendFileBytes"},
			Since:     "v0.8.0",
			Stability: StabilityStable,
			Tags:      []string{"fs", "file", "append", "io"},
			Category:  "fs",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _fs_appendFile: %v", err))
	}

	// _fs_appendFileBytes
	impl4b := func(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
		return effects.Call(ctx, "FS", "appendFileBytes", args)
	}
	type4b := func() types.Type {
		T := types.NewBuilder()
		return T.Func(T.String(), T.Bytes()).Returns(T.Unit()).Effects("FS")
	}
	err = RegisterEffectBuiltin(BuiltinSpec{
		Module: "std/fs", Name: "_fs_appendFileBytes", NumArgs: 2, IsPure: false, Effect: "FS", Type: type4b, Impl: impl4b,

		Metadata: &BuiltinMetadata{
			Description: "Append raw bytes to a file (creates if not exists)",
			Params: []ParamDoc{
				{Name: "path", Description: "Path to file to append to"},
				{Name: "data", Description: "Bytes to append"},
			},
			Returns: "Unit (no return value)",
			Examples: []Example{
				{Code: `_fs_appendFileBytes("output.pcm", pcmFrame)`, Description: "Appends PCM audio frame to file"},
			},
			LongDesc:  "Appends raw bytes without reading entire file. O(1) per call — ideal for streaming binary data to disk (e.g., PCM audio frames). Respects AILANG_FS_SANDBOX. File permissions: 0644.",
			SeeAlso:   []string{"_fs_writeFileBytes", "_fs_appendFile"},
			Since:     "v0.8.0",
			Stability: StabilityStable,
			Tags:      []string{"fs", "file", "append", "binary", "bytes", "streaming"},
			Category:  "fs",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _fs_appendFileBytes: %v", err))
	}

	// _fs_listDir — M-DOCPARSE-DX M3
	implListDir := func(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
		return effects.Call(ctx, "FS", "listDir", args)
	}
	typeListDir := func() types.Type {
		T := types.NewBuilder()
		return T.Func(T.String()).Returns(T.List(T.String())).Effects("FS")
	}
	err = RegisterEffectBuiltin(BuiltinSpec{
		Module: "std/fs", Name: "_fs_listDir", NumArgs: 1, IsPure: false, Effect: "FS", Type: typeListDir, Impl: implListDir,
		Metadata: &BuiltinMetadata{
			Description: "List directory entries sorted by name",
			Params: []ParamDoc{
				{Name: "path", Description: "Directory path to list"},
			},
			Returns:   "Sorted list of entry names (files and directories)",
			Examples:  []Example{{Code: `_fs_listDir("examples/")`, Description: "Returns sorted list of filenames"}},
			LongDesc:  "Uses os.ReadDir which returns entries sorted by name. Respects AILANG_FS_SANDBOX.",
			SeeAlso:   []string{"_fs_readFile", "_fs_exists"},
			Since:     "v0.9.3",
			Stability: StabilityStable,
			Tags:      []string{"fs", "directory", "list", "readdir"},
			Category:  "fs",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _fs_listDir: %v", err))
	}

	err = RegisterEffectBuiltin(BuiltinSpec{
		Module: "std/fs", Name: "_fs_listDirResult", NumArgs: 1, IsPure: false, Effect: "FS",
		Type: func() types.Type {
			T := types.NewBuilder()
			return T.Func(T.String()).Returns(T.App("Result", T.List(T.String()), T.String())).Effects("FS")
		},
		Impl: func(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
			return effects.Call(ctx, "FS", "listDirResult", args)
		},
		Metadata: &BuiltinMetadata{
			Description: "List sorted directory entry names and return read errors to the caller",
			Params:      []ParamDoc{{Name: "path", Description: "Directory to list"}},
			Returns:     "Result[[string], string] with Ok(names) or Err(message)",
			Examples:    []Example{{Code: `_fs_listDirResult("examples/")`, Description: "Returns sorted names in Ok"}},
			SeeAlso:     []string{"_fs_listDir", "_fs_readFileResult"},
			Since:       "v1.11.0",
			Stability:   StabilityExperimental,
			Tags:        []string{"fs", "directory", "list", "result"},
			Category:    "fs",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _fs_listDirResult: %v", err))
	}

	// _fs_mkdir
	implMkdir := func(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
		return effects.Call(ctx, "FS", "mkdir", args)
	}
	typeMkdir := func() types.Type {
		T := types.NewBuilder()
		return T.Func(T.String()).Returns(T.Unit()).Effects("FS")
	}
	err = RegisterEffectBuiltin(BuiltinSpec{
		Module: "std/fs", Name: "_fs_mkdir", NumArgs: 1, IsPure: false, Effect: "FS", Type: typeMkdir, Impl: implMkdir,
		Metadata: &BuiltinMetadata{
			Description: "Create a single directory (parent must exist)",
			Params: []ParamDoc{
				{Name: "path", Description: "Directory path to create"},
			},
			Returns: "Unit (no return value)",
			Examples: []Example{
				{Code: `_fs_mkdir("/tmp/mydir")`, Description: "Creates /tmp/mydir directory"},
			},
			LongDesc:  "Creates a single directory. Parent directories must already exist. Use _fs_mkdirAll for recursive creation. Directory permissions: 0755. Respects AILANG_FS_SANDBOX.",
			SeeAlso:   []string{"_fs_mkdirAll", "_fs_exists", "_fs_isDir"},
			Since:     "v0.9.13",
			Stability: StabilityStable,
			Tags:      []string{"fs", "directory", "create", "mkdir"},
			Category:  "fs",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _fs_mkdir: %v", err))
	}

	// _fs_mkdirAll
	implMkdirAll := func(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
		return effects.Call(ctx, "FS", "mkdirAll", args)
	}
	typeMkdirAll := func() types.Type {
		T := types.NewBuilder()
		return T.Func(T.String()).Returns(T.Unit()).Effects("FS")
	}
	err = RegisterEffectBuiltin(BuiltinSpec{
		Module: "std/fs", Name: "_fs_mkdirAll", NumArgs: 1, IsPure: false, Effect: "FS", Type: typeMkdirAll, Impl: implMkdirAll,
		Metadata: &BuiltinMetadata{
			Description: "Create a directory and all parent directories (mkdir -p)",
			Params: []ParamDoc{
				{Name: "path", Description: "Directory path to create (including parents)"},
			},
			Returns: "Unit (no return value)",
			Examples: []Example{
				{Code: `_fs_mkdirAll("/tmp/a/b/c")`, Description: "Creates /tmp/a/b/c and any missing parents"},
			},
			LongDesc:  "Creates a directory tree recursively, like mkdir -p. No error if directory already exists. Directory permissions: 0755. Respects AILANG_FS_SANDBOX.",
			SeeAlso:   []string{"_fs_mkdir", "_fs_exists", "_fs_isDir"},
			Since:     "v0.9.13",
			Stability: StabilityStable,
			Tags:      []string{"fs", "directory", "create", "mkdir", "recursive"},
			Category:  "fs",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _fs_mkdirAll: %v", err))
	}

	// _fs_isDir
	implIsDir := func(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
		return effects.Call(ctx, "FS", "isDir", args)
	}
	typeIsDir := func() types.Type {
		T := types.NewBuilder()
		return T.Func(T.String()).Returns(T.Bool()).Effects("FS")
	}
	err = RegisterEffectBuiltin(BuiltinSpec{
		Module: "std/fs", Name: "_fs_isDir", NumArgs: 1, IsPure: false, Effect: "FS", Type: typeIsDir, Impl: implIsDir,
		Metadata: &BuiltinMetadata{
			Description: "Check if path is a directory",
			Params: []ParamDoc{
				{Name: "path", Description: "Path to check"},
			},
			Returns: "True if path exists and is a directory, false otherwise",
			Examples: []Example{
				{Code: `_fs_isDir("/tmp")`, Description: "Returns true"},
				{Code: `_fs_isDir("/tmp/somefile.txt")`, Description: "Returns false (it's a file)"},
			},
			LongDesc:  "Returns false for non-existent paths (no error). Respects AILANG_FS_SANDBOX.",
			SeeAlso:   []string{"_fs_isFile", "_fs_exists"},
			Since:     "v0.9.13",
			Stability: StabilityStable,
			Tags:      []string{"fs", "directory", "check", "stat"},
			Category:  "fs",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _fs_isDir: %v", err))
	}

	// _fs_isFile
	implIsFile := func(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
		return effects.Call(ctx, "FS", "isFile", args)
	}
	typeIsFile := func() types.Type {
		T := types.NewBuilder()
		return T.Func(T.String()).Returns(T.Bool()).Effects("FS")
	}
	err = RegisterEffectBuiltin(BuiltinSpec{
		Module: "std/fs", Name: "_fs_isFile", NumArgs: 1, IsPure: false, Effect: "FS", Type: typeIsFile, Impl: implIsFile,
		Metadata: &BuiltinMetadata{
			Description: "Check if path is a regular file",
			Params: []ParamDoc{
				{Name: "path", Description: "Path to check"},
			},
			Returns: "True if path exists and is a regular file, false otherwise",
			Examples: []Example{
				{Code: `_fs_isFile("config.yaml")`, Description: "Returns true if config.yaml is a file"},
				{Code: `_fs_isFile("/tmp")`, Description: "Returns false (it's a directory)"},
			},
			LongDesc:  "Returns false for non-existent paths, directories, symlinks, etc. (no error). Respects AILANG_FS_SANDBOX.",
			SeeAlso:   []string{"_fs_isDir", "_fs_exists"},
			Since:     "v0.9.13",
			Stability: StabilityStable,
			Tags:      []string{"fs", "file", "check", "stat"},
			Category:  "fs",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _fs_isFile: %v", err))
	}

	// _fs_removeFile
	implRemoveFile := func(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
		return effects.Call(ctx, "FS", "removeFile", args)
	}
	typeRemoveFile := func() types.Type {
		T := types.NewBuilder()
		return T.Func(T.String()).Returns(T.Unit()).Effects("FS")
	}
	err = RegisterEffectBuiltin(BuiltinSpec{
		Module: "std/fs", Name: "_fs_removeFile", NumArgs: 1, IsPure: false, Effect: "FS", Type: typeRemoveFile, Impl: implRemoveFile,
		Metadata: &BuiltinMetadata{
			Description: "Remove a file or empty directory",
			Params: []ParamDoc{
				{Name: "path", Description: "Path to remove"},
			},
			Returns: "Unit (no return value)",
			Examples: []Example{
				{Code: `_fs_removeFile("/tmp/old.txt")`, Description: "Deletes old.txt"},
			},
			LongDesc:  "Removes a single file or empty directory. Fails if directory is not empty. Respects AILANG_FS_SANDBOX.",
			SeeAlso:   []string{"_fs_exists", "_fs_writeFile"},
			Since:     "v0.9.13",
			Stability: StabilityStable,
			Tags:      []string{"fs", "file", "delete", "remove"},
			Category:  "fs",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _fs_removeFile: %v", err))
	}

	// ========================================================================
	// M-AILANG-FS-RESULT (v0.16.0): Result-returning fs builtins
	// ========================================================================
	//
	// Each registration below mirrors its panicking twin but returns
	// Result[T, string] so agent runtimes can recover from syscall failures
	// (missing parent dir, permission denied, sandbox violation) without
	// crashing the agent process. See design_docs/planned/v0_16_0/
	// m-ailang-fs-result.md for context.

	// _fs_readFileResult
	implReadFileResult := func(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
		return effects.Call(ctx, "FS", "readFileResult", args)
	}
	typeReadFileResult := func() types.Type {
		T := types.NewBuilder()
		return T.Func(T.String()).Returns(
			T.App("Result", T.String(), T.String()),
		).Effects("FS")
	}
	err = RegisterEffectBuiltin(BuiltinSpec{
		Module: "std/fs", Name: "_fs_readFileResult", NumArgs: 1, IsPure: false, Effect: "FS",
		Type: typeReadFileResult, Impl: implReadFileResult,
		Metadata: &BuiltinMetadata{
			Description: "Read a file's contents as a UTF-8 string, returning Result instead of panicking on failure",
			Params: []ParamDoc{
				{Name: "path", Description: "Path to the file to read"},
			},
			Returns: "Result[string, string] - Ok(contents) on success, Err(message) on failure",
			Examples: []Example{
				{Code: `_fs_readFileResult("config.yaml")`, Description: "Returns Ok(contents) or Err(\"cannot read file: ...\")"},
			},
			LongDesc:  "Result-returning variant of _fs_readFile for agent runtimes that need to recover from missing/unreadable files without crashing. Invalid UTF-8 byte sequences are replaced with U+FFFD; use _fs_readFileRaw (std/fs readFileRaw) for raw non-UTF-8 bytes. Respects AILANG_FS_SANDBOX.",
			SeeAlso:   []string{"_fs_readFile", "_fs_readFileRaw", "_fs_readFileBytes", "_fs_writeFileResult"},
			Since:     "v0.16.0",
			Stability: StabilityStable,
			Tags:      []string{"fs", "file", "read", "result", "safe"},
			Category:  "fs",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _fs_readFileResult: %v", err))
	}

	// _fs_writeFileResult
	implWriteFileResult := func(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
		return effects.Call(ctx, "FS", "writeFileResult", args)
	}
	typeWriteFileResult := func() types.Type {
		T := types.NewBuilder()
		return T.Func(T.String(), T.String()).Returns(
			T.App("Result", T.Unit(), T.String()),
		).Effects("FS")
	}
	err = RegisterEffectBuiltin(BuiltinSpec{
		Module: "std/fs", Name: "_fs_writeFileResult", NumArgs: 2, IsPure: false, Effect: "FS",
		Type: typeWriteFileResult, Impl: implWriteFileResult,
		Metadata: &BuiltinMetadata{
			Description: "Write string content to a file, returning Result instead of panicking on failure",
			Params: []ParamDoc{
				{Name: "path", Description: "Path to the file to write"},
				{Name: "content", Description: "String content to write"},
			},
			Returns: "Result[(), string] - Ok(()) on success, Err(message) on failure",
			Examples: []Example{
				{Code: `_fs_writeFileResult("output.txt", "hello")`, Description: "Returns Ok(()) or Err(\"cannot write file: ...\")"},
			},
			LongDesc:  "Result-returning variant of _fs_writeFile. Returns Err on missing parent dir, permission denied, sandbox violation, etc. instead of escaping as a runtime panic. File permissions: 0644.",
			SeeAlso:   []string{"_fs_writeFile", "_fs_writeFileBytes", "_fs_readFileResult", "_fs_mkdirAllResult"},
			Since:     "v0.16.0",
			Stability: StabilityStable,
			Tags:      []string{"fs", "file", "write", "result", "safe"},
			Category:  "fs",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _fs_writeFileResult: %v", err))
	}

	// _fs_appendFileResult
	implAppendFileResult := func(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
		return effects.Call(ctx, "FS", "appendFileResult", args)
	}
	typeAppendFileResult := func() types.Type {
		T := types.NewBuilder()
		return T.Func(T.String(), T.String()).Returns(
			T.App("Result", T.Unit(), T.String()),
		).Effects("FS")
	}
	err = RegisterEffectBuiltin(BuiltinSpec{
		Module: "std/fs", Name: "_fs_appendFileResult", NumArgs: 2, IsPure: false, Effect: "FS",
		Type: typeAppendFileResult, Impl: implAppendFileResult,
		Metadata: &BuiltinMetadata{
			Description: "Append string content to a file, returning Result instead of panicking on failure",
			Params: []ParamDoc{
				{Name: "path", Description: "Path to the file to append to"},
				{Name: "content", Description: "String content to append"},
			},
			Returns: "Result[(), string] - Ok(()) on success, Err(message) on failure",
			Examples: []Example{
				{Code: `_fs_appendFileResult("log.txt", "new entry\n")`, Description: "Returns Ok(()) or Err(\"cannot append to file: ...\")"},
			},
			LongDesc:  "Result-returning variant of _fs_appendFile. Creates the file with 0644 permissions if it doesn't exist. Returns Err on permission denied, sandbox violation, etc.",
			SeeAlso:   []string{"_fs_appendFile", "_fs_writeFileResult"},
			Since:     "v0.16.0",
			Stability: StabilityStable,
			Tags:      []string{"fs", "file", "append", "result", "safe"},
			Category:  "fs",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _fs_appendFileResult: %v", err))
	}

	// _fs_removeFileResult
	implRemoveFileResult := func(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
		return effects.Call(ctx, "FS", "removeFileResult", args)
	}
	typeRemoveFileResult := func() types.Type {
		T := types.NewBuilder()
		return T.Func(T.String()).Returns(
			T.App("Result", T.Unit(), T.String()),
		).Effects("FS")
	}
	err = RegisterEffectBuiltin(BuiltinSpec{
		Module: "std/fs", Name: "_fs_removeFileResult", NumArgs: 1, IsPure: false, Effect: "FS",
		Type: typeRemoveFileResult, Impl: implRemoveFileResult,
		Metadata: &BuiltinMetadata{
			Description: "Remove a file or empty directory, returning Result instead of panicking on failure",
			Params: []ParamDoc{
				{Name: "path", Description: "Path to remove"},
			},
			Returns: "Result[(), string] - Ok(()) on success, Err(message) on failure",
			Examples: []Example{
				{Code: `_fs_removeFileResult("/tmp/old.txt")`, Description: "Returns Ok(()) or Err(\"cannot remove file: ...\")"},
			},
			LongDesc:  "Result-returning variant of _fs_removeFile. Returns Err if the file doesn't exist, directory not empty, permission denied, etc.",
			SeeAlso:   []string{"_fs_removeFile", "_fs_exists"},
			Since:     "v0.16.0",
			Stability: StabilityStable,
			Tags:      []string{"fs", "file", "remove", "result", "safe"},
			Category:  "fs",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _fs_removeFileResult: %v", err))
	}

	// _fs_mkdirAllResult
	implMkdirAllResult := func(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
		return effects.Call(ctx, "FS", "mkdirAllResult", args)
	}
	typeMkdirAllResult := func() types.Type {
		T := types.NewBuilder()
		return T.Func(T.String()).Returns(
			T.App("Result", T.Unit(), T.String()),
		).Effects("FS")
	}
	err = RegisterEffectBuiltin(BuiltinSpec{
		Module: "std/fs", Name: "_fs_mkdirAllResult", NumArgs: 1, IsPure: false, Effect: "FS",
		Type: typeMkdirAllResult, Impl: implMkdirAllResult,
		Metadata: &BuiltinMetadata{
			Description: "Create a directory and all parent directories, returning Result instead of panicking on failure",
			Params: []ParamDoc{
				{Name: "path", Description: "Directory path to create"},
			},
			Returns: "Result[(), string] - Ok(()) on success, Err(message) on failure",
			Examples: []Example{
				{Code: `_fs_mkdirAllResult("a/b/c")`, Description: "Creates a/, a/b/, a/b/c/. Returns Ok(()) or Err(\"cannot create directory: ...\")"},
			},
			LongDesc:  "Result-returning variant of _fs_mkdirAll. No-op if the directory already exists. Returns Err on permission denied, name conflict with existing file, sandbox violation, etc. Directory permissions: 0755.",
			SeeAlso:   []string{"_fs_mkdir", "_fs_mkdirAll"},
			Since:     "v0.16.0",
			Stability: StabilityStable,
			Tags:      []string{"fs", "directory", "mkdir", "result", "safe"},
			Category:  "fs",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _fs_mkdirAllResult: %v", err))
	}

	// _fs_mkdirResult — single directory, Err on exists: the try-lock primitive
	err = RegisterEffectBuiltin(BuiltinSpec{
		Module: "std/fs", Name: "_fs_mkdirResult", NumArgs: 1, IsPure: false, Effect: "FS",
		Type: typeMkdirAllResult,
		Impl: func(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
			return effects.Call(ctx, "FS", "mkdirResult", args)
		},
		Metadata: &BuiltinMetadata{
			Description: "Create one directory, returning Err if it already exists (atomic try-lock)",
			Params:      []ParamDoc{{Name: "path", Description: "Directory to create; parent must exist"}},
			Returns:     "Result[(), string] - Ok(()) if created, Err(message) if it exists or cannot be created",
			Examples: []Example{
				{Code: `_fs_mkdirResult("rig.lock.d")`, Description: "Ok(()) for exactly one concurrent caller; the rest get Err(\"cannot create directory: ... file exists\")"},
			},
			LongDesc:  "Result-returning variant of _fs_mkdir. Unlike _fs_mkdirAllResult, an existing directory is an Err — which is what makes it usable as a lock: mkdir is atomic on every platform, so exactly one of N concurrent callers gets Ok.",
			SeeAlso:   []string{"_fs_mkdir", "_fs_mkdirAllResult", "_fs_removeDirResult"},
			Since:     "v0.38.0",
			Stability: StabilityStable,
			Tags:      []string{"fs", "directory", "mkdir", "result", "lock"},
			Category:  "fs",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _fs_mkdirResult: %v", err))
	}

	// _fs_removeDirResult — empty directory only: the lock release
	err = RegisterEffectBuiltin(BuiltinSpec{
		Module: "std/fs", Name: "_fs_removeDirResult", NumArgs: 1, IsPure: false, Effect: "FS",
		Type: typeMkdirAllResult,
		Impl: func(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
			return effects.Call(ctx, "FS", "removeDirResult", args)
		},
		Metadata: &BuiltinMetadata{
			Description: "Remove an empty directory, returning Result; never recursive",
			Params:      []ParamDoc{{Name: "path", Description: "Directory to remove; must be empty"}},
			Returns:     "Result[(), string] - Ok(()) if removed, Err(message) if missing, non-empty, or not a directory",
			Examples: []Example{
				{Code: `_fs_removeDirResult("rig.lock.d")`, Description: "Releases a mkdir-based lock"},
			},
			SeeAlso:   []string{"_fs_mkdirResult", "_fs_removeFileResult"},
			Since:     "v0.38.0",
			Stability: StabilityStable,
			Tags:      []string{"fs", "directory", "remove", "result", "lock"},
			Category:  "fs",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _fs_removeDirResult: %v", err))
	}

	// _fs_rename
	implRename := func(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
		return effects.Call(ctx, "FS", "renameFile", args)
	}
	typeRename := func() types.Type {
		T := types.NewBuilder()
		return T.Func(T.String(), T.String()).Returns(T.Unit()).Effects("FS")
	}
	err = RegisterEffectBuiltin(BuiltinSpec{
		Module: "std/fs", Name: "_fs_rename", NumArgs: 2, IsPure: false, Effect: "FS", Type: typeRename, Impl: implRename,
		Metadata: &BuiltinMetadata{
			Description: "Atomically rename (move) a file or directory on the same filesystem",
			Params: []ParamDoc{
				{Name: "oldPath", Description: "Current path of the file or directory"},
				{Name: "newPath", Description: "Destination path"},
			},
			Returns: "Unit (no return value)",
			Examples: []Example{
				{Code: `_fs_rename("run.json.tmp", "run.json")`, Description: "Atomically publishes run.json"},
			},
			LongDesc:  "Atomic on POSIX: readers of newPath see either the old or the new file, never a partial one. On non-Unix platforms Go documents Rename as non-atomic — treat as best-effort replacement. Cross-filesystem renames surface an EXDEV error (no copy fallback). Respects AILANG_FS_SANDBOX: BOTH paths must stay inside the sandbox.",
			SeeAlso:   []string{"_fs_renameResult", "_fs_writeFile", "_fs_removeFile"},
			Since:     "v0.35.0",
			Stability: StabilityStable,
			Tags:      []string{"fs", "file", "rename", "move", "atomic", "publish"},
			Category:  "fs",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _fs_rename: %v", err))
	}

	// _fs_renameResult
	implRenameResult := func(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
		return effects.Call(ctx, "FS", "renameFileResult", args)
	}
	typeRenameResult := func() types.Type {
		T := types.NewBuilder()
		return T.Func(T.String(), T.String()).Returns(
			T.App("Result", T.Unit(), T.String()),
		).Effects("FS")
	}
	err = RegisterEffectBuiltin(BuiltinSpec{
		Module: "std/fs", Name: "_fs_renameResult", NumArgs: 2, IsPure: false, Effect: "FS",
		Type: typeRenameResult, Impl: implRenameResult,
		Metadata: &BuiltinMetadata{
			Description: "Atomically rename (move) a file or directory, returning Result instead of panicking on failure",
			Params: []ParamDoc{
				{Name: "oldPath", Description: "Current path of the file or directory"},
				{Name: "newPath", Description: "Destination path"},
			},
			Returns: "Result[(), string] - Ok(()) on success, Err(message) on failure",
			Examples: []Example{
				{Code: `_fs_renameResult("run.json.tmp", "run.json")`, Description: "Returns Ok(()) or Err(\"cannot rename file: ...\")"},
			},
			LongDesc:  "Result-returning variant of _fs_rename. Atomic on POSIX (see _fs_rename for platform caveats). Returns Err if the source doesn't exist, paths escape the AILANG_FS_SANDBOX, or the rename crosses filesystems (EXDEV) — never a copy fallback.",
			SeeAlso:   []string{"_fs_rename", "_fs_writeFileResult", "_fs_removeFileResult"},
			Since:     "v0.35.0",
			Stability: StabilityStable,
			Tags:      []string{"fs", "file", "rename", "move", "atomic", "result", "safe"},
			Category:  "fs",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _fs_renameResult: %v", err))
	}
}
