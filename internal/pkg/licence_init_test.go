package pkg

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const mitText = "MIT License\n\nCopyright (c) 2020 Example\n\nPermission is hereby granted, free of charge, to any person obtaining a copy\n"

// repoApache is the Apache text as a repository keeps it, with its own copyright line.
var repoApache = strings.Replace(apacheText, "Copyright [yyyy] [name of copyright owner]", "Copyright 2024 Example Authors", 1)

func TestInitLicence(t *testing.T) {
	cases := []struct {
		name, requested string
		repo            map[string]string // files relative to the repository; the package is pkgs/new
		id              string
		proposed        bool
		text            string // LICENSE after init; "" = no file
		note            string
		codes           string // PUB033/PUB034 that remain
	}{
		{name: "nothing there", id: "Apache-2.0", proposed: true, text: apacheText, note: "To use another licence"},
		{name: "Apache by name, any case", requested: "apache-2.0", id: "Apache-2.0", text: apacheText},
		{name: "text not carried", requested: "MIT", id: "MIT", note: "Add its text as LICENSE", codes: "PUB034"},
		{name: "expression", requested: "MIT OR Apache-2.0", id: "MIT OR Apache-2.0", note: "Add its text as LICENSE", codes: "PUB034"},
		{name: "package has another licence", repo: map[string]string{"pkgs/new/LICENSE": mitText},
			text: mitText, note: "Set license in ailang.toml", codes: "PUB033"},
		{name: "package has it, author names it", requested: "MIT", repo: map[string]string{"pkgs/new/LICENSE": mitText},
			id: "MIT", text: mitText, note: "left unchanged"},
		{name: "author names Apache beside another file", requested: "Apache-2.0", repo: map[string]string{"pkgs/new/LICENSE": mitText},
			id: "Apache-2.0", text: mitText, note: "left unchanged"},
		{name: "package has Apache", repo: map[string]string{"pkgs/new/LICENSE": repoApache},
			id: "Apache-2.0", proposed: true, text: repoApache, note: "same licence"},
		{name: "repository has Apache", repo: map[string]string{"LICENSE": repoApache},
			id: "Apache-2.0", proposed: true, text: repoApache, note: "same licence"},
		{name: "repository has another licence", repo: map[string]string{"COPYING": "GNU GENERAL PUBLIC LICENSE\n"},
			note: "only files in the package are published", codes: "PUB033 PUB034"},
		{name: "the nearest file counts", repo: map[string]string{"LICENSE": repoApache, "pkgs/licence.txt": mitText},
			note: "licence.txt", codes: "PUB033 PUB034"},
		{name: "two licence files", repo: map[string]string{"LICENSE-APACHE": repoApache, "LICENSE-MIT": mitText},
			note: "LICENSE-MIT", codes: "PUB033 PUB034"},
		{name: "a folder of texts", repo: map[string]string{"LICENSES/MIT.txt": mitText}, note: "LICENSES", codes: "PUB033 PUB034"},
		{name: "Apache with an exception added", repo: map[string]string{"LICENSE": repoApache + "\n---- Exceptions ----\nAs an exception, ...\n"},
			note: "Found", codes: "PUB033 PUB034"},
		{name: "unrelated names", repo: map[string]string{"licensing.md": "x", "license_check.go": "x"},
			id: "Apache-2.0", proposed: true, text: apacheText},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			dir := filepath.Join(root, "pkgs", "new")
			for path, content := range c.repo {
				writeInitFile(t, filepath.Join(root, path), content)
			}
			writeInitFile(t, filepath.Join(root, ".git"), "gitdir: elsewhere\n") // as in a worktree

			choice, err := ChooseInitLicence(dir, c.requested) // the folder need not exist yet
			if err != nil {
				t.Fatal(err)
			}
			writeInitFile(t, filepath.Join(dir, "core.ail"), "module test/fresh/core\n")
			if err := InitManifest(dir, "test/fresh", "1.8.0", choice); err != nil {
				t.Fatal(err)
			}
			m, err := LoadManifest(dir)
			if err != nil {
				t.Fatal(err)
			}
			if m.Package.License != c.id || choice.ID != c.id {
				t.Errorf("license = %q (choice %q), want %q", m.Package.License, choice.ID, c.id)
			}
			manifest := readInitFile(t, filepath.Join(dir, ManifestFile))
			if got := strings.Contains(manifest, "a starting choice"); got != c.proposed {
				t.Errorf("marked as a starting choice = %v, want %v:\n%s", got, c.proposed, manifest)
			}
			if c.id == "" && !strings.Contains(manifest, `# license = "<SPDX id>"`) {
				t.Errorf("the open choice is not visible:\n%s", manifest)
			}
			if got := readInitFile(t, filepath.Join(dir, "LICENSE")); got != c.text {
				t.Errorf("LICENSE has %d bytes, want %d", len(got), len(c.text))
			}
			licence, notes := choice.Summary()
			if printed := licence + "\n" + strings.Join(notes, "\n"); !strings.Contains(printed, c.note) || !strings.Contains(printed, c.id) {
				t.Errorf("printed %q, want %q and %q", printed, c.id, c.note)
			}

			// A new package passes its own licence checks, except attribution.
			codes := licenceCodes(licenceReport{}.of(t, dir).Badges)
			if len(codes["PUB035"]) != 1 {
				t.Errorf("attribution was declared for the author: %v", codes)
			}
			delete(codes, "PUB035")
			var left []string
			for _, code := range []string{"PUB033", "PUB034", "PUB036", "PUB037", "PUB038", "PUB039"} {
				if len(codes[code]) > 0 {
					left = append(left, code)
				}
			}
			if got := strings.Join(left, " "); got != c.codes {
				t.Errorf("findings %q, want %q: %v", got, c.codes, codes)
			}
		})
	}
}

