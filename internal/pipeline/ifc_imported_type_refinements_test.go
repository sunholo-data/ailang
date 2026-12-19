package pipeline

import (
	"os"
	"strings"
	"testing"
)

// #2628: a {not ℓ} refinement written on a field of an imported declared type
// must bind the importer's parameter and reject values carrying ℓ identically
// to the same refinement on a local type declaration.

const ifcRefLib = `module lib
export type Req = {body: string{not Secret}, title: string}
export type Wrap = Safe(string{not Secret}) | Raw(string)
export type SafeStr = string{not Secret}
export type Box[a] = {v: a, safe: string{not Secret}}
export type Handler = (string{not Secret}) -> string
export func mkReq() -> Req = {body: "ok", title: "t"}
`

const ifcRefMid = `module mid
import lib (Req)
export type Outer = {r: Req, n: int}
export type ReqAlias = Req
`

const ifcRefFacade = `module facade
export import lib (Req)
`

const ifcRefSrc = `func sec(s: string) -> string<Secret> = s
func pub(s: string) -> string<Public> = s
`

func ifcRefFixture(t *testing.T, app string) {
	t.Helper()
	t.Chdir(t.TempDir())
	t.Setenv("AILANG_NO_CACHE", "1")
	t.Setenv("AILANG_STDLIB_PATH", "")
	for name, src := range map[string]string{
		"lib.ail":    ifcRefLib,
		"mid.ail":    ifcRefMid,
		"facade.ail": ifcRefFacade,
		"app.ail":    "module app\n" + app + "\n",
	} {
		if err := os.WriteFile(name, []byte(src), 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestIFCImportedTypeRefinements(t *testing.T) {
	rows := []ifcXRow{
		{
			name: "imported record field refinement rejects Secret",
			app: "import lib (Req)\n" + ifcRefSrc + `func take(r: Req) -> string = r.body
export func main() -> string = take({body: sec("x"), title: "t"})`,
			want: "not Secret",
		},
		{
			name: "same-module record field refinement rejects Secret (control)",
			app: ifcRefSrc + `type Req = {body: string{not Secret}, title: string}
func take(r: Req) -> string = r.body
export func main() -> string = take({body: sec("x"), title: "t"})`,
			want: "not Secret",
		},
		{
			name: "imported record field refinement accepts Public",
			app: "import lib (Req)\n" + ifcRefSrc + `func take(r: Req) -> string = r.body
export func main() -> string = take({body: pub("x"), title: "t"})`,
		},
		{
			name: "imported record unrefined sibling accepts Secret",
			app: "import lib (Req)\n" + ifcRefSrc + `func take(r: Req) -> string = r.title
export func main() -> string = take({body: "ok", title: sec("x")})`,
		},
		{
			name: "imported ADT constructor field refinement rejects Secret",
			app: "import lib (Wrap, Safe, Raw)\n" + ifcRefSrc + `func take(w: Wrap) -> int = 0
export func main() -> int = take(Safe(sec("x")))`,
			want: "not Secret",
		},
		{
			name: "imported ADT unrefined constructor accepts Secret",
			app: "import lib (Wrap, Safe, Raw)\n" + ifcRefSrc + `func take(w: Wrap) -> int = 0
export func main() -> int = take(Raw(sec("x")))`,
		},
		{
			name: "imported ADT refined constructor accepts Public",
			app: "import lib (Wrap, Safe, Raw)\n" + ifcRefSrc + `func take(w: Wrap) -> int = 0
export func main() -> int = take(Safe(pub("x")))`,
		},
		{
			name: "imported alias refinement rejects Secret",
			app: "import lib (SafeStr)\n" + ifcRefSrc + `func take(s: SafeStr) -> string = s
export func main() -> string = take(sec("x"))`,
			want: "not Secret",
		},
		{
			name: "imported generic record refinement rejects Secret",
			app: "import lib (Box)\n" + ifcRefSrc + `func take(b: Box[int]) -> string = b.safe
export func main() -> string = take({v: 1, safe: sec("x")})`,
			want: "not Secret",
		},
		{
			name: "imported function type parameter refinement rejects Secret",
			app:  "import lib (Handler)\n" + ifcRefSrc + `export func run(h: Handler) -> string = h(sec("x"))`,
			want: "not Secret",
		},
		{
			name: "imported function type parameter refinement accepts Public",
			app:  "import lib (Handler)\n" + ifcRefSrc + `export func run(h: Handler) -> string = h(pub("x"))`,
		},
		{
			name: "refinement through unlabelled mid module rejects Secret",
			app: "import mid (Outer)\n" + ifcRefSrc + `func take(o: Outer) -> string = o.r.body
export func main() -> string = take({r: {body: sec("x"), title: "t"}, n: 1})`,
			want: "not Secret",
		},
		{
			name: "refinement through facade re-export rejects Secret",
			app: "import facade (Req)\n" + ifcRefSrc + `func take(r: Req) -> string = r.body
export func main() -> string = take({body: sec("x"), title: "t"})`,
			want: "not Secret",
		},
		{
			name: "local declaration shadows imported refined type",
			app: "import lib (mkReq)\n" + ifcRefSrc + `type Req = {body: string, title: string}
func take(r: Req) -> string = r.body
export func main() -> string = take({body: sec("x"), title: "t"})`,
		},
	}

	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			ifcRefFixture(t, row.app)
			_, err := Run(Config{Mode: ModeCheck}, Source{Filename: "app.ail"})
			if row.want == "" {
				if err != nil {
					t.Fatalf("clean control rejected: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("Secret value reached imported {not Secret} parameter; want IFC error containing %q", row.want)
			}
			if msg := err.Error(); !strings.Contains(msg, "information-flow violation") || !strings.Contains(msg, row.want) {
				t.Fatalf("want IFC error containing %q, got: %v", row.want, err)
			}
		})
	}
}

// Adding {not Secret} to a field of a warm dependency's exported type must
// invalidate the cache and re-check an unchanged importer.
func TestIFCImportedTypeRefinementAddedToWarmDependency(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("AILANG_STDLIB_PATH", "")
	t.Setenv("AILANG_NO_CACHE", "")
	t.Setenv("AILANG_CACHE_DIR", t.TempDir())
	write := func(name, src string) {
		t.Helper()
		if err := os.WriteFile(name, []byte(src), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("lib.ail", "module lib\nexport type Req = {body: string, title: string}\n")
	write("app.ail", "module app\nimport lib (Req)\n"+ifcRefSrc+"func take(r: Req) -> string = r.body\nexport func main() -> string = take({body: sec(\"x\"), title: \"t\"})\n")

	cfg := Config{Mode: ModeCheck}
	src := Source{Filename: "app.ail"}
	for _, run := range []string{"cold", "warm"} {
		if _, err := runModuleWithCacheDependencies(t.Context(), cfg, src, productionCacheDependencies()); err != nil {
			t.Fatalf("%s, unrefined dependency: %v", run, err)
		}
	}
	write("lib.ail", "module lib\nexport type Req = {body: string{not Secret}, title: string}\n")
	_, err := runModuleWithCacheDependencies(t.Context(), cfg, src, productionCacheDependencies())
	if err == nil || !strings.Contains(err.Error(), "not Secret") {
		t.Fatalf("refinement added to warm dependency; unchanged importer accepted or wrong error: %v", err)
	}
}
