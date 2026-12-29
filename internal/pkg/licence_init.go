package pkg

import (
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// The licence a new package starts with. `ailang init` proposes one where the
// author can see and change it. Nothing later fills in a licence that is
// missing: publish and the registry carry what the author wrote.

// StartingLicence is what a scaffold proposes when the author names none.
const StartingLicence = "Apache-2.0"

// apacheText is https://www.apache.org/licenses/LICENSE-2.0.txt, unchanged.
//
//go:embed spdx/Apache-2.0.txt
var apacheText string

// InitLicence is the licence decision for one new package.
type InitLicence struct {
	// ID is the value for [package] license. Empty means that a licence file is
	// already there which the scaffold cannot name, so the author has to.
	ID string
	// Proposed is true when the author did not name the licence.
	Proposed bool
	// Found are the licence files already in the package folder or, if it has
	// none, in the nearest folder above it in the same repository.
	Found []string

	inPackage bool   // Found is in the package folder
	text      string // written to LICENSE; empty = nothing to write
}

// ChooseInitLicence decides the licence of a new package in dir, which need not
// exist yet. requested is the author's SPDX expression, or "" for none given.
// It writes nothing.
func ChooseInitLicence(dir, requested string) (InitLicence, error) {
	c := InitLicence{ID: StartingLicence, Proposed: requested == ""}
	if !c.Proposed {
		e, err := ParseLicenceExpression(requested)
		if err != nil {
			return c, fmt.Errorf("--license %s: %w (https://spdx.org/licenses/)", requested, err)
		}
		c.ID = e.String()
	}
	var err error
	if c.Found, c.inPackage, err = findLicenceFiles(dir); err != nil {
		return c, fmt.Errorf("looking for an existing licence file: %w", err)
	}

	found := ""
	if len(c.Found) == 1 {
		if data, err := os.ReadFile(c.Found[0]); err == nil && isApacheText(string(data)) {
			found = string(data)
		}
	}
	switch {
	case c.Proposed && len(c.Found) > 0 && found == "":
		c.ID = ""
	case c.ID != StartingLicence || c.inPackage && (found == "" || isLicenceFile(filepath.Base(c.Found[0]))):
		// No text here for this licence, or the package has its file already.
	case found != "":
		c.text = found // with the copyright line of the repository
	default:
		c.text = apacheText
	}
	return c, nil
}

// findLicenceFiles lists the licence files in dir or, if it has none, in the
// nearest parent that has one, up to the root of the enclosing git repository.
func findLicenceFiles(dir string) (found []string, inPackage bool, err error) {
	dir, err = filepath.Abs(dir)
	if err != nil {
		return nil, false, err
	}
	if found, err = licenceFilesAt(dir); err != nil || len(found) > 0 {
		return found, true, err
	}
	root := dir
	for {
		if _, err := os.Lstat(filepath.Join(root, ".git")); err == nil {
			break
		}
		parent := filepath.Dir(root)
		if parent == root {
			return nil, false, nil // not in a repository
		}
		root = parent
	}
	for dir != root {
		dir = filepath.Dir(dir)
		if found, err = licenceFilesAt(dir); err != nil || len(found) > 0 {
			return found, false, err
		}
	}
	return nil, false, nil
}

// licenceFilesAt accepts more names than a package publishes (COPYING,
// LICENSE-MIT, licence.txt): any of them may already say what the terms are.
func licenceFilesAt(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []string
	for _, entry := range entries {
		if entry.IsDir() {
			if entry.Name() == LicencesDir {
				inside, err := os.ReadDir(filepath.Join(dir, LicencesDir))
				if err != nil {
					return nil, err
				}
				if len(inside) > 0 {
					out = append(out, filepath.Join(dir, LicencesDir))
				}
			}
			continue
		}
		base, _, _ := strings.Cut(strings.ToLower(entry.Name()), ".")
		base, _, _ = strings.Cut(base, "-")
		switch base {
		case "license", "licence", "copying", "unlicense":
			out = append(out, filepath.Join(dir, entry.Name()))
		}
	}
	return out, nil
}

// isApacheText reports whether text is the Apache licence and nothing else: the
// same words up to the end of the terms, then nothing or the standard appendix
// with any copyright line. Anything added could change the licence.
func isApacheText(text string) bool {
	const end = "END OF TERMS AND CONDITIONS"
	normal := func(s string) (terms, rest string) {
		var kept []string
		for _, line := range strings.Split(s, "\n") {
			if line = strings.TrimSpace(line); !strings.HasPrefix(line, "Copyright ") {
				kept = append(kept, line)
			}
		}
		terms, rest, _ = strings.Cut(strings.Join(strings.Fields(strings.Join(kept, " ")), " "), end)
		return terms, rest
	}
	terms, rest := normal(text)
	wantTerms, wantRest := normal(apacheText)
	return terms == wantTerms && (rest == "" || rest == wantRest)
}

// ManifestLine is the line for [package], without a line break.
func (c InitLicence) ManifestLine() string {
	switch {
	case c.ID == "":
		return `# license = "<SPDX id>"   # yours to fill in: a licence file is already here (https://spdx.org/licenses/)`
	case c.Proposed:
		return fmt.Sprintf(`license = %q   # a starting choice: to use another licence, change this and the LICENSE file`, c.ID)
	}
	return fmt.Sprintf(`license = %q`, c.ID)
}

// WriteText writes LICENSE if there is a text to write. An existing file is
// never replaced.
func (c InitLicence) WriteText(dir string) error {
	if c.text == "" {
		return nil
	}
	f, err := os.OpenFile(filepath.Join(dir, ownLicenceFiles[0]), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, err = f.WriteString(c.text)
	return errors.Join(err, f.Close())
}

// WritesText reports whether WriteText creates a LICENSE file.
func (c InitLicence) WritesText() bool { return c.text != "" }

// Summary is what the command prints: the licence, then what the author may
// have to do, one item per line.
func (c InitLicence) Summary() (licence string, notes []string) {
	found := strings.Join(c.Found, ", ")
	if c.ID == "" {
		notes = append(notes, "Found "+found+".", "Set license in ailang.toml to the licence you want for this package.")
		if !c.inPackage {
			notes = append(notes, "Then add its text as LICENSE next to ailang.toml: only files in the package are published.")
		}
		return "not set, the choice is yours", notes
	}
	licence = c.ID
	if c.Proposed {
		licence += " (a starting choice)"
		notes = append(notes, "To use another licence, change license in ailang.toml and the LICENSE file.")
	}
	if len(c.Found) > 0 {
		if c.Proposed {
			notes = append(notes, "Found "+found+", which has the same licence.")
		} else {
			notes = append(notes, "Found "+found+", left unchanged. Check that it fits your choice.")
		}
	}
	if c.text == "" && !c.inPackage {
		notes = append(notes, "Add its text as LICENSE next to ailang.toml: ailang carries only the text of "+StartingLicence+".")
	}
	return licence, notes
}
