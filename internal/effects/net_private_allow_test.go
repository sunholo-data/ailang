package effects

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// M-NET-PUBLIC-PRIVATE-ALLOWLIST: SSRF security tests for operator-allowlisted
// private CIDRs and private hosts under Net[scope=public] and bare Net.
//
// Every network test uses an in-process httptest listener + hit counter oracle:
// a refusal that still reached /final is an immediate test failure.

const (
	privateAllowedIP    = "10.20.4.12"
	privateDisallowedIP = "10.99.0.5"
	privateIPv6Allowed  = "fd12:3456::42"
	cgnatAllowedIP      = "100.64.1.10"
	awsIMDSv6IP         = "fd00:ec2::254"
)

type privateAllowFixture struct {
	srv       *httptest.Server
	finalHits atomic.Int32
	location  string
	port      string
	probe     *netProbe
	ctx       *EffContext
	dns       map[string][]net.IP
}

func newPrivateAllowFixture(t *testing.T) *privateAllowFixture {
	t.Helper()
	f := &privateAllowFixture{
		dns: map[string][]net.IP{
			"public.example": {net.ParseIP(publicTestIP)},
			"myacct.privatelink.blob.core.windows.net":          {net.ParseIP(privateAllowedIP)},
			"shard2.privatelink.blob.core.windows.net":          {net.ParseIP(privateAllowedIP)},
			"privatelink.blob.core.windows.net":                 {net.ParseIP(privateAllowedIP)},
			"evil-privatelink.blob.core.windows.net":            {net.ParseIP(privateAllowedIP)},
			"storage.internal":                                  {net.ParseIP(privateAllowedIP)},
			"other.internal":                                    {net.ParseIP(privateAllowedIP)},
			"evil.internal":                                     {net.ParseIP(privateDisallowedIP)},
			"ipv6.internal":                                     {net.ParseIP(privateIPv6Allowed)},
			"tailnet.internal":                                  {net.ParseIP(cgnatAllowedIP)},
			"rebind-imds.privatelink.blob.core.windows.net":     {net.ParseIP(metadataTestIP)},
			"rebind-imdsv6.privatelink.blob.core.windows.net":   {net.ParseIP(awsIMDSv6IP)},
			"rebind-loopback.privatelink.blob.core.windows.net": {net.ParseIP("127.0.0.1")},
			"rebind-ll.privatelink.blob.core.windows.net":       {net.ParseIP("169.254.1.1")},
			"metadata.google.internal":                          {net.ParseIP(metadataTestIP)},
		},
	}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/start":
			http.Redirect(w, r, f.location, http.StatusFound)
		case "/final":
			f.finalHits.Add(1)
			_, _ = w.Write([]byte("ok"))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(f.srv.Close)
	f.port = portOf(f.srv)

	f.probe = &netProbe{routes: map[string]string{
		net.JoinHostPort(publicTestIP, f.port):        "127.0.0.1:" + f.port,
		net.JoinHostPort(privateAllowedIP, f.port):    "127.0.0.1:" + f.port,
		net.JoinHostPort(privateDisallowedIP, f.port): "127.0.0.1:" + f.port,
		net.JoinHostPort(privateIPv6Allowed, f.port):  "127.0.0.1:" + f.port,
		net.JoinHostPort(cgnatAllowedIP, f.port):      "127.0.0.1:" + f.port,
		net.JoinHostPort(metadataTestIP, f.port):      "127.0.0.1:" + f.port,
		net.JoinHostPort(awsIMDSv6IP, f.port):         "127.0.0.1:" + f.port,
		net.JoinHostPort("169.254.1.1", f.port):       "127.0.0.1:" + f.port,
	}}
	f.probe.resolve = func(host string) ([]net.IP, error) {
		if ips, ok := f.dns[host]; ok {
			return ips, nil
		}
		return nil, fmt.Errorf("no such host %s", host)
	}
	f.ctx = newNetProbeCtx(t, f.probe)
	forceNoProxy(f.ctx)
	f.ctx.Net.AllowHTTP = true
	return f
}

func (f *privateAllowFixture) url(host, path string) string {
	return "http://" + net.JoinHostPort(host, f.port) + path
}

func (f *privateAllowFixture) get(rawURL string) error {
	_, err := Call(f.ctx, "Net", "httpGet", one(rawURL))
	return err
}

