package bytecode

// EffectBuiltinNames is an explicit supported set, independent of pure builtin
// adaptation. All calls use the host's capability/budget/trace dispatch.
var EffectBuiltinNames = []string{
	"__io_print", "__io_println", "__io_readLine", "__io_readLineOpt",
	"__io_writeBytes", "__io_flush", "__io_printErr", "__io_eprintln", "__io_exit",
	"__terminal_info", "__terminal_withTerminal", "__terminal_readEvent",
	// The demo selects its explicit adapter using command-line arguments.
	"__env_getArgs",
	// Append only: persisted bytecode uses these explicit numeric indices.
	"__process_spawn_process", "__process_write_stdin", "__process_close_stdin",
	"__process_cancel", "__stream_async_exec_process", "__stream_cancel_process_source",
	"__process_spawn_result",
	"__ai_embed",
	"__ai_embed_batch",
	"__process_exec",
	"__process_exec_with",
	"__stream_async_exec_process_lines", "__stream_async_exec_process_stream",
	// std/fs family (#2734): append-only, indices 26..49.
	"__fs_readFile", "__fs_writeFile",
	"__fs_readFileBytes", "__fs_readFileRaw",
	"__fs_writeFileBytes", "__fs_writeFileBytesResult",
	"__fs_appendFile", "__fs_appendFileBytes", "__fs_appendFileResult",
	"__fs_exists", "__fs_listDir",
	"__fs_mkdir", "__fs_mkdirAll", "__fs_mkdirAllResult", "__fs_mkdirResult",
	"__fs_isDir", "__fs_isFile",
	"__fs_removeFile", "__fs_removeFileResult", "__fs_removeDirResult",
	"__fs_rename", "__fs_renameResult",
	"__fs_readFileResult", "__fs_writeFileResult",
	"__process_timeout_ns",
	// std/zip FS-effect builtins: append-only, indices 51..55.
	// Excludes _zip_xml_scanFold and _zip_xml_scanFoldStep (require FnCallerN).
	"__zip_listEntries", "__zip_readEntry", "__zip_readEntryBytes",
	"__zip_createArchive", "__zip_createArchiveWithBytes",
	// M-VM-DEFAULT: the built-ins that sent most package code to the evaluator.
	// Append-only, indices 56..63.
	"__env_getEnv", "__clock_sleep", "__net_httpRequest", "__net_httpRequestBytes",
	"__debug_log", "__debug_check", "__clock_now", "__env_hasEnv",
}
