package config

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/sunholo-data/ailang/internal/testutil"
)

func TestCacheRoot(t *testing.T) {
	home := t.TempDir()
	xdg := filepath.Join(home, "xdg")
	named := filepath.Join(home, "named")
	for _, tc := range []struct {
		name, dir, xdg, home string
		want                 string
		explicit, fails      bool
	}{
		{"home", "", "", home, filepath.Join(home, ".cache", "ailang"), false, false},
		{"XDG_CACHE_HOME", "", xdg, home, filepath.Join(xdg, "ailang"), false, false},
		{"a relative XDG_CACHE_HOME is ignored", "", "xdg", home, filepath.Join(home, ".cache", "ailang"), false, false},
		{"AILANG_CACHE_DIR wins", named, xdg, home, named, true, false},
		{"a relative AILANG_CACHE_DIR", "named", xdg, home, "", true, true},
		{"nothing set", "", "", "", "", false, true},
		{"a relative home", "", "", "home", "", false, true},
	} {
		t.Setenv(EnvCacheDir, tc.dir)
		t.Setenv("XDG_CACHE_HOME", tc.xdg)
		testutil.SetHomeDir(t, tc.home)
		dir, explicit, err := CacheRoot()
		if dir != tc.want || explicit != tc.explicit || (err != nil) != tc.fails {
			t.Errorf("%s: %q, %v, %v; want %q, %v, error %v", tc.name, dir, explicit, err, tc.want, tc.explicit, tc.fails)
		}
		if tc.fails && !tc.explicit && !errors.Is(err, ErrNoCacheRoot) {
			t.Errorf("%s: %v is not ErrNoCacheRoot", tc.name, err)
		}
	}
}
