//go:build !ailang_lang

package main

import (
	"context"
	"encoding/json"
	"flag"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/effects"
)

// serve-api gains --net-allow-domains / --net-timeout / --stream-allow-domains,
// registered by the same helper as `ailang run` and fed through the same
// runner.SetupNet. Before, `serve-api --caps Net --net-allow-domains x` exited
// with "flag provided but not defined" and a Net route reached any host
// (Daneel, 2026-10-26).

// The shared helper parses every flag into the options SetupNet consumes.
func TestNetDestFlags_Parse(t *testing.T) {
	fs := flag.NewFlagSet("t", flag.ContinueOnError)
	nd := registerNetDestFlags(fs)
	if err := fs.Parse([]string{
		"--net-allow-domains", "a.example,api.example:8443",
		"--net-timeout", "5m",
		"--net-max-bytes", "50MB",
		"--stream-allow-domains", "ws.example",
	}); err != nil {
		t.Fatal(err)
	}
	opts := nd.netOptions(true, false, true)
	if opts.AllowDomains != "a.example,api.example:8443" || opts.Timeout != "5m" || opts.MaxBytes != "50MB" {
		t.Errorf("netOptions = %+v", opts)
	}
	if !opts.AllowHTTP || opts.AllowLocalhost || !opts.AllowMetadata {
		t.Errorf("command switches not passed through: %+v", opts)
	}
	if *nd.streamAllowDomains != "ws.example" {
		t.Errorf("stream allowlist = %q", *nd.streamAllowDomains)
	}
}

// serve-api's flag set defines the shared flags (an undefined flag would
// os.Exit(2) the test binary), and a bad --net-timeout is refused before the
// server listens, by the same validation `run` uses. (--process-timeout
// without --caps Process is a later refusal: a backstop so that a lost
// --net-timeout check fails this test instead of starting a server.)
func TestServeAPINetDestFlags_Defined(t *testing.T) {
	err := serveAPICommand([]string{"--caps", "Net", "--net-allow-domains", "a.example", "--stream-allow-domains", "ws.example", "--net-timeout", "soon", "--process-timeout", "1s", t.TempDir()})
	if err == nil || !strings.Contains(err.Error(), "invalid --net-timeout") {
		t.Fatalf("err = %v, want the shared --net-timeout refusal", err)
	}
}

// The serve-api effect context carries the allowlists and timeout, on top of
// serve-api's own http/loopback/metadata defaults.
func TestSetupServeAPINetStream_Config(t *testing.T) {
	fs := flag.NewFlagSet("t", flag.ContinueOnError)
	nd := registerNetDestFlags(fs)
	if err := fs.Parse([]string{"--net-allow-domains", "a.example, b.example:8443", "--net-timeout", "90s", "--stream-allow-domains", "ws.example"}); err != nil {
		t.Fatal(err)
	}
	effCtx := effects.NewEffContext(nil)
	effCtx.Grant(effects.NewCapability("Net"))
	effCtx.Grant(effects.NewCapability("Stream"))
	if err := setupServeAPINetStream(effCtx, nd); err != nil {
		t.Fatal(err)
	}
	n := effCtx.Net
	if strings.Join(n.AllowedDomains, ",") != "a.example,b.example:8443" || n.Timeout != 90*time.Second {
		t.Errorf("Net allowlist %q timeout %v", n.AllowedDomains, n.Timeout)
	}
	if !n.AllowHTTP || !n.AllowLocalhost || !n.AllowMetadata {
		t.Errorf("serve-api Net defaults lost: %+v", n)
	}
	s := effCtx.Stream
	if s == nil || strings.Join(s.AllowedDomains, ",") != "ws.example" || !s.AllowHTTP || !s.AllowLocalhost {
		t.Errorf("Stream = %+v", s)
	}
}

const netAllowServeProg = `module api/fetch
import std/net (httpRequest)

export func fetch(u: string) -> string ! {Net} = match httpRequest("GET", u, [], "") {
  Ok(resp) => "BODY:${resp.body}",
  Err(DisallowedHost(m)) => "DISALLOWED:${m}",
  Err(Transport(m)) => "TRANSPORT:${m}",
  Err(_) => "OTHER"
}
`

// proxyRecorder is an HTTP forward proxy on loopback that answers every
// request itself. serve-api reaches it through HTTP_PROXY, so http://a.example
// and http://b.example are never resolved or dialled: no real network.
type proxyRecorder struct {
	mu    sync.Mutex
	hosts []string
}

func (p *proxyRecorder) seen() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return strings.Join(p.hosts, ",")
}

