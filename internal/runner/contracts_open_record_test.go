package runner

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// TestRun_OpenRecordContractRuntime verifies #2334 end-to-end under
// --verify-contracts on the evaluator: an open-record parameter with
// `requires { p.n >= 0 }` and `ensures { result >= 0 || true }` compiles,
// passes when p.n >= 0, and fails when p.n < 0.
func TestRun_OpenRecordContractRuntime(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)

	cases := []struct {
		name string
		n    string
		want int
	}{
		{"passes", "3", 0},
		{"violates_requires", "-1", 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "k7.ail")
			src := "module k7\n" +
				"export func apr(p: {n: int | r}, f: (int) -> int ! {e}) -> int ! {e}\n" +
				"  requires { p.n >= 0 }\n" +
				"  ensures { result >= 0 || true }\n" +
				"{ f(p.n) }\n" +
				"export func main() -> () ! {IO} = println(show(apr({n: " + tc.n + ", z: \"q\"}, \\k. k + 1)))\n"
			if err := os.WriteFile(file, []byte(src), 0o600); err != nil {
				t.Fatal(err)
			}
			got := Run(context.Background(), Options{
				Filename:        file,
				Entry:           "main",
				ArgsJSON:        "null",
				Caps:            "IO",
				VerifyContracts: true,
				Quiet:           true,
			})
			if got != tc.want {
				t.Fatalf("Run exit = %d, want %d", got, tc.want)
			}
		})
	}
}
