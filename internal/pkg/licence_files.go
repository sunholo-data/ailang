package pkg

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
)

// Licence and notice files (M-REGISTRY-LICENCE-PROVENANCE). Most permissive
// licences ask for their notice to travel with the code, so a published package
// carries these files. Exact names only: anything else would change the bytes of
// packages that never meant to ship the file.

// ThirdPartyNoticesFile is where a package keeps the notices of work it includes.
const ThirdPartyNoticesFile = "THIRD_PARTY_NOTICES.md"

// LicencesDir holds one file per licence text, named by SPDX identifier.
const LicencesDir = "LICENSES"

// ownLicenceFiles are the root files that can hold the package's own licence text.
var ownLicenceFiles = []string{"LICENSE", "LICENSE.txt", "LICENSE.md"}

// isLicenceFile reports whether a slash-separated path relative to the package
// root is a licence or notice file. Hidden files (.DS_Store) are not.
func isLicenceFile(rel string) bool {
	for _, name := range ownLicenceFiles {
		if rel == name {
			return true
		}
	}
	if rel == "NOTICE" || rel == ThirdPartyNoticesFile {
		return true
	}
	return strings.HasPrefix(rel, LicencesDir+"/") && !strings.HasPrefix(filepath.Base(rel), ".")
}

// packableLicenceFile adds the check on the file itself. A link to a directory
// or to nothing is left out: before these files were packed it had no effect on
// a publish, so it must not make one fail now.
func packableLicenceFile(root, rel string) bool {
	if !isLicenceFile(rel) {
		return false
	}
	info, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel)))
	return err == nil && info.Mode().IsRegular()
}

// LicenceFile is one licence or notice file in a package.
type LicenceFile struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`

	text string
}

// isOwnText reports whether the file can hold the package's own licence text.
// NOTICE and THIRD_PARTY_NOTICES.md hold statements about other work.
func (f LicenceFile) isOwnText() bool {
	return f.Path != "NOTICE" && f.Path != ThirdPartyNoticesFile && strings.TrimSpace(f.text) != ""
}

// readLicenceFiles reads the licence and notice files among packaged, which are
// paths relative to dir as packagedFiles lists them.
func readLicenceFiles(dir string, packaged []string) ([]LicenceFile, error) {
	var out []LicenceFile
	for _, rel := range packaged {
		if !isLicenceFile(rel) {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			return nil, err
		}
		sum := sha256.Sum256(data)
		out = append(out, LicenceFile{
			Path: rel, SHA256: "sha256:" + hex.EncodeToString(sum[:]),
			text: string(bytes.ToValidUTF8(data, nil)),
		})
	}
	return out, nil
}
