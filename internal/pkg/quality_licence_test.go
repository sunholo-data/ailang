package pkg

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func licenceText(t *testing.T, id string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "licence", "texts", id+".txt"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

const declaredNone = "[attribution]\nsources = \"none\"\n"

// licenceManifest is a manifest with the given licence and trailing tables.
func licenceManifest(license, rest string) string {
	line := ""
	if license != "" {
		line = "license = \"" + license + "\"\n"
	}
	return minimalManifest + line + "\n" + rest
}

func source(fields ...string) string {
	return "[attribution]\nsources = \"listed\"\n[[attribution.source]]\n" + strings.Join(fields, "\n") + "\n"
}

// portedSource declares example-stats, an invented project, under license.
func portedSource(relation, license string) string {
	return source(`name = "example-stats"`, `version = "2.1.0"`, `url = "https://example.org/example-stats"`,
		`license = "`+license+`"`, `what = "the fit"`, `relation = "`+relation+`"`)
}

// goodPackage has nothing for PUB033 to PUB039 to report; tests change one part.
func goodPackage(t *testing.T, changes map[string]string) map[string]string {
	files := map[string]string{
		ManifestFile: licenceManifest("Apache-2.0", declaredNone),
		"core.ail":   "module test/lic/core\n",
		"LICENSE":    licenceText(t, "Apache-2.0"),
	}
	for path, content := range changes {
		files[path] = content
	}
	return files
}

type licenceReport struct {
	mode         QualityMode
	hard, strict bool
}

func (o licenceReport) of(t *testing.T, dir string) *QualityReport {
	t.Helper()
	m, err := LoadManifest(dir)
	if err != nil {
		t.Fatalf("LoadManifest: %v", err)
	}
	return BuildQualityReport(m, o.mode, QualityInputs{
		CompileOK: true, Licence: MeasureLicences(dir, m), AttributionGatesHard: o.hard,
	}, o.strict)
}

// licenceCodes returns the PUB033 to PUB039 findings: code → messages.
func licenceCodes(findings []Finding) map[string][]string {
	out := map[string][]string{}
	for _, f := range findings {
		if f.Code >= "PUB033" && f.Code <= "PUB039" {
			out[f.Code] = append(out[f.Code], f.Msg)
		}
	}
	return out
}

// licenceCases pairs a package that raises exactly one code with a near miss
// that raises none.
func licenceCases(t *testing.T) []struct {
	name, code     string
	raises, passes map[string]string
} {
	notice := "# Notices\n\n## example-stats 2.1.0\n\n"
	manifest := func(license, rest string) map[string]string {
		return map[string]string{ManifestFile: licenceManifest(license, rest)}
	}
	with := func(base map[string]string, path, content string) map[string]string {
		out := map[string]string{path: content}
		for k, v := range base {
			out[k] = v
		}
		return out
	}
	ported := manifest("Apache-2.0", portedSource("ported-from", "BSD-3-Clause"))
	core := func(comment string) map[string]string {
		return map[string]string{"core.ail": "module test/lic/core\n" + comment + "\n"}
	}
	return []struct {
		name, code     string
		raises, passes map[string]string
	}{
		{"licence missing", "PUB033", manifest("", declaredNone), manifest("MIT", declaredNone)},
		{"licence unknown", "PUB033", manifest("NotALicence-9", declaredNone), manifest("apache-2.0 OR MIT", declaredNone)},
		{"licence text empty", "PUB034", map[string]string{"LICENSE": " \n"}, map[string]string{"LICENSE": "", "LICENSES/Apache-2.0.txt": licenceText(t, "Apache-2.0")}},
		{"only a notice", "PUB034", map[string]string{"LICENSE": "", "NOTICE": "Example"}, map[string]string{"LICENSE": "", "LICENSE.md": "Apache"}},
		{"not declared", "PUB035", manifest("Apache-2.0", ""), manifest("Apache-2.0", declaredNone)},
		{"none with an entry", "PUB035",
			manifest("Apache-2.0", strings.Replace(source(`name = "a"`, `relation = "inspired-by"`), "listed", "none", 1)),
			manifest("Apache-2.0", source(`name = "a"`, `relation = "inspired-by"`))},
		{"incomplete port", "PUB035",
			with(manifest("Apache-2.0", source(`name = "example-stats"`, `relation = "data-from"`, `license = "MIT"`)), "x.txt", ""),
			manifest("Apache-2.0", portedSource("data-from", "MIT"))},
		{"file not in the package", "PUB035",
			manifest("Apache-2.0", source(`name = "a"`, `relation = "method-from"`, `files = ["gone.ail"]`)),
			manifest("Apache-2.0", source(`name = "a"`, `relation = "method-from"`, `files = ["core.ail"]`))},
		{"no notice", "PUB036", with(ported, "NOTICE", "example-stats is great"), with(ported, ThirdPartyNoticesFile, notice+licenceText(t, "BSD-3-Clause"))},
		{"notice without the licence text", "PUB036", with(ported, ThirdPartyNoticesFile, notice+"BSD"), with(with(ported, ThirdPartyNoticesFile, notice), "LICENSES/BSD-3-Clause.txt", "text")},
		{"notice in AGENT.md", "PUB036", with(ported, "AGENT.md", "# Guide\nexample-stats\n"+licenceText(t, "BSD-3-Clause")), with(ported, "AGENT.md", "# Guide\n## Third-party notices\nexample-stats\n"+licenceText(t, "BSD-3-Clause"))},
		{"conflict", "PUB037",
			with(manifest("Apache-2.0", portedSource("data-from", "GPL-3.0-only")), "x.txt", ""),
			manifest("GPL-3.0-only", portedSource("data-from", "GPL-3.0-only"))},
		{"needs review", "PUB037",
			manifest("Apache-2.0", portedSource("data-from", "NOASSERTION")),
			manifest("Apache-2.0", portedSource("method-from", "NOASSERTION"))},
		{"comment names a source", "PUB038", core("-- Ported from Example-Tables 1.2"), core("-- Ported from the input list")},
		{"comment links to code", "PUB038", core("-- see https://github.com/example/tables/blob/main/a.c"), core("-- see https://github.com/example/tables/issues/7")},
		{"string is not a comment", "PUB038", core("-- Adapted from Example-Tables"), core(`export pure func f() -> string { "-- Adapted from Example-Tables" }`)},
		{"data file names a source", "PUB038", map[string]string{"assets/t.csv": "# copied from Example-Tables 4\n1,2\n"}, map[string]string{"assets/t.csv": "https://github.com/example/tables\n"}},
		{"mention is declared", "PUB038",
			with(manifest("Apache-2.0", source(`name = "other"`, `relation = "method-from"`)), "core.ail", "module test/lic/core\n-- Translated from Example-Tables\n"),
			with(manifest("Apache-2.0", source(`name = "Example-Tables"`, `relation = "method-from"`)), "core.ail", "module test/lic/core\n-- Translated from Example-Tables\n")},
		{"claim", "PUB039", core("-- a clean-room implementation"), core("-- joins data clean room exports")},
		{"claim in the guide", "PUB039", map[string]string{"AGENT.md": "Zero copied code."}, map[string]string{"AGENT.md": "Zero allocations."}},
	}
}

// TST-LIC-03, and TST-LIC-05: every finding is a warning while no version is set.
func TestLicenceChecks(t *testing.T) {
	for _, c := range licenceCases(t) {
		t.Run(c.code+" "+c.name, func(t *testing.T) {
			for _, mode := range []QualityMode{ModePublisher, ModeServer} {
				r := licenceReport{mode: mode}.of(t, writePackage(t, goodPackage(t, c.raises)))
				got := licenceCodes(r.Badges)
				if len(got) != 1 || len(got[c.code]) != 1 {
					t.Errorf("want one %s, got %v", c.code, got)
				}
				if len(r.Gates) > 0 {
					t.Errorf("blocked: %v", r.Gates)
				}
				near := licenceReport{mode: mode}.of(t, writePackage(t, goodPackage(t, c.passes)))
				if got := licenceCodes(append(near.Badges, near.Gates...)); len(got) != 0 {
					t.Errorf("near miss raised %v", got)
				}
			}
		})
	}
}

func TestMissingLicenceIsNamedAsMissing(t *testing.T) {
	dir := writePackage(t, goodPackage(t, map[string]string{ManifestFile: licenceManifest("", declaredNone)}))
	if msg := licenceCodes(licenceReport{}.of(t, dir).Badges)["PUB033"]; len(msg) != 1 || !strings.Contains(msg[0], "is not set") {
		t.Errorf("PUB033 = %v", msg)
	}
}

// What may block once a version is set, what --strict refuses, and what neither
// ever does: advice.
func TestLicenceChecksThatMayBlock(t *testing.T) {
	never := map[string]bool{"needs review": true}
	for _, c := range licenceCases(t) {
		blocks := c.code <= "PUB037" && !never[c.name]
		dir := writePackage(t, goodPackage(t, c.raises))
		for name, o := range map[string]licenceReport{"hard": {mode: ModeServer, hard: true}, "strict": {mode: ModePublisher, strict: true}} {
			if got := len(licenceCodes(o.of(t, dir).Gates)) > 0; got != blocks {
				t.Errorf("%s, %s %s: blocks = %v, want %v", name, c.code, c.name, got, blocks)
			}
		}
	}
}

// TST-LIC-05: no version is set, so nothing blocks at any version.
func TestAttributionGateIsNotSet(t *testing.T) {
	if AttributionGateHardFrom != "" {
		t.Fatalf("AttributionGateHardFrom = %q: the version is a maintainer's decision", AttributionGateHardFrom)
	}
	for _, v := range []string{"", "dev", "0.0.0", "v1.8.0", "999.999.999", "99999999999999999999.0.0", "AILANG v2.0.0-3-gabc"} {
		if AttributionGatesHard(v) {
			t.Errorf("AttributionGatesHard(%q) = true with no version set", v)
		}
	}
	if !gatesHardFrom("1.8.0", "1.8.0") || gatesHardFrom("1.7.9", "1.8.0") {
		t.Error("gatesHardFrom no longer compares when a version is set")
	}
}

// close-to records a likeness, not that anything was taken, so a conflicting
// licence there is for a person to look at.
func TestCloseToIsNeverAConflict(t *testing.T) {
	files := goodPackage(t, map[string]string{
		ManifestFile:          licenceManifest("Apache-2.0", portedSource("close-to", "GPL-3.0-only")),
		ThirdPartyNoticesFile: "example-stats",
	})
	r := licenceReport{mode: ModeServer, hard: true}.of(t, writePackage(t, files))
	if len(r.Gates) > 0 || len(licenceCodes(r.Badges)["PUB037"]) != 1 {
		t.Errorf("gates %v, badges %v", r.Gates, licenceCodes(r.Badges))
	}
}

// A table of the wrong shape is reported, and never stops the manifest loading.
func TestMalformedAttributionLoads(t *testing.T) {
	for _, rest := range []string{
		"[attribution]\nsources = 3\n",
		"[attribution]\nsources = \"listed\"\nsource = \"example-stats\"\n",
		"[attribution]\nsources = \"listed\"\nsource = [1]\n",
		"[attribution]\nsources = \"none\"\nlicence = \"MIT\"\n",
		source(`name = 1`, `relation = "inspired-by"`),
		source(`name = "a"`, `relation = "inspired-by"`, `files = "core.ail"`),
		source(`name = "a"`, `relation = "stolen-from"`),
		source(`name = "a"`, `citation = "b"`, `relation = "inspired-by"`),
		source(`name = "a"`, `relation = "inspired-by"`, `url = "javascript:alert(1)"`),
		source(`name = "a"`, `relation = "inspired-by"`, `license = "free"`),
	} {
		dir := writePackage(t, goodPackage(t, map[string]string{ManifestFile: licenceManifest("Apache-2.0", rest)}))
		r := licenceReport{mode: ModeServer}.of(t, dir)
		if got := licenceCodes(r.Badges); len(got["PUB035"]) != 1 {
			t.Errorf("%s\nraised %v, want PUB035", rest, got)
		}
	}
	scalar := goodPackage(t, map[string]string{ManifestFile: "attribution = 3\n" + licenceManifest("MIT", "")})
	if got := licenceCodes(licenceReport{}.of(t, writePackage(t, scalar)).Badges); len(got["PUB035"]) != 1 {
		t.Errorf("attribution = 3 raised %v, want PUB035", got)
	}
	// Inline tables are the same list.
	inline := "[attribution]\nsources = \"listed\"\nsource = [{ name = \"a\", relation = \"inspired-by\" }]\n"
	r := licenceReport{}.of(t, writePackage(t, goodPackage(t, map[string]string{ManifestFile: licenceManifest("MIT", inline)})))
	if got := licenceCodes(r.Badges); len(got) != 0 || len(r.Licence.Attribution.Source) != 1 {
		t.Errorf("inline source: %v", got)
	}
}

// TST-LIC-04, dependencies: each side lists the version it resolved, and only the
// registry's finding can block.
func TestDependencyLicencesFollowTheResolvedVersion(t *testing.T) {
	root := t.TempDir()
	t.Setenv("AILANG_PACKAGE_ROOT", root)
	for version, license := range map[string]string{"1.0.0": "MIT", "1.1.0": "GPL-2.0-only", "1.2.0": ""} {
		dir := filepath.Join(root, "test", "dep", version)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		manifest := strings.Replace(licenceManifest(license, ""), "test/lic", "test/dep", 1)
		if err := os.WriteFile(filepath.Join(dir, ManifestFile), []byte(manifest), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	side := func(mode QualityMode, version string) *QualityReport {
		dir := writePackage(t, goodPackage(t, map[string]string{
			ManifestFile: licenceManifest("Apache-2.0", "[dependencies]\n\"test/dep\" = \"1.0.0\"\n"+declaredNone),
		}))
		if version != "" {
			lock := NewLockFile([]LockedPackage{{Name: "test/dep", Version: version, ContentHash: "sha256:0", Source: "registry"}}, "test")
			if err := lock.Save(dir); err != nil {
				t.Fatal(err)
			}
		}
		return licenceReport{mode: mode, hard: true}.of(t, dir)
	}
	expect := func(r *QualityReport, version, result string, gates, badges int) {
		t.Helper()
		deps := r.Licence.Dependencies
		if len(deps) != 1 || deps[0].Version != version || deps[0].Result != result {
			t.Errorf("dependencies = %+v, want test/dep@%s %s", deps, version, result)
		}
		if g, b := licenceCodes(r.Gates)["PUB037"], licenceCodes(r.Badges)["PUB037"]; len(g) != gates || len(b) != badges {
			t.Errorf("%s: gates %v badges %v, want %d and %d", version, g, b, gates, badges)
		}
	}
	expect(side(ModePublisher, "1.0.0"), "1.0.0", "compatible", 0, 0)
	expect(side(ModeServer, "1.1.0"), "1.1.0", "conflict", 1, 0)
	expect(side(ModePublisher, "1.1.0"), "1.1.0", "conflict", 0, 1)
	expect(side(ModeServer, "1.2.0"), "1.2.0", "needs-review", 0, 1)
	// Not at hand: listed as not checked; only the registry owes an answer.
	expect(side(ModePublisher, "9.0.0"), "9.0.0", licenceNotChecked, 0, 0)
	expect(side(ModeServer, "9.0.0"), "9.0.0", licenceNotChecked, 0, 1)
	expect(side(ModePublisher, ""), "1.0.0", licenceNotChecked, 0, 0)

	// A path dependency's working copy is not what consumers get. Its licence
	// counts only as published: here 1.1.0 is, 9.9.9 is not.
	for version, want := range map[string]string{"1.1.0": "conflict", "9.9.9": licenceNotChecked} {
		dir := writePackage(t, goodPackage(t, map[string]string{
			ManifestFile:          licenceManifest("Apache-2.0", "[dependencies]\n\"test/dep\" = { path = \"dep\" }\n"+declaredNone),
			"dep/" + ManifestFile: strings.Replace(licenceManifest("MIT", ""), "test/lic", "test/dep", 1),
		}))
		lock := NewLockFile([]LockedPackage{{Name: "test/dep", Version: version, ContentHash: "sha256:0", Source: "path", Path: "dep"}}, "test")
		if err := lock.Save(dir); err != nil {
			t.Fatal(err)
		}
		if deps := (licenceReport{}).of(t, dir).Licence.Dependencies; len(deps) != 1 || deps[0].Result != want {
			t.Errorf("path dependency at %s = %+v, want %s", version, deps, want)
		}
	}

	r := side(ModePublisher, "1.1.0")
	if msg := licenceCodes(r.Badges)["PUB037"][0]; !r.Licence.DependenciesPreview || !strings.Contains(msg, "test/dep@1.1.0") || !strings.Contains(msg, "the registry") {
		t.Errorf("a publisher's dependency finding names the version and says the registry decides: %q", msg)
	}
}

// Both sides measure the same package: the working directory, with its files
// that are not published, and the extracted tarball give one section.
func TestLicenceReportIsTheSameOnBothSides(t *testing.T) {
	for _, c := range licenceCases(t) {
		dir := writePackage(t, goodPackage(t, c.raises))
		if err := os.MkdirAll(filepath.Join(dir, "tests"), 0o755); err != nil {
			t.Fatal(err)
		}
		for path, content := range map[string]string{"README.md": "clean-room", "tests/a.ail": "-- Ported from Elsewhere 1", "gone.txt": "x"} {
			if err := os.WriteFile(filepath.Join(dir, path), []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		view := func(dir string) string {
			r := licenceReport{mode: ModeServer}.of(t, dir)
			out, err := json.Marshal([]interface{}{r.Licence, licenceCodes(r.Badges)})
			if err != nil {
				t.Fatal(err)
			}
			return string(out)
		}
		if here, there := view(dir), view(packAndExtract(t, dir)); here != there {
			t.Errorf("%s\npublisher %s\nregistry  %s", c.name, here, there)
		}
	}
}

// TST-LIC-08: no message says more than the checks can know. The author's own
// words, which PUB039 and PUB038 quote, are not ours.
func TestLicenceMessagesClaimNothing(t *testing.T) {
	banned := regexp.MustCompile(`(?i)\b(verified|clean|original|guarantee\w*|proven|legal|infring\w*|copied|stolen|plagiar\w*)\b`)
	quoted := regexp.MustCompile(`"[^"]*"`)
	check := func(text string) {
		t.Helper()
		if m := banned.FindString(quoted.ReplaceAllString(text, "")); m != "" {
			t.Errorf("message says %q: %s", m, text)
		}
	}
	for _, c := range licenceCases(t) {
		r := licenceReport{}.of(t, writePackage(t, goodPackage(t, c.raises)))
		for _, msgs := range licenceCodes(r.Badges) {
			for _, msg := range msgs {
				check(msg)
			}
		}
		check(r.Licence.Attribution.Summary().String())
	}
	check(attributionTemplate)
}

func TestAttributionSummary(t *testing.T) {
	var undeclared *Attribution
	cases := map[string]*Attribution{
		"not declared": undeclared,
		"declared by the author: no sources, AI assisted": {Sources: "none", AI: "assisted"},
		"declared by the author: incomplete":              {Sources: "listed"},
		"declared by the author: ported-from 1, method-from 2": {Sources: "listed", Source: []AttributionSource{
			{Relation: "method-from"}, {Relation: "ported-from"}, {Relation: "method-from"}}},
	}
	for want, a := range cases {
		if got := a.Summary().String(); got != want {
			t.Errorf("summary = %q, want %q", got, want)
		}
	}
}

// The scaffold must load, and declare nothing on the author's behalf.
func TestInitManifestDeclaresNothing(t *testing.T) {
	dir := t.TempDir()
	if err := InitManifest(dir, "test/fresh", "1.7.0"); err != nil {
		t.Fatal(err)
	}
	m, err := LoadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	if m.Attribution != nil || m.Package.License != "" {
		t.Errorf("the scaffold declares licence %q, attribution %+v", m.Package.License, m.Attribution)
	}
	data, err := os.ReadFile(filepath.Join(dir, ManifestFile))
	if err != nil {
		t.Fatal(err)
	}
	// Uncommented, the example is a valid table.
	example := regexp.MustCompile(`(?m)^# ?`).ReplaceAllString(string(data)[strings.Index(string(data), "# [attribution]"):], "")
	if err := os.WriteFile(filepath.Join(dir, ManifestFile), []byte(licenceManifest("MIT", example)), 0o644); err != nil {
		t.Fatal(err)
	}
	if m, err = LoadManifest(dir); err != nil {
		t.Fatal(err)
	}
	if problems := m.Attribution.Problems(nil); len(problems) > 0 {
		t.Errorf("example has problems: %v", problems)
	}
}
