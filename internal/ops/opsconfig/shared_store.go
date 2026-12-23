package opsconfig

const (
	EnvSharedMemDB   = "AILANG_SHAREDMEM_DB"
	EnvSharedIndexDB = "AILANG_SHAREDINDEX_DB"
)

var sharedStoreVars = []Var{
	{EnvSharedMemDB, "", AreaEmbed, "SQLite SharedMem path for ailang run outside policy."},
	{EnvSharedIndexDB, "", AreaEmbed, "SQLite SharedIndex path for ailang run outside policy."},
}

func SharedMemDB() string   { return get(EnvSharedMemDB) }
func SharedIndexDB() string { return get(EnvSharedIndexDB) }
