package pkg

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// writePackage writes files (path → content) to a fresh directory.
func writePackage(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for rel, content := range files {
		path := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func packAndExtract(t *testing.T, dir string) string {
	t.Helper()
	data, err := CreateTarball(dir)
	if err != nil {
		t.Fatalf("CreateTarball: %v", err)
	}
	dest := t.TempDir()
	if err := ExtractTarball(data, dest); err != nil {
		t.Fatalf("ExtractTarball: %v", err)
	}
	return dest
}

func licenceFilesIn(dir string) ([]LicenceFile, error) {
	packaged, err := packagedFiles(dir)
	if err != nil {
		return nil, err
	}
	return readLicenceFiles(dir, packaged)
}

const minimalManifest = "[package]\nname = \"test/lic\"\nversion = \"0.1.0\"\nedition = \"1\"\n"

// TST-LIC-01: licence and notice files arrive with the same bytes.
func TestLicenceFilesTravelWithThePackage(t *testing.T) {
	files := map[string]string{
		ManifestFile:                  minimalManifest,
		"core.ail":                    "module test/lic/core\n",
		"LICENSE":                     "own licence\r\n",
		"LICENSE.txt":                 "a",
		"LICENSE.md":                  "b",
		"NOTICE":                      "c",
		ThirdPartyNoticesFile:         "example-stats\x00\n",
		"LICENSES/BSD-3-Clause.txt":   "d",
		"LICENSES/more/ISC.txt":       "e",
		"LICENSES/.DS_Store":          "junk",
		"src/LICENSE":                 "not at the root",
		"LICENSE.bak":                 "not a licence file",
		"docs/THIRD_PARTY_NOTICES.md": "not at the root",
	}
	dir := writePackage(t, files)
	dest := packAndExtract(t, dir)

	packed := []string{"LICENSE", "LICENSE.md", "LICENSE.txt", "LICENSES/BSD-3-Clause.txt", "LICENSES/more/ISC.txt", "NOTICE", ThirdPartyNoticesFile}
	for _, rel := range packed {
		got, err := os.ReadFile(filepath.Join(dest, filepath.FromSlash(rel)))
		if err != nil || string(got) != files[rel] {
			t.Errorf("%s: got %q, %v; want %q", rel, got, err, files[rel])
		}
	}
	for _, rel := range []string{"LICENSES/.DS_Store", "src/LICENSE", "LICENSE.bak", "docs/THIRD_PARTY_NOTICES.md"} {
		if _, err := os.Stat(filepath.Join(dest, filepath.FromSlash(rel))); err == nil {
			t.Errorf("%s was packed", rel)
		}
	}

	// The list the checks use is the list that was packed, on both sides.
	for _, root := range []string{dir, dest} {
		list, err := licenceFilesIn(root)
		if err != nil {
			t.Fatal(err)
		}
		var paths []string
		for _, f := range list {
			paths = append(paths, f.Path)
		}
		if len(paths) != len(packed) {
			t.Fatalf("licence files = %v, want %v", paths, packed)
		}
		for i := range packed {
			if paths[i] != packed[i] {
				t.Errorf("licence files = %v, want %v", paths, packed)
				break
			}
		}
	}
}

// TST-LIC-02: a package without licence files packs to the bytes it always did.
// The digest is of the tar stream inside the gzip, recorded with v1.7.0's
// CreateTarball: compress/flate may change its output between Go versions.
func TestPackageWithoutLicenceFilesPacksToTheSameBytes(t *testing.T) {
	dir := writePackage(t, map[string]string{
		ManifestFile:      minimalManifest,
		"core.ail":        "module test/lic/core\n",
		"src/helper.ail":  "module test/lic/helper\n",
		"AGENT.md":        "# test/lic\n",
		"CHANGELOG.md":    "## 0.1.0\n\nFirst.\n",
		"assets/data.csv": "a,b\n",
		"README.md":       "not packed\n",
		"tests/x.ail":     "not packed\n",
	})
	data, err := CreateTarball(dir)
	if err != nil {
		t.Fatal(err)
	}
	zr, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	stream, err := io.ReadAll(zr)
	if err != nil {
		t.Fatal(err)
	}
	const want = "777e3f4384b998a848ec0058a779440b92b2d92f84e5b65d067e8e669f1e9d6d"
	sum := sha256.Sum256(stream)
	if got := hex.EncodeToString(sum[:]); got != want {
		t.Errorf("tar stream digest = %s, want %s", got, want)
	}
}

// A link to nothing or to a directory never stopped a publish before.
func TestUnreadableLicenceLinksAreLeftOut(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on Windows")
	}
	dir := writePackage(t, map[string]string{ManifestFile: minimalManifest, "LICENSES/ISC.txt": "x", "sub/f": "y"})
	for link, target := range map[string]string{"LICENSE": "nowhere", "NOTICE": "sub", "LICENSES/dir": "../sub"} {
		if err := os.Symlink(target, filepath.Join(dir, link)); err != nil {
			t.Fatal(err)
		}
	}
	dest := packAndExtract(t, dir)
	list, err := licenceFilesIn(dest)
	if err != nil || len(list) != 1 || list[0].Path != "LICENSES/ISC.txt" {
		t.Errorf("licence files = %v, %v; want LICENSES/ISC.txt only", list, err)
	}
}
