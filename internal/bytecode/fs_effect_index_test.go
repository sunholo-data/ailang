package bytecode

import "testing"

func TestFSEffectBuiltinIndices(t *testing.T) {
	want := []string{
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
	}
	const base = 26
	if len(EffectBuiltinNames) < base+len(want) {
		t.Fatalf("EffectBuiltinNames len=%d, want at least %d", len(EffectBuiltinNames), base+len(want))
	}
	for i, name := range want {
		if got := EffectBuiltinNames[base+i]; got != name {
			t.Fatalf("EffectBuiltinNames[%d] = %q, want %q", base+i, got, name)
		}
	}
}
