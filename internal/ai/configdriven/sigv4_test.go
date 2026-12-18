package configdriven

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/ai"
	"github.com/sunholo-data/ailang/internal/pkg"
)

// TestSigV4_OfficialAWSIAMVector verifies byte-exact agreement with the
// canonical example from the AWS Signature Version 4 documentation:
// https://docs.aws.amazon.com/general/latest/gr/sigv4_signing.html
func TestSigV4_OfficialAWSIAMVector(t *testing.T) {
	req, err := http.NewRequest(http.MethodGet, "https://iam.amazonaws.com/?Action=ListUsers&Version=2010-05-08", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=utf-8")
	req.Header.Set("X-Amz-Date", "20150830T123600Z")

	creds := awsCredentials{
		AccessKeyID:     "AKIDEXAMPLE",
		SecretAccessKey: "wJalrXUtnFEMI/K7MDENG+bPxRfiCYEXAMPLEKEY",
	}
	ts := time.Date(2015, 8, 30, 12, 36, 0, 0, time.UTC)
	res := signSigV4Prepared(req, sha256Hex(nil), creds, "us-east-1", "iam", ts)

	wantCanonical := "" +
		"GET\n" +
		"/\n" +
		"Action=ListUsers&Version=2010-05-08\n" +
		"content-type:application/x-www-form-urlencoded; charset=utf-8\n" +
		"host:iam.amazonaws.com\n" +
		"x-amz-date:20150830T123600Z\n" +
		"\n" +
		"content-type;host;x-amz-date\n" +
		"e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"

	if res.CanonicalRequest != wantCanonical {
		t.Errorf("CanonicalRequest mismatch:\ngot:\n%s\nwant:\n%s", res.CanonicalRequest, wantCanonical)
	}

	wantSTS := "" +
		"AWS4-HMAC-SHA256\n" +
		"20150830T123600Z\n" +
		"20150830/us-east-1/iam/aws4_request\n" +
		"f536975d06c0309214f805bb90ccff089219ecd68b2577efef23edd43b7e1a59"

	if res.StringToSign != wantSTS {
		t.Errorf("StringToSign mismatch:\ngot:\n%s\nwant:\n%s", res.StringToSign, wantSTS)
	}

	wantSig := "5d672d79c15b13162d9279b0855cfba6789a8edb4c82c400e06b5924a6f2b5d7"
	if res.Signature != wantSig {
		t.Errorf("Signature = %q, want %q", res.Signature, wantSig)
	}

	wantAuth := "AWS4-HMAC-SHA256 Credential=AKIDEXAMPLE/20150830/us-east-1/iam/aws4_request, SignedHeaders=content-type;host;x-amz-date, Signature=" + wantSig
	if got := req.Header.Get("Authorization"); got != wantAuth {
		t.Errorf("Authorization = %q, want %q", got, wantAuth)
	}
}

// TestSigV4_OfficialAWSGetVanillaVector verifies the AWS SigV4 test suite's
// get-vanilla vector.
func TestSigV4_OfficialAWSGetVanillaVector(t *testing.T) {
	req, err := http.NewRequest(http.MethodGet, "https://example.amazonaws.com/", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-Amz-Date", "20150830T123600Z")

	creds := awsCredentials{
		AccessKeyID:     "AKIDEXAMPLE",
		SecretAccessKey: "wJalrXUtnFEMI/K7MDENG+bPxRfiCYEXAMPLEKEY",
	}
	ts := time.Date(2015, 8, 30, 12, 36, 0, 0, time.UTC)
	res := signSigV4Prepared(req, sha256Hex(nil), creds, "us-east-1", "service", ts)

	wantSig := "5fa00fa31553b73ebf1942676e86291e8372ff2a2260956d9b8aae1d763fbf31"
	if res.Signature != wantSig {
		t.Errorf("Signature = %q, want %q", res.Signature, wantSig)
	}
}

func TestSigV4_CanonicalQueryAndURIEncoding(t *testing.T) {
	// Spaces must be encoded as %20 (not '+'), parameters sorted by key then value.
	got := canonicalQueryString("b=hello+world&a=2&a=1&empty=")
	want := "a=1&a=2&b=hello%20world&empty="
	if got != want {
		t.Errorf("canonicalQueryString = %q, want %q", got, want)
	}

	// Bedrock model ID with colon: wire URL has %3A; SigV4 canonical URI double-encodes %3A -> %253A.
	endpoint := resolveEndpoint(
		"https://bedrock-runtime.us-east-1.amazonaws.com/model/${MODEL}/invoke",
		"anthropic.claude-3-5-sonnet-20241022-v2:0",
	)
	if !strings.Contains(endpoint, "anthropic.claude-3-5-sonnet-20241022-v2%3A0") {
		t.Fatalf("resolveEndpoint did not path-escape model: %q", endpoint)
	}
	req, err := http.NewRequest(http.MethodPost, endpoint, nil)
	if err != nil {
		t.Fatal(err)
	}
	body := []byte(`{"messages":[{"role":"user","content":"hello"}]}`)
	creds := awsCredentials{
		AccessKeyID:     "AKIAIOSFODNN7EXAMPLE",
		SecretAccessKey: "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY",
		SessionToken:    "FwoGZXIvYXdzEBYaDTestSessionToken",
	}
	ts := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	res := signSigV4(req, body, creds, "us-east-1", "bedrock", ts)

	if !strings.Contains(res.CanonicalRequest, "/model/anthropic.claude-3-5-sonnet-20241022-v2%253A0/invoke\n") {
		t.Errorf("canonical URI did not double-encode %%3A:\n%s", res.CanonicalRequest)
	}
	if req.Header.Get("X-Amz-Content-Sha256") != sha256Hex(body) {
		t.Errorf("X-Amz-Content-Sha256 = %q, want %q", req.Header.Get("X-Amz-Content-Sha256"), sha256Hex(body))
	}
	if req.Header.Get("X-Amz-Security-Token") != creds.SessionToken {
		t.Errorf("X-Amz-Security-Token = %q, want %q", req.Header.Get("X-Amz-Security-Token"), creds.SessionToken)
	}
	if !strings.Contains(res.SignedHeaders, "x-amz-security-token") || !strings.Contains(res.SignedHeaders, "x-amz-content-sha256") {
		t.Errorf("SignedHeaders missing expected headers: %q", res.SignedHeaders)
	}
}

func TestGenerate_SigV4_ModelSubstitutionAndBodySignature(t *testing.T) {
	t.Setenv("AWS_ACCESS_KEY_ID", "AKIDTEST123")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "secret-test-key-456")
	t.Setenv("AWS_SESSION_TOKEN", "session-tok-789")

	fixedNow := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)

	var gotPath, gotRawPath string
	var gotHeaders http.Header
	var gotBody []byte

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotRawPath = r.URL.EscapedPath()
		gotHeaders = r.Header.Clone()
		gotBody, _ = io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"content":[{"type":"text","text":"Bedrock says hi"}]}`))
	}))
	defer server.Close()

	spec := &pkg.AIProviderSpec{
		SchemaVersion: 1,
		Name:          "bedrock",
		Endpoint:      server.URL + "/model/${MODEL}/invoke",
		RequestShape:  "anthropic_messages",
		ResponsePath:  "$.content[0].text",
		Auth: pkg.AIProviderAuth{
			Type:        "aws-sigv4",
			Service:     "bedrock",
			Region:      "us-east-1",
			Credentials: "env",
		},
	}

	p := New(spec, withClock(func() time.Time { return fixedNow }))
	resp, err := p.Generate(context.Background(), &ai.Request{
		Model:      "anthropic.claude-3-5-sonnet-20241022-v2:0",
		UserPrompt: "hello bedrock",
	})
	if err != nil {
		t.Fatalf("Generate failed: %v", err)
	}
	if resp.Text != "Bedrock says hi" {
		t.Errorf("Text = %q, want Bedrock says hi", resp.Text)
	}
	if gotPath != "/model/anthropic.claude-3-5-sonnet-20241022-v2:0/invoke" {
		t.Errorf("path = %q", gotPath)
	}
	if gotRawPath != "/model/anthropic.claude-3-5-sonnet-20241022-v2%3A0/invoke" {
		t.Errorf("escaped path = %q", gotRawPath)
	}
	if gotHeaders.Get("X-Amz-Date") != "20261217T120000Z" {
		t.Errorf("X-Amz-Date = %q", gotHeaders.Get("X-Amz-Date"))
	}
	if gotHeaders.Get("X-Amz-Security-Token") != "session-tok-789" {
		t.Errorf("X-Amz-Security-Token = %q", gotHeaders.Get("X-Amz-Security-Token"))
	}
	wantHash := sha256Hex(gotBody)
	if gotHeaders.Get("X-Amz-Content-Sha256") != wantHash {
		t.Errorf("X-Amz-Content-Sha256 = %q, want %q", gotHeaders.Get("X-Amz-Content-Sha256"), wantHash)
	}

	// Recompute expected signature independently from received request.
	verifyReq, err := http.NewRequest(http.MethodPost, server.URL+gotRawPath, nil)
	if err != nil {
		t.Fatal(err)
	}
	verifyReq.Header.Set("Accept", "application/json")
	verifyReq.Header.Set("Content-Type", "application/json")
	wantRes := signSigV4(verifyReq, gotBody, awsCredentials{
		AccessKeyID:     "AKIDTEST123",
		SecretAccessKey: "secret-test-key-456",
		SessionToken:    "session-tok-789",
	}, "us-east-1", "bedrock", fixedNow)

	if gotHeaders.Get("Authorization") != wantRes.Authorization {
		t.Errorf("Authorization mismatch:\ngot:  %s\nwant: %s", gotHeaders.Get("Authorization"), wantRes.Authorization)
	}
}

func TestBuildStreamRequest_SigV4_SignsStreamInjectedBody(t *testing.T) {
	t.Setenv("AWS_ACCESS_KEY_ID", "AKIDSTREAM")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "secret-stream-key")
	t.Setenv("AWS_SESSION_TOKEN", "")

	fixedNow := time.Date(2026, 12, 17, 13, 30, 0, 0, time.UTC)

	spec := &pkg.AIProviderSpec{
		SchemaVersion: 1,
		Name:          "bedrock-stream",
		Endpoint:      "https://bedrock-runtime.us-west-2.amazonaws.com/model/${MODEL}/invoke-with-response-stream",
		RequestShape:  "openai_chat",
		ResponsePath:  "$.choices[0].message.content",
		Auth: pkg.AIProviderAuth{
			Type:        "aws-sigv4",
			Service:     "bedrock",
			Region:      "us-west-2",
			Credentials: "env",
		},
		Capabilities: pkg.AIProviderCapabilities{Streaming: true},
		Streaming:    pkg.AIProviderStreaming{Enabled: true, DeltaPath: "$.choices[0].delta.content"},
	}

	p := New(spec, withClock(func() time.Time { return fixedNow }))
	streamReq, perr := p.BuildStreamRequest("meta.llama3-70b-instruct-v1:0", `[{"role":"user","content":"stream me"}]`)
	if perr != nil {
		t.Fatalf("BuildStreamRequest failed: %v", perr.Message)
	}

	wantURL := "https://bedrock-runtime.us-west-2.amazonaws.com/model/meta.llama3-70b-instruct-v1%3A0/invoke-with-response-stream"
	if streamReq.URL != wantURL {
		t.Errorf("URL = %q, want %q", streamReq.URL, wantURL)
	}
	if !strings.Contains(streamReq.Body, `"stream":true`) {
		t.Errorf("stream body missing stream:true: %s", streamReq.Body)
	}

	hdrs := map[string]string{}
	for _, h := range streamReq.Headers {
		hdrs[h.Name] = h.Value
	}
	wantHash := sha256Hex([]byte(streamReq.Body))
	if hdrs["X-Amz-Content-Sha256"] != wantHash {
		t.Errorf("X-Amz-Content-Sha256 = %q, want %q (hash of stream-injected body)", hdrs["X-Amz-Content-Sha256"], wantHash)
	}

	verifyReq, err := http.NewRequest(http.MethodPost, wantURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	verifyReq.Header.Set("Content-Type", "application/json")
	wantRes := signSigV4(verifyReq, []byte(streamReq.Body), awsCredentials{
		AccessKeyID:     "AKIDSTREAM",
		SecretAccessKey: "secret-stream-key",
	}, "us-west-2", "bedrock", fixedNow)

	if hdrs["Authorization"] != wantRes.Authorization {
		t.Errorf("Authorization mismatch:\ngot:  %s\nwant: %s", hdrs["Authorization"], wantRes.Authorization)
	}
}
