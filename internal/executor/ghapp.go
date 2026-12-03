package executor

import (
	"bytes"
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
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// GitHub App installation tokens for an agent child (M-COUNTING-HOUSE-DISCIPLINE
// D3, read mode).
//
// A long-lived read token shared by every task can read every repository it
// was granted, until someone remembers to rotate it. An installation token
// minted per task reads ONE repository, carries contents:read only (GitHub
// enforces the narrowing at mint time, whatever else the app may hold), and
// expires within the hour. The job holds the app's private key; the child gets
// only the minted token, through the same URL-scoped credential file.
//
// The key is as strong as the app's permissions. Configure an app that has
// contents:read and nothing else, so the key itself can only ever mint read
// tokens; never the fleet's read/write app.

// ErrAppNotInstalled is returned when the app has no installation on the repository.
var ErrAppNotInstalled = errors.New("the GitHub App is not installed on the repository")

// GitHubAppMinter mints repository-scoped installation tokens for one app.
type GitHubAppMinter struct {
	// Issuer is the app's App ID or Client ID (GitHub accepts either as iss).
	Issuer string
	Key    *rsa.PrivateKey
	// APIBase is the REST root, e.g. https://api.github.com.
	APIBase string
	Client  *http.Client
	// Now is the clock; nil means time.Now.
	Now func() time.Time
}

// ParseGitHubAppKey parses the PEM private key GitHub generates for an app
// (PKCS#1 "RSA PRIVATE KEY"; PKCS#8 is accepted too). The error never quotes
// the input.
func ParseGitHubAppKey(pemText string) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode([]byte(strings.TrimSpace(pemText)))
	if block == nil {
		block = decodeFlattenedPEM(pemText)
	}
	if block == nil {
		return nil, errors.New("github app key: no PEM block")
	}
	if k, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return k, nil
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("github app key: not an RSA private key (%s block)", block.Type)
	}
	k, ok := parsed.(*rsa.PrivateKey)
	if !ok {
		return nil, fmt.Errorf("github app key: PKCS#8 key is %T, want RSA", parsed)
	}
	return k, nil
}

// decodeFlattenedPEM reads a PEM block whose line breaks were replaced by
// spaces, the form a key takes when pasted into a single-line password field
// (1Password stores the fleet's app key so). nil when the text is not one.
func decodeFlattenedPEM(text string) *pem.Block {
	text = strings.TrimSpace(text)
	if !strings.HasPrefix(text, "-----BEGIN ") {
		return nil
	}
	rest := strings.TrimPrefix(text, "-----BEGIN ")
	typ, rest, ok := strings.Cut(rest, "-----")
	if !ok {
		return nil
	}
	body, tail, ok := strings.Cut(rest, "-----END "+typ+"-----")
	if !ok || strings.TrimSpace(tail) != "" {
		return nil
	}
	der, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(body), ""))
	if err != nil {
		return nil
	}
	return &pem.Block{Type: typ, Bytes: der}
}

// GitHubRepoCoordinates returns the host, owner and name of an https
// repository URL, ok=false for anything else.
func GitHubRepoCoordinates(repoURL string) (host, owner, name string, ok bool) {
	scopes := GitCredentialScopes(repoURL)
	if len(scopes) == 0 {
		return "", "", "", false
	}
	u, err := url.Parse(scopes[0])
	if err != nil {
		return "", "", "", false
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", "", false
	}
	return u.Host, parts[0], parts[1], true
}

// MintRepoReadToken returns an installation token that can read owner/name's
// contents and nothing else, and when it expires.
func (m *GitHubAppMinter) MintRepoReadToken(ctx context.Context, owner, name string) (string, time.Time, error) {
	jwt, err := m.appJWT()
	if err != nil {
		return "", time.Time{}, err
	}
	var inst struct {
		ID int64 `json:"id"`
	}
	path := "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(name) + "/installation"
	status, err := m.call(ctx, http.MethodGet, path, jwt, nil, &inst)
	if status == http.StatusNotFound {
		return "", time.Time{}, fmt.Errorf("%w: %s/%s", ErrAppNotInstalled, owner, name)
	}
	if err != nil {
		return "", time.Time{}, err
	}
	if inst.ID == 0 {
		return "", time.Time{}, fmt.Errorf("github app: no installation id for %s/%s", owner, name)
	}
	req := map[string]any{
		"repositories": []string{name},
		"permissions":  map[string]string{"contents": "read"},
	}
	var tok struct {
		Token       string            `json:"token"`
		ExpiresAt   time.Time         `json:"expires_at"`
		Permissions map[string]string `json:"permissions"`
	}
	if _, err := m.call(ctx, http.MethodPost, fmt.Sprintf("/app/installations/%d/access_tokens", inst.ID), jwt, req, &tok); err != nil {
		return "", time.Time{}, err
	}
	if tok.Token == "" {
		return "", time.Time{}, errors.New("github app: token response carried no token")
	}
	// GitHub narrows to what was asked or refuses; a wider grant is a contract
	// break we will not hand to a child.
	for perm, level := range tok.Permissions {
		if perm != "contents" && perm != "metadata" || level != "read" {
			return "", time.Time{}, fmt.Errorf("github app: minted token carries %s:%s, want contents:read only", perm, level)
		}
	}
	return tok.Token, tok.ExpiresAt, nil
}

// appJWT is the RS256 app assertion: issued a minute in the past (GitHub's
// advice for clock drift), valid nine minutes (the cap is ten).
func (m *GitHubAppMinter) appJWT() (string, error) {
	if m.Issuer == "" || m.Key == nil {
		return "", errors.New("github app: issuer and key are required")
	}
	now := time.Now
	if m.Now != nil {
		now = m.Now
	}
	t := now()
	enc := base64.RawURLEncoding
	header := enc.EncodeToString([]byte(`{"alg":"RS256","typ":"JWT"}`))
	claims, err := json.Marshal(map[string]any{
		"iat": t.Add(-time.Minute).Unix(),
		"exp": t.Add(9 * time.Minute).Unix(),
		"iss": m.Issuer,
	})
	if err != nil {
		return "", err
	}
	signing := header + "." + enc.EncodeToString(claims)
	sum := sha256.Sum256([]byte(signing))
	sig, err := rsa.SignPKCS1v15(rand.Reader, m.Key, crypto.SHA256, sum[:])
	if err != nil {
		return "", fmt.Errorf("github app: signing: %w", err)
	}
	return signing + "." + enc.EncodeToString(sig), nil
}

// call does one GitHub REST call and decodes a 2xx body into out. It returns
// the status so the caller can tell a missing installation from a failure.
func (m *GitHubAppMinter) call(ctx context.Context, method, path, jwt string, body, out any) (int, error) {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimSuffix(m.APIBase, "/")+path, rd)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", "Bearer "+jwt)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	client := m.Client
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, fmt.Errorf("github app: %s %s: %w", method, path, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return resp.StatusCode, fmt.Errorf("github app: %s %s: reading body: %w", method, path, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		var e struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(data, &e)
		return resp.StatusCode, fmt.Errorf("github app: %s %s: HTTP %d %s", method, path, resp.StatusCode, e.Message)
	}
	if err := json.Unmarshal(data, out); err != nil {
		return resp.StatusCode, fmt.Errorf("github app: %s %s: decoding: %w", method, path, err)
	}
	return resp.StatusCode, nil
}