func (f *privateAllowFixture) assertRefused(t *testing.T, err error) {
	t.Helper()
	if hits := f.finalHits.Load(); hits != 0 {
		t.Fatalf("SSRF: forbidden target reached (/final hit %d times, err=%v)", hits, err)
	}
	if err == nil || !strings.Contains(err.Error(), "E_NET_") {
		t.Fatalf("expected E_NET_* refusal, got %v", err)
	}
}

func (f *privateAllowFixture) assertReached(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("expected request to succeed, got %v", err)
	}
	if hits := f.finalHits.Load(); hits != 1 {
		t.Fatalf("expected /final hit once, got %d", hits)
	}
}

// --- 1. Allowed private CIDRs ---

func TestNetPrivateAllow_CIDR_AllowedUnderNetScopePublic(t *testing.T) {
	f := newPrivateAllowFixture(t)
	f.ctx.Net.AllowedPrivateCIDRs = []string{"10.20.0.0/16"}
	f.ctx.PushNetScope("public")
	defer f.ctx.PopNetScope("public")

	f.assertReached(t, f.get(f.url(privateAllowedIP, "/final")))
}

func TestNetPrivateAllow_CIDR_HostnameResolvingIntoAllowedCIDR(t *testing.T) {
	f := newPrivateAllowFixture(t)
	f.ctx.Net.AllowedPrivateCIDRs = []string{"10.20.0.0/16"}
	f.ctx.PushNetScope("public")
	defer f.ctx.PopNetScope("public")

	f.assertReached(t, f.get(f.url("storage.internal", "/final")))
}

func TestNetPrivateAllow_CIDR_IPv6ULAAndCGNAT(t *testing.T) {
	t.Run("IPv6 ULA CIDR", func(t *testing.T) {
		f := newPrivateAllowFixture(t)
		f.ctx.Net.AllowedPrivateCIDRs = []string{"fd12:3456::/32"}
		f.ctx.PushNetScope("public")
		defer f.ctx.PopNetScope("public")
		f.assertReached(t, f.get(f.url("ipv6.internal", "/final")))
	})
	t.Run("CGNAT Tailscale CIDR", func(t *testing.T) {
		f := newPrivateAllowFixture(t)
		f.ctx.Net.AllowedPrivateCIDRs = []string{"100.64.0.0/10"}
		f.ctx.PushNetScope("public")
		defer f.ctx.PopNetScope("public")
		f.assertReached(t, f.get(f.url("tailnet.internal", "/final")))
	})
	t.Run("bare single IP normalized to /32", func(t *testing.T) {
		f := newPrivateAllowFixture(t)
		f.ctx.Net.AllowedPrivateCIDRs = []string{privateAllowedIP}
		f.ctx.PushNetScope("public")
		defer f.ctx.PopNetScope("public")
		f.assertReached(t, f.get(f.url(privateAllowedIP, "/final")))
	})
}

// --- 2. Non-allowlisted private IPs stay blocked ---

func TestNetPrivateAllow_NonAllowlistedPrivateIP_Blocked(t *testing.T) {
	f := newPrivateAllowFixture(t)
	f.ctx.Net.AllowedPrivateCIDRs = []string{"10.20.0.0/16"}
	f.ctx.PushNetScope("public")
	defer f.ctx.PopNetScope("public")

	f.assertRefused(t, f.get(f.url(privateDisallowedIP, "/final")))
	f.assertRefused(t, f.get(f.url("evil.internal", "/final")))
	f.assertRefused(t, f.get(f.url("ipv6.internal", "/final")))
	f.assertRefused(t, f.get(f.url("tailnet.internal", "/final")))
}

// --- 3. Allowed private hosts ---

func TestNetPrivateAllow_Host_WildcardAndExact(t *testing.T) {
	t.Run("wildcard matches subdomain", func(t *testing.T) {
		f := newPrivateAllowFixture(t)
		f.ctx.Net.AllowedPrivateHosts = []string{"*.privatelink.blob.core.windows.net"}
		f.ctx.PushNetScope("public")
		defer f.ctx.PopNetScope("public")
		f.assertReached(t, f.get(f.url("myacct.privatelink.blob.core.windows.net", "/final")))
	})
	t.Run("wildcard rejects apex and label-suffix spoof", func(t *testing.T) {
		f := newPrivateAllowFixture(t)
		f.ctx.Net.AllowedPrivateHosts = []string{"*.privatelink.blob.core.windows.net"}
		f.ctx.PushNetScope("public")
		defer f.ctx.PopNetScope("public")
		f.assertRefused(t, f.get(f.url("privatelink.blob.core.windows.net", "/final")))
		f.assertRefused(t, f.get(f.url("evil-privatelink.blob.core.windows.net", "/final")))
	})
	t.Run("unrelated host resolving to same private IP is refused", func(t *testing.T) {
		f := newPrivateAllowFixture(t)
		f.ctx.Net.AllowedPrivateHosts = []string{"*.privatelink.blob.core.windows.net"}
		f.ctx.PushNetScope("public")
		defer f.ctx.PopNetScope("public")
		f.assertRefused(t, f.get(f.url("other.internal", "/final")))
	})
}

