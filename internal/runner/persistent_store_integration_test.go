package runner

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/platform/sharedmem"
)

func TestPersistentStoreAcrossProcesses(t *testing.T) {
	if name := os.Getenv("AILANG_TEST_PSS_FIXTURE"); name != "" {
		sharedmem.Register()
		path := os.Getenv("AILANG_TEST_PSS_DB")
		want := "Stored planet-3"
		if name == "persistent_semantic_query" {
			want = "1 SimHash hit, 1 embedding hit"
		}
		checkPersistentFixture(t, Options{
			SharedMemDB: path, SharedIndexDB: path, Embedder: fixtureEmbedder{},
			EmbedProvider: "fixture", EmbedCacheTTL: time.Hour,
			Caps: "AI,IO,SharedMem,SharedIndex", Quiet: true,
		}, name, want)
		return
	}
	bin, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "store.db")
	for _, name := range []string{"persistent_semantic_store", "persistent_semantic_query"} {
		cmd := exec.CommandContext(t.Context(), bin, "-test.run=^TestPersistentStoreAcrossProcesses$")
		cmd.Dir = repoRootForM4Test(t)
		cmd.Env = append(os.Environ(), "AILANG_TEST_PSS_FIXTURE="+name, "AILANG_TEST_PSS_DB="+path)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s: %v\n%s", name, err, strings.TrimSpace(string(out)))
		}
	}
}
