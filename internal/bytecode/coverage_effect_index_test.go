package bytecode

import (
	"slices"
	"strings"
	"testing"
)

// Compiled images address effect builtins by index, so this block must keep its
// place and its order.
func TestCoverageEffectBuiltinIndices(t *testing.T) {
	want := strings.Fields(`
		__rand_int __rand_float __rand_bool __rand_seed __uuid4 __env_getPid __pkg_asset_path
		__tar_listEntries __tar_readEntry __tar_readEntryBytes __tar_extractAll __tar_readFromGzip
		__tar_readFromGzipBytes __gzip_decompressFile __trace_span_start __trace_span_end __trace_event
		__trace_emit __game_delta_time __game_total_time __game_frame_count __sharedmem_get
		__sharedmem_put __sharedmem_delete __sharedmem_keys __sharedindex_upsert
		__sharedindex_upsert_emb __sharedindex_delete __sharedindex_find_simhash
		__sharedindex_find_by_embedding __sharedindex_entry_count __sharedindex_namespaces __msg_send
		__msg_send_result __msg_recv __msg_recv_result __cog_drain __ai_call __ai_call_result
		__ai_call_json __ai_call_json_result __ai_call_json_simple __ai_call_json_simple_result
		__ai_call_image __ai_call_image_base64 __ai_call_image_base64_result __ai_call_image_with_refs
		__ai_call_image_base64_with_refs __ai_call_image_base64_with_refs_result __ai_call_speech
		__ai_call_speech_with_usage __ai_call_stream __ollama_embed __ollama_embed_result
		__ollama_embed_media __ollama_embed_media_result
		__dom_apply_patch __dom_apply_batch __dom_apply_patch_result __dom_apply_batch_result
		__dom_subscribe __msg_subscribe __sharedmem_cas __zip_xml_scanFold __zip_xml_scanFoldStep
		__stream_connect __stream_send __stream_transmit_binary __stream_onEvent
		__stream_runEventLoop __stream_close __stream_status __stream_sse_connect __stream_sse_post
		__stream_ndjson_post __stream_httpStreamPost __stream_sseResponse __stream_source_of_conn
		__stream_async_read_stdin_lines __stream_select_events __stream_select_events_with
		__stream_bridge
		__ai_step __ai_step_with_cache __ai_step_with_options __ai_step_with_usage
		__ai_step_with_stream __ai_step_with_stream_recorded __ai_step_with_stream_options
		__ai_step_with_stream_options_recorded __ai_call_media_result __ai_stream_call
		__net_httpRequestWith __net_httpRequestBytesWith __secret_read __web_fetch __web_search`)
	const base = 64
	if len(EffectBuiltinNames) < base+len(want) || !slices.Equal(EffectBuiltinNames[base:base+len(want)], want) {
		t.Fatalf("EffectBuiltinNames[%d:] changed:\n got %q\nwant %q", base, EffectBuiltinNames[base:], want)
	}
}