// --- 4. Cloud metadata ALWAYS refused even if covered by CIDR or host ---

func TestNetPrivateAllow_MetadataAlwaysRefusedEvenIfCoveredByCIDR(t *testing.T) {
	// Even with overly broad CIDRs covering 169.254.0.0/16, fd00::/8, 0.0.0.0/0, ::/0
	// AND matching private hostnames, cloud metadata MUST NEVER be admitted.
	wideCIDRs := []string{
		"169.254.0.0/16",
		"169.254.169.254/32",
		"fd00::/8",
		"fd00:ec2::254/128",
		"0.0.0.0/0",
		"::/0",
		"64:ff9b::/96",
		"64:ff9b:1::/48",
	}
	hosts := []string{
		"*.privatelink.blob.core.windows.net",
		"metadata.google.internal",
	}

	cases := []struct {
		name   string
		target string
	}{
		{"IPv4 metadata literal", metadataTestIP},
		{"IPv6 AWS IMDSv2 literal", awsIMDSv6IP},
		{"IPv4-mapped metadata", "::ffff:169.254.169.254"},
		{"NAT64 well-known metadata", "64:ff9b::a9fe:a9fe"},
		{"NAT64 local-use metadata", "64:ff9b:1::a9fe:a9fe"},
		{"allowlisted host rebinding to IPv4 metadata", "rebind-imds.privatelink.blob.core.windows.net"},
		{"allowlisted host rebinding to AWS IPv6 metadata", "rebind-imdsv6.privatelink.blob.core.windows.net"},
		{"metadata.google.internal in private hosts", "metadata.google.internal"},
	}

	for _, tc := range cases {
		t.Run("Net[scope=public] with AllowMetadata=true/"+tc.name, func(t *testing.T) {
			f := newPrivateAllowFixture(t)
			f.ctx.Net.AllowMetadata = true
			f.ctx.Net.AllowLocalhost = true
			f.ctx.Net.AllowedPrivateCIDRs = wideCIDRs
			f.ctx.Net.AllowedPrivateHosts = hosts
			f.ctx.PushNetScope("public")
			defer f.ctx.PopNetScope("public")
			f.assertRefused(t, f.get(f.url(tc.target, "/final")))
		})
		t.Run("bare Net with AllowMetadata=false/"+tc.name, func(t *testing.T) {
			f := newPrivateAllowFixture(t)
			f.ctx.Net.AllowMetadata = false
			f.ctx.Net.AllowedPrivateCIDRs = wideCIDRs
			f.ctx.Net.AllowedPrivateHosts = hosts
			f.assertRefused(t, f.get(f.url(tc.target, "/final")))
		})
	}
}

func TestNetPrivateAllow_LoopbackAndLinkLocalNeverAdmitted(t *testing.T) {
	f := newPrivateAllowFixture(t)
	f.ctx.Net.AllowLocalhost = true // serve-api default; Net[scope=public] must force off
	f.ctx.Net.AllowedPrivateCIDRs = []string{"0.0.0.0/0", "::/0", "127.0.0.0/8", "169.254.0.0/16"}
	f.ctx.Net.AllowedPrivateHosts = []string{"*.privatelink.blob.core.windows.net"}
	f.ctx.PushNetScope("public")
	defer f.ctx.PopNetScope("public")

	f.assertRefused(t, f.get(f.url("127.0.0.1", "/final")))
	f.assertRefused(t, f.get(f.url("rebind-loopback.privatelink.blob.core.windows.net", "/final")))
	f.assertRefused(t, f.get(f.url("169.254.1.1", "/final")))
	f.assertRefused(t, f.get(f.url("rebind-ll.privatelink.blob.core.windows.net", "/final")))
}

// --- 5. Redirects re-check the allowlist ---

