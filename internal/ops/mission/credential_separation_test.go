package mission

import (
	"bufio"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

// CREDENTIAL SEPARATION IS ENFORCED HERE, NOT REMEMBERED.
//
// Every local `claude` runs on ONE setup-token, CLAUDE_CODE_OAUTH_TOKEN, exported by ~/.zshenv from
// ~/.config/ailang/secrets.env: Mark's interactive (herdr) sessions, the mission loops, and the World
// agents they launch (43 of 43 processes measured 2026-12-16 carry the same token). A setup-token
// has no refresh token, so sharing it is safe. Cloud executors hold their own setup-tokens.
//
// The REFRESHABLE login (keychain / ~/.claude/.credentials.json) is what a `claude` falls back to
// when that variable is missing.
// A login carries a refresh token. When a process refreshes it, the token rotates and every
// other copy dies ("OAuth session expired and could not be refreshed"), or a
// failed refresh blanks it. That has happened repeatedly: 2026-09-06 (a blanked keychain, 25h of
// loop failures), 2026-10-07 (loops on the login, 16h), and 2026-12-16 (a mission quota
// fallback that stripped CLAUDE_CODE_OAUTH_TOKEN and ran `claude -p /usage` on the login from
// launchd, added 2026-12-08 in 4a0668a1e, and a blanked ~/.claude/.credentials.json that morning).
// Each time the rule was written down and later undone by a change that did not know it, so
// the rule is now this test.
//
// Banned in repo CODE (comments and docs may discuss them):
//   - removing CLAUDE_CODE_OAUTH_TOKEN from a child environment (the child then falls back
//     to the personal login);
//   - running `claude -p /usage` (it reads subscription windows only with the personal login).
//
// Reading the login's stored ACCESS token over HTTP (anthropicOAuthTokens) is allowed: it never
// refreshes or writes. If you have a real need that trips this test, add a holder of your own
// (a new `claude setup-token`) instead of widening the allowlist.
func TestNoMissionCodeRunsClaudeOnTheLogin(t *testing.T) {
	_, self, _, _ := runtime.Caller(0)
	root := filepath.Clean(filepath.Join(filepath.Dir(self), "..", "..", ".."))

	banned := []struct {
		re  *regexp.Regexp
		why string
	}{
		{regexp.MustCompile(`HasPrefix\([^)]*"CLAUDE_CODE_OAUTH_TOKEN=`), "filters CLAUDE_CODE_OAUTH_TOKEN out of a child env"},
		{regexp.MustCompile(`Unsetenv\(\s*"CLAUDE_CODE_OAUTH_TOKEN"`), "unsets CLAUDE_CODE_OAUTH_TOKEN"},
		{regexp.MustCompile(`\bunset\b[^#\n]*\bCLAUDE_CODE_OAUTH_TOKEN\b`), "unsets CLAUDE_CODE_OAUTH_TOKEN"},
		{regexp.MustCompile(`(^|\s)-u\s+CLAUDE_CODE_OAUTH_TOKEN\b`), "env -u CLAUDE_CODE_OAUTH_TOKEN"},
		{regexp.MustCompile(`"claude"\s*,\s*"-p"\s*,\s*"/usage"`), "execs `claude -p /usage`"},
		{regexp.MustCompile(`\bclaude\s+-p\s+['"]?/usage\b`), "runs `claude -p /usage`"},
	}
	dirs := []string{"cmd", "internal", "tools", "scripts", ".claude/hooks", ".claude/skills"}
	exts := map[string]string{".go": "//", ".sh": "#", ".bash": "#", ".py": "#"}

	scanned := 0
	for _, d := range dirs {
		_ = filepath.WalkDir(filepath.Join(root, d), func(path string, e os.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if e.IsDir() {
				switch e.Name() {
				case "node_modules", "testdata", ".git", "vendor":
					return filepath.SkipDir
				}
				return nil
			}
			comment, ok := exts[filepath.Ext(path)]
			if !ok || filepath.Clean(path) == filepath.Clean(self) {
				return nil
			}
			f, err := os.Open(path)
			if err != nil {
				return nil
			}
			defer f.Close()
			scanned++
			sc := bufio.NewScanner(f)
			sc.Buffer(make([]byte, 1024*1024), 1024*1024)
			for n := 1; sc.Scan(); n++ {
				line := strings.TrimSpace(sc.Text())
				if strings.HasPrefix(line, comment) {
					continue
				}
				for _, b := range banned {
					if b.re.MatchString(line) {
						rel, _ := filepath.Rel(root, path)
						t.Errorf("%s:%d %s — this puts the personal Claude login in a fleet process "+
							"(see the rule at the top of credential_separation_test.go): %s", rel, n, b.why, line)
					}
				}
			}
			return nil
		})
	}
	if scanned < 100 {
		t.Fatalf("scanned only %d files under %s — the guard is not seeing the repo", scanned, root)
	}
}