func TestInitLicenceRejectsUnknownNames(t *testing.T) {
	for _, bad := range []string{"Apache 2", "Proprietary", "NOASSERTION"} {
		if _, err := ChooseInitLicence(t.TempDir(), bad); err == nil || !strings.Contains(err.Error(), "spdx.org") {
			t.Errorf("%q: err = %v", bad, err)
		}
	}
}

// A licence file above a folder that is in no repository says nothing about it.
func TestInitLicenceOutsideARepository(t *testing.T) {
	root := t.TempDir()
	writeInitFile(t, filepath.Join(root, "LICENSE"), mitText)
	for dir := root; dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
			t.Skip("the temporary folder is in a git repository")
		}
	}
	c, err := ChooseInitLicence(filepath.Join(root, "new"), "")
	if err != nil || c.ID != StartingLicence || len(c.Found) != 0 {
		t.Errorf("choice = %+v, %v", c, err)
	}
}

func TestInitLicenceNeverReplacesAFile(t *testing.T) {
	dir := t.TempDir()
	c, err := ChooseInitLicence(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	writeInitFile(t, filepath.Join(dir, "LICENSE"), mitText) // appears after the choice
	if err := c.WriteText(dir); err == nil {
		t.Error("no error for an existing LICENSE")
	}
	if readInitFile(t, filepath.Join(dir, "LICENSE")) != mitText {
		t.Error("LICENSE was replaced")
	}
}

func TestIsApacheText(t *testing.T) {
	terms, _, _ := strings.Cut(apacheText, "   APPENDIX:")
	for name, text := range map[string]string{
		"official": apacheText, "SPDX layout": licenceText(t, "Apache-2.0"), "with a copyright line": repoApache,
		"without the appendix": terms, "Windows line ends": strings.ReplaceAll(apacheText, "\n", "\r\n"),
	} {
		if !isApacheText(text) {
			t.Errorf("%s: not recognised", name)
		}
	}
	for name, text := range map[string]string{
		"empty": "", "MIT": mitText, "added terms": apacheText + "\nCommons Clause\n",
		"changed terms": strings.Replace(apacheText, "royalty-free", "royalty-bearing", 1),
	} {
		if isApacheText(text) {
			t.Errorf("%s: taken for the Apache licence", name)
		}
	}
}

// Packing for a publish adds no licence that the author did not state, even if
// a licence file is there to guess from.
func TestPackingFillsInNoLicence(t *testing.T) {
	dir := packAndExtract(t, writePackage(t, goodPackage(t, map[string]string{ManifestFile: licenceManifest("", declaredNone)})))
	m, err := LoadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	r := licenceReport{mode: ModeServer}.of(t, dir)
	if m.Package.License != "" || r.Licence.License != "" {
		t.Errorf("licence = %q, reported %q; the author stated none", m.Package.License, r.Licence.License)
	}
	if len(licenceCodes(r.Badges)["PUB033"]) != 1 || len(licenceCodes(r.Gates)) != 0 {
		t.Errorf("want PUB033 as a warning only: badges %v, gates %v", r.Badges, r.Gates)
	}
}

func writeInitFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// readInitFile returns "" for a file that is not there.
func readInitFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(data)
}