func startProxyRecorder(t *testing.T) (*proxyRecorder, string) {
	t.Helper()
	rec := &proxyRecorder{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec.mu.Lock()
		rec.hosts = append(rec.hosts, r.Host)
		rec.mu.Unlock()
		if r.URL.Path == "/slow" {
			time.Sleep(time.Second)
		}
		_, _ = w.Write([]byte("from-" + r.Host))
	}))
	t.Cleanup(srv.Close)
	_, port, _ := net.SplitHostPort(srv.Listener.Addr().String())
	return rec, "http://127.0.0.1:" + port
}

// startServeAPINet runs the checkout binary's serve-api with --caps Net and
// the given flags, routed through proxyURL, and returns a fetch(url) caller.
func startServeAPINet(t *testing.T, proxyURL string, flags ...string) func(string) string {
	t.Helper()
	binary := buildAilang(t)
	moduleRoot := t.TempDir()
	modulePath := filepath.Join(moduleRoot, "api", "fetch.ail")
	if err := os.MkdirAll(filepath.Dir(modulePath), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(modulePath, []byte(netAllowServeProg), 0644); err != nil {
		t.Fatal(err)
	}
	port := freePort(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	args := append(append([]string{"serve-api", "--port", port, "--caps", "Net"}, flags...), moduleRoot)
	cmd := exec.CommandContext(ctx, binary, args...)
	// Last value wins in exec.Cmd.Env: force the proxy route for every target.
	cmd.Env = append(os.Environ(), "HTTP_PROXY="+proxyURL, "http_proxy="+proxyURL, "NO_PROXY=", "no_proxy=")
	var stderr serveAPIDebugBuffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		cancel()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		cancel()
	})
	base := "http://127.0.0.1:" + port
	waitForServer(t, base+"/api/_health", &stderr)
	return func(target string) string {
		t.Helper()
		payload, _ := json.Marshal(map[string]any{"args": []string{target}})
		resp, err := http.Post(base+"/api/api/fetch/fetch", "application/json", strings.NewReader(string(payload)))
		if err != nil {
			t.Fatalf("POST: %v; stderr:\n%s", err, stderr.String())
		}
		defer resp.Body.Close()
		var body map[string]any
		if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
			t.Fatalf("decode: %v; stderr:\n%s", err, stderr.String())
		}
		s, _ := body["result"].(string)
		if s == "" {
			t.Fatalf("no string result: %v; stderr:\n%s", body, stderr.String())
		}
		return s
	}
}

// A serve-api route granted Net with --net-allow-domains=a.example reaches
// a.example and is refused b.example, which never leaves the process. The
// control (no allowlist) proves b.example is otherwise reachable here.
func TestServeAPINetAllowDomains_EndToEnd(t *testing.T) {
	rec, proxyURL := startProxyRecorder(t)

	open := startServeAPINet(t, proxyURL)
	if got := open("http://b.example/x"); got != "BODY:from-b.example" {
		t.Fatalf("control without an allowlist: %s, want BODY:from-b.example", got)
	}

	rec.mu.Lock()
	rec.hosts = nil
	rec.mu.Unlock()
	fetch := startServeAPINet(t, proxyURL, "--net-allow-domains", "a.example")
	if got := fetch("http://a.example/x"); got != "BODY:from-a.example" {
		t.Errorf("a.example (allowlisted): %s, want BODY:from-a.example", got)
	}
	if got := fetch("http://b.example/x"); !strings.HasPrefix(got, "DISALLOWED:") || !strings.Contains(got, "b.example") {
		t.Errorf("b.example (not allowlisted): %s, want DISALLOWED naming b.example", got)
	}
	if got := rec.seen(); got != "a.example" {
		t.Errorf("proxy saw %q, want only a.example (b.example must be refused before any request)", got)
	}
}

// --net-timeout reaches the serve-api Net client: a 1s upstream fails under
// 200ms and succeeds under the 30s default.
func TestServeAPINetTimeout_EndToEnd(t *testing.T) {
	_, proxyURL := startProxyRecorder(t)

	short := startServeAPINet(t, proxyURL, "--net-timeout", "200ms")
	if got := short("http://a.example/slow"); !strings.HasPrefix(got, "TRANSPORT:") {
		t.Errorf("--net-timeout 200ms against a 1s upstream: %s, want TRANSPORT (timeout)", got)
	}
	def := startServeAPINet(t, proxyURL)
	if got := def("http://a.example/slow"); got != "BODY:from-a.example" {
		t.Errorf("default timeout against a 1s upstream: %s, want BODY:from-a.example", got)
	}
}
