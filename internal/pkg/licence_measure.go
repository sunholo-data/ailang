package pkg

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/sunholo-data/ailang/internal/lexer"
	"github.com/sunholo-data/ailang/internal/strutil"
)

// LicenceInputs is what PUB033 to PUB039 read. It is measured over the files that
// are published, so the publisher and the registry see the same package.
type LicenceInputs struct {
	Files        []LicenceFile
	Dependencies []DependencyLicence
	Err          string // the package could not be read

	packaged []string
	agentDoc string
	mentions []sourceMention
	claims   []string
}

// DependencyLicence is one resolved dependency and what its own ailang.toml says.
type DependencyLicence struct {
	Name    string `json:"name"`
	Version string `json:"version,omitempty"`
	License string `json:"license,omitempty"`
	// Result is a Compatibility, or "not-checked" when no published version was
	// at hand to read.
	Result string `json:"result"`
	Cite   string `json:"cite,omitempty"`

	checked bool
}

const licenceNotChecked = "not-checked"

// sourceMention is a comment or data line that names where something came from.
type sourceMention struct {
	where, text string
	repository  string // host/owner/name, when the mention is a link
}

// MeasureLicences reads the package in dir and the manifests of the
// dependencies its ailang.lock resolved. It fetches nothing.
func MeasureLicences(dir string, m *PackageManifest) *LicenceInputs {
	in := &LicenceInputs{Dependencies: dependencyLicences(dir, m)}
	dir, err := filepath.Abs(dir)
	if err == nil {
		in.packaged, err = packagedFiles(dir)
	}
	if err == nil {
		in.Files, err = readLicenceFiles(dir, in.packaged)
	}
	if err != nil {
		in.Err = err.Error()
		return in
	}
	in.scanManifest(m)
	for _, rel := range in.packaged {
		if !isScannedFile(rel) {
			continue
		}
		data, readErr := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
		if readErr != nil {
			in.Err = readErr.Error()
			return in
		}
		in.scanFile(rel, data)
	}
	return in
}

// dependencyLicences lists every dependency in the lock, then declared ones the
// lock does not have.
func dependencyLicences(dir string, m *PackageManifest) []DependencyLicence {
	var out []DependencyLicence
	locked := map[string]bool{}
	if lock, err := LoadLockFile(dir); err == nil {
		loader := NewPackageLoader(lock, dir)
		for i := range lock.Packages {
			p := &lock.Packages[i]
			if p.Name == m.Package.Name {
				continue
			}
			locked[p.Name] = true
			dep := DependencyLicence{Name: p.Name, Version: p.Version}
			var depDir string
			if p.Source == "path" {
				// The working copy is not what consumers get: read the published
				// version if it is in the cache.
				depDir, err = PackageDir(p.Name, p.Version)
			} else {
				depDir, err = loader.packageDir(p)
			}
			if err == nil {
				if dm, loadErr := LoadManifest(depDir); loadErr == nil {
					dep.License, dep.checked = dm.Package.License, true
				}
			}
			out = append(out, dep)
		}
	}
	for _, name := range strutil.SortedKeys(m.Dependencies) {
		if !locked[name] {
			out = append(out, DependencyLicence{Name: name, Version: m.Dependencies[name].Version})
		}
	}
	return out
}

// scannedDataBytes is how much of a data file PUB038 reads: a statement of where
// data came from stands at the top.
const scannedDataBytes = 4096

func isScannedFile(rel string) bool {
	if strings.HasSuffix(rel, ".ail") || rel == "AGENT.md" {
		return true
	}
	if !strings.HasPrefix(rel, AssetsDir+"/") {
		return false
	}
	switch strings.ToLower(filepath.Ext(rel)) {
	case ".csv", ".tsv", ".txt", ".json", ".toml", ".yaml", ".yml":
		return true
	}
	return false
}

func (in *LicenceInputs) scanManifest(m *PackageManifest) {
	in.scanClaim(ManifestFile, m.Package.Description)
	for _, key := range []string{"ai_summary", "description"} {
		if s, ok := m.Metadata[key].(string); ok {
			in.scanClaim(ManifestFile, s)
		}
	}
}

func (in *LicenceInputs) scanFile(rel string, data []byte) {
	switch {
	case rel == "AGENT.md":
		in.agentDoc = string(data)
		for i, line := range strings.Split(in.agentDoc, "\n") {
			in.scanClaim(fmt.Sprintf("%s:%d", rel, i+1), line)
		}
	case strings.HasSuffix(rel, ".ail"):
		source := string(lexer.Normalize(data))
		comments, _ := lexer.CollectComments([]byte(source))
		line, at := 1, 0
		for _, c := range comments {
			line += strings.Count(source[at:c.Start], "\n")
			at = c.Start
			where := fmt.Sprintf("%s:%d", rel, line)
			in.scanMention(where, c.Text, true)
			in.scanClaim(where, c.Text)
		}
	default:
		if len(data) > scannedDataBytes {
			data = data[:scannedDataBytes]
		}
		for i, line := range strings.Split(string(data), "\n") {
			// Links in data are data. Only a statement counts.
			in.scanMention(fmt.Sprintf("%s:%d", rel, i+1), line, false)
		}
	}
}

var (
	// takenFrom needs a name after "from": a capital, a digit or a link. "copied
	// from the input" describes the program, not a source.
	takenFrom = strutil.NewLazyRegexp(`\b(?i:ported|adapted|translated|transcribed|copied)(?: \w+){0,2} from (?:the )?(?:[A-Z][\w.+-]*|https?://)`)

	// codeLink matches a repository on a public code host.
	codeLink = strutil.NewLazyRegexp(`(?i)\bhttps?://(?:www\.)?(github\.com|gitlab\.com|bitbucket\.org)/([\w.-]+)/([\w.-]+)(/(?:issues|pull|discussions|-/issues|-/merge_requests)\b)?`)

	// unsupportedClaim matches statements about authorship that a reader cannot
	// check. "data clean room" is a product category, not a claim.
	unsupportedClaim = strutil.NewLazyRegexp(`(?i)(?:\bdata )?\bclean[- ]?room\b|\b(?:zero|no) (?:copied|stolen) (?:code|source)\b|\b(?:zero|no) code (?:was |is )?(?:copied|taken)\b|\b100% (?:original|independent)\b`)
)

func (in *LicenceInputs) scanMention(where, text string, links bool) {
	if links {
		for _, m := range codeLink.Get().FindAllStringSubmatch(text, -1) {
			if m[4] != "" {
				continue // a link to a discussion, not to code
			}
			repo := strings.ToLower(m[1] + "/" + m[2] + "/" + strings.TrimSuffix(strings.TrimRight(m[3], "."), ".git"))
			in.mentions = append(in.mentions, sourceMention{where: where, text: text, repository: repo})
			return
		}
	}
	if takenFrom.Get().MatchString(text) {
		in.mentions = append(in.mentions, sourceMention{where: where, text: text})
	}
}

func (in *LicenceInputs) scanClaim(where, text string) {
	for _, claim := range unsupportedClaim.Get().FindAllString(text, -1) {
		if !strings.HasPrefix(strings.ToLower(claim), "data ") {
			in.claims = append(in.claims, fmt.Sprintf("%s %q", where, claim))
		}
	}
}