func TestNetPrivateAllow_Redirect_ReChecksAllowlist(t *testing.T) {
	t.Run("redirect to non-allowlisted private IP is refused", func(t *testing.T) {
		f := newPrivateAllowFixture(t)
		f.ctx.Net.AllowedPrivateCIDRs = []string{"10.20.0.0/16"}
		f.ctx.PushNetScope("public")
		defer f.ctx.PopNetScope("public")
		f.location = f.url(privateDisallowedIP, "/final")
		f.assertRefused(t, f.get(f.url("public.example", "/start")))
	})

	t.Run("redirect to non-allowlisted hostname resolving to private IP is refused", func(t *testing.T) {
		f := newPrivateAllowFixture(t)
		f.ctx.Net.AllowedPrivateHosts = []string{"*.privatelink.blob.core.windows.net"}
		f.ctx.PushNetScope("public")
		defer f.ctx.PopNetScope("public")
		// Hop 0 is allowlisted, hop 1 (other.internal) resolves to 10.20.4.12
		// which is NOT allowlisted by CIDR and other.internal is NOT in AllowedPrivateHosts.
		f.location = f.url("other.internal", "/final")
		f.assertRefused(t, f.get(f.url("myacct.privatelink.blob.core.windows.net", "/start")))
	})

	t.Run("redirect to cloud metadata is ALWAYS refused even with AllowMetadata and wide CIDR", func(t *testing.T) {
		for _, target := range []string{metadataTestIP, awsIMDSv6IP, "rebind-imds.privatelink.blob.core.windows.net"} {
			f := newPrivateAllowFixture(t)
			f.ctx.Net.AllowMetadata = true
			f.ctx.Net.AllowedPrivateCIDRs = []string{"169.254.0.0/16", "fd00::/8", "0.0.0.0/0", "::/0"}
			f.ctx.Net.AllowedPrivateHosts = []string{"*.privatelink.blob.core.windows.net"}
			f.location = f.url(target, "/final")
			f.assertRefused(t, f.get(f.url("public.example", "/start")))
		}
	})

	t.Run("redirect to allowlisted private CIDR succeeds", func(t *testing.T) {
		f := newPrivateAllowFixture(t)
		f.ctx.Net.AllowedPrivateCIDRs = []string{"10.20.0.0/16"}
		f.ctx.PushNetScope("public")
		defer f.ctx.PopNetScope("public")
		f.location = f.url(privateAllowedIP, "/final")
		f.assertReached(t, f.get(f.url("public.example", "/start")))
	})

	t.Run("redirect between allowlisted private hosts succeeds", func(t *testing.T) {
		f := newPrivateAllowFixture(t)
		f.ctx.Net.AllowedPrivateHosts = []string{"*.privatelink.blob.core.windows.net"}
		f.ctx.PushNetScope("public")
		defer f.ctx.PopNetScope("public")
		f.location = f.url("shard2.privatelink.blob.core.windows.net", "/final")
		f.assertReached(t, f.get(f.url("myacct.privatelink.blob.core.windows.net", "/start")))
	})
}

// --- 6. Parser validation ---

func TestParsePrivateCIDRAndHost(t *testing.T) {
	for _, good := range []string{"10.20.0.0/16", "10.20.1.5", "fd12:3456::/32", "fd12::1", "100.64.0.0/10"} {
		if _, err := ParsePrivateCIDR(good); err != nil {
			t.Errorf("ParsePrivateCIDR(%q) unexpected error: %v", good, err)
		}
	}
	for _, bad := range []string{"", "   ", "not-an-ip", "10.20.0.0/99", "https://10.20.0.1"} {
		if _, err := ParsePrivateCIDR(bad); err == nil {
			t.Errorf("ParsePrivateCIDR(%q) expected error, got nil", bad)
		}
	}
	for _, good := range []string{"storage.internal", "*.privatelink.blob.core.windows.net", "BLOB.INTERNAL."} {
		if _, err := ParsePrivateHost(good); err != nil {
			t.Errorf("ParsePrivateHost(%q) unexpected error: %v", good, err)
		}
	}
	for _, bad := range []string{"", "*", "*.", "*.*.example.com", "foo*.example.com", "10.20.1.5", "localhost", "a.internal:443", "https://a.internal"} {
		if _, err := ParsePrivateHost(bad); err == nil {
			t.Errorf("ParsePrivateHost(%q) expected error, got nil", bad)
		}
	}
}
