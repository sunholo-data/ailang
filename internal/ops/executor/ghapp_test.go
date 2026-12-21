package executor

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// testAppKey is one RSA key shared by the tests in this file; generating one
// per test costs ~100ms each.
var testAppKey = sync.OnceValue(func() *rsa.PrivateKey {
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}
	return k
})

// fakeGitHubApp serves the two calls a mint makes. installed lists the
// repositories the app is installed on; grant is the permissions the token
// response reports.
type fakeGitHubApp struct {
	t         *testing.T
	pub       *rsa.PublicKey
	installed map[string]bool
	grant     map[string]string
	asked     map[string]any // the access_tokens request body
	iss       string
}

func (f *fakeGitHubApp) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.checkJWT(r.Header.Get("Authorization"))
	switch {
	case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/installation"):
		repo := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/repos/"), "/installation")
		if !f.installed[repo] {
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"message":"Not Found"}`)
			return
		}
		_, _ = io.WriteString(w, `{"id":4242}`)
	case r.Method == http.MethodPost && r.URL.Path == "/app/installations/4242/access_tokens":
		f.asked = map[string]any{}
		_ = json.NewDecoder(r.Body).Decode(&f.asked)
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"token": "ghs_minted", "expires_at": "2026-12-02T13:00:00Z", "permissions": f.grant,
		})
	default:
		f.t.Errorf("unexpected call %s %s", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusTeapot)
	}
}

// checkJWT verifies the RS256 signature and that the assertion lives inside
// GitHub's ten-minute window.
func (f *fakeGitHubApp) checkJWT(auth string) {
	parts := strings.Split(strings.TrimPrefix(auth, "Bearer "), ".")
	if len(parts) != 3 {
		f.t.Fatalf("Authorization is not a bearer JWT: %q", auth)
	}
	sig, _ := base64.RawURLEncoding.DecodeString(parts[2])
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err := rsa.VerifyPKCS1v15(f.pub, crypto.SHA256, sum[:], sig); err != nil {
		f.t.Fatalf("JWT signature does not verify: %v", err)
	}
	raw, _ := base64.RawURLEncoding.DecodeString(parts[1])
	var c struct {
		Iat, Exp int64
		Iss      string
	}
	if err := json.Unmarshal(raw, &c); err != nil {
		f.t.Fatal(err)
	}
	if c.Iss != f.iss || c.Exp-c.Iat > 600 || c.Exp <= c.Iat {
		f.t.Fatalf("JWT claims iss=%q iat=%d exp=%d: want iss %q and a window of at most ten minutes", c.Iss, c.Iat, c.Exp, f.iss)
	}
}

func newFakeApp(t *testing.T) (*fakeGitHubApp, *GitHubAppMinter) {
	f := &fakeGitHubApp{
		t: t, pub: &testAppKey().PublicKey, iss: "5553522",
		installed: map[string]bool{"sunholo-data/daneel": true},
		grant:     map[string]string{"contents": "read", "metadata": "read"},
	}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	return f, &GitHubAppMinter{Issuer: "5553522", Key: testAppKey(), APIBase: srv.URL, Client: srv.Client()}
}

func TestMintRepoReadToken_OneRepoContentsReadOnly(t *testing.T) {
	f, m := newFakeApp(t)
	token, expires, err := m.MintRepoReadToken(context.Background(), "sunholo-data", "daneel")
	if err != nil {
		t.Fatal(err)
	}
	if token != "ghs_minted" || !expires.Equal(time.Date(2026, 12, 2, 13, 0, 0, 0, time.UTC)) {
		t.Fatalf("token=%q expires=%v", token, expires)
	}
	repos, _ := f.asked["repositories"].([]any)
	perms, _ := f.asked["permissions"].(map[string]any)
	if len(repos) != 1 || repos[0] != "daneel" || len(perms) != 1 || perms["contents"] != "read" {
		t.Fatalf("the mint must ask for this one repository and contents:read only: %v", f.asked)
	}
}

func TestMintRepoReadToken_NotInstalled(t *testing.T) {
	_, m := newFakeApp(t)
	_, _, err := m.MintRepoReadToken(context.Background(), "sunholo-data", "elsewhere")
	if !errors.Is(err, ErrAppNotInstalled) {
		t.Fatalf("err = %v, want ErrAppNotInstalled", err)
	}
}

func TestMintRepoReadToken_RefusesAWiderGrant(t *testing.T) {
	for _, grant := range []map[string]string{
		{"contents": "write"},
		{"contents": "read", "issues": "write"},
		{"contents": "read", "workflows": "read"},
	} {
		f, m := newFakeApp(t)
		f.grant = grant
		if tok, _, err := m.MintRepoReadToken(context.Background(), "sunholo-data", "daneel"); err == nil || tok != "" {
			t.Errorf("grant %v: token=%q err=%v, want refused", grant, tok, err)
		}
	}
}

func TestParseGitHubAppKey(t *testing.T) {
	k := testAppKey()
	pkcs1 := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(k)})
	der, err := x509.MarshalPKCS8PrivateKey(k)
	if err != nil {
		t.Fatal(err)
	}
	pkcs8 := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
	// 1Password's single-line field stores the key with its line breaks as spaces.
	flattened := strings.Join(strings.Fields(string(pkcs1)), " ")
	if strings.Contains(flattened, "\n") || !strings.HasPrefix(flattened, "-----BEGIN RSA PRIVATE KEY----- ") {
		t.Fatal("the flattened fixture still has line breaks")
	}
	for name, text := range map[string]string{"pkcs1": string(pkcs1) + "\n", "pkcs8": string(pkcs8), "single-line": flattened} {
		got, err := ParseGitHubAppKey(text)
		if err != nil || !got.Equal(k) {
			t.Errorf("%s: err=%v", name, err)
		}
	}
	for _, bad := range []string{"", "secret-looking-garbage", "-----BEGIN RSA PRIVATE KEY-----\nAAAA\n-----END RSA PRIVATE KEY-----"} {
		_, err := ParseGitHubAppKey(bad)
		if err == nil || (bad != "" && strings.Contains(err.Error(), bad)) {
			t.Errorf("ParseGitHubAppKey(%q): err=%v, want an error that does not quote the input", bad, err)
		}
	}
}

func TestGitHubRepoCoordinates(t *testing.T) {
	for _, c := range []struct {
		url, host, owner, name string
		ok                     bool
	}{
		{"https://github.com/sunholo-data/daneel.git", "github.com", "sunholo-data", "daneel", true},
		{"https://github.com/sunholo-data/sunholo-data.github.io", "github.com", "sunholo-data", "sunholo-data.github.io", true},
		{"git@gh-deploy-key:sunholo-data/daneel-memory.git", "", "", "", false},
		{"https://github.com/sunholo-data", "", "", "", false},
		{"https://github.com/a/b/c", "", "", "", false},
	} {
		h, o, n, ok := GitHubRepoCoordinates(c.url)
		if h != c.host || o != c.owner || n != c.name || ok != c.ok {
			t.Errorf("GitHubRepoCoordinates(%q) = %q %q %q %v", c.url, h, o, n, ok)
		}
	}
}

func TestChildGitAppKeyIsNeverInherited(t *testing.T) {
	if !IsCredentialName("AILANG_CHILD_GIT_APP_KEY") || !IsCredentialName("AILANG_CHILD_GIT_READ_TOKEN") {
		t.Fatal("the app key and read token must be credential-shaped, so the child's env never carries them")
	}
}
