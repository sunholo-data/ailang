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
	"__zip_listEntries", "__zip_readEntry", "__zip_readEntryBytes",
	"__zip_createArchive", "__zip_createArchiveWithBytes",
	// M-VM-DEFAULT: the built-ins that sent most package code to the evaluator.
	// Append-only, indices 56..63.
	"__env_getEnv", "__clock_sleep", "__net_httpRequest", "__net_httpRequestBytes",
	"__debug_log", "__debug_check", "__clock_now", "__env_hasEnv",
	// M-VM-FULL-COVERAGE, package A: every other effect built-in whose argument
	// and result types convert. Append-only, indices 64..119.
	// std/rand.
	"__rand_int", "__rand_float", "__rand_bool",
	"__rand_seed", "__uuid4",
	// std/env and std/package.
	"__env_getPid", "__pkg_asset_path",
	// std/tar and std/gzip.
	"__tar_listEntries", "__tar_readEntry", "__tar_readEntryBytes",
	"__tar_extractAll", "__tar_readFromGzip", "__tar_readFromGzipBytes",
	"__gzip_decompressFile",
	// std/trace and std/game.
	"__trace_span_start", "__trace_span_end", "__trace_event",
	"__trace_emit", "__game_delta_time", "__game_total_time",
	"__game_frame_count",
	// std/sharedmem and std/sharedindex.
	"__sharedmem_get", "__sharedmem_put", "__sharedmem_delete",
	"__sharedmem_keys", "__sharedindex_upsert", "__sharedindex_upsert_emb",
	"__sharedindex_delete", "__sharedindex_find_simhash", "__sharedindex_find_by_embedding",
	"__sharedindex_entry_count", "__sharedindex_namespaces",
	// std/cognition.
	"__msg_send", "__msg_send_result", "__msg_recv",
	"__msg_recv_result", "__cog_drain",
	// std/ai: the calls whose arguments are strings and plain records.
	"__ai_call", "__ai_call_result", "__ai_call_json",
	"__ai_call_json_result", "__ai_call_json_simple", "__ai_call_json_simple_result",
	"__ai_call_image", "__ai_call_image_base64", "__ai_call_image_base64_result",
	"__ai_call_image_with_refs", "__ai_call_image_base64_with_refs", "__ai_call_image_base64_with_refs_result",
	"__ai_call_speech", "__ai_call_speech_with_usage", "__ai_call_stream",
	// std/embedding.
	"__ollama_embed", "__ollama_embed_result", "__ollama_embed_media",
	"__ollama_embed_media_result",
	// M-VM-FULL-COVERAGE, package F. The two subscribe functions keep their
	// handler, which only __cog_drain calls.
	"__dom_apply_patch", "__dom_apply_batch",
	"__dom_apply_patch_result", "__dom_apply_batch_result",
	"__dom_subscribe", "__msg_subscribe", "__sharedmem_cas",
	"__zip_xml_scanFold", "__zip_xml_scanFoldStep",
	// M-VM-FULL-COVERAGE, package D: the rest of std/stream and std/stream/bridge.
	"__stream_connect", "__stream_send", "__stream_transmit_binary",
	"__stream_onEvent", "__stream_runEventLoop", "__stream_close",
	"__stream_status", "__stream_sse_connect", "__stream_sse_post",
	"__stream_ndjson_post", "__stream_httpStreamPost", "__stream_sseResponse",
	"__stream_source_of_conn", "__stream_async_read_stdin_lines", "__stream_select_events",
	"__stream_select_events_with", "__stream_bridge",
	// M-VM-FULL-COVERAGE, package E: AI steps, streams and media, HTTP with options,
	// secrets and web.
	"__ai_step", "__ai_step_with_cache", "__ai_step_with_options",
	"__ai_step_with_usage", "__ai_step_with_stream", "__ai_step_with_stream_recorded",
	"__ai_step_with_stream_options", "__ai_step_with_stream_options_recorded", "__ai_call_media_result",
	"__ai_stream_call", "__net_httpRequestWith", "__net_httpRequestBytesWith",
	"__secret_read", "__web_fetch", "__web_search",
	// M-AI-PACKAGE-BACKED-PROVIDERS (M1/M2): append-only.
	"__stream_select_events_fold",
	"__ai_transport_post_json", "__ai_transport_post_sse_fold", "__ai_transport_report_usage",
	// Core-4: std/fs metadata, copy, glob, temp files & streaming folds
	"__fs_stat", "__fs_copyFile", "__fs_glob", "__fs_tempDir",
	"__fs_createTemp", "__fs_foldLinesStep", "__fs_foldChunksStep",
	// Core-6: std/rand.randomBytes
	"__rand_bytes",
	"__fs_listDirResult",
}
