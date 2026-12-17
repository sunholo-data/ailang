package configdriven

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"sort"
	"strings"
	"time"
)

const (
	sigV4Algorithm   = "AWS4-HMAC-SHA256"
	sigV4DateFormat  = "20060102T150405Z"
	sigV4ShortFormat = "20060102"
)

// awsCredentials holds temporary or static AWS IAM credentials for SigV4 signing.
type awsCredentials struct {
	AccessKeyID     string
	SecretAccessKey string
	SessionToken    string
}

// sigV4Result exposes intermediate signing artifacts for deterministic vector testing.
type sigV4Result struct {
	CanonicalRequest string
	StringToSign     string
	SignedHeaders    string
	Signature        string
	Authorization    string
	PayloadHash      string
}

// signSigV4 signs req with AWS Signature Version 4 over the finalized body bytes.
// It sets X-Amz-Date, X-Amz-Content-Sha256, X-Amz-Security-Token (when present),
// and Authorization on req.Header.
func signSigV4(req *http.Request, body []byte, creds awsCredentials, region, service string, now time.Time) sigV4Result {
	utc := now.UTC()
	payloadHash := sha256Hex(body)

	// Remove any prior signature before computing canonical headers.
	req.Header.Del("Authorization")
	req.Header.Set("X-Amz-Date", utc.Format(sigV4DateFormat))
	req.Header.Set("X-Amz-Content-Sha256", payloadHash)
	if creds.SessionToken != "" {
		req.Header.Set("X-Amz-Security-Token", creds.SessionToken)
	} else {
		req.Header.Del("X-Amz-Security-Token")
	}

	return signSigV4Prepared(req, payloadHash, creds, region, service, utc)
}

// signSigV4Prepared computes and sets the SigV4 Authorization header assuming
// the caller has already populated X-Amz-Date (and any optional X-Amz-* headers).
// Used by signSigV4 and directly by official AWS SigV4 test vector assertions.
func signSigV4Prepared(req *http.Request, payloadHash string, creds awsCredentials, region, service string, utc time.Time) sigV4Result {
	utc = utc.UTC()
	amzDate := utc.Format(sigV4DateFormat)
	dateStamp := utc.Format(sigV4ShortFormat)

	req.Header.Del("Authorization")
	if req.Header.Get("X-Amz-Date") == "" {
		req.Header.Set("X-Amz-Date", amzDate)
	}
	if creds.SessionToken != "" && req.Header.Get("X-Amz-Security-Token") == "" {
		req.Header.Set("X-Amz-Security-Token", creds.SessionToken)
	}

	canURI := canonicalURI(req.URL)
	canQuery := canonicalQueryString(req.URL.RawQuery)
	canHeaders, signedHeaders := canonicalHeaders(req)

	canonicalRequest := strings.Join([]string{
		req.Method,
		canURI,
		canQuery,
		canHeaders,
		signedHeaders,
		payloadHash,
	}, "\n")

	credentialScope := fmt.Sprintf("%s/%s/%s/aws4_request", dateStamp, region, service)
	stringToSign := strings.Join([]string{
		sigV4Algorithm,
		amzDate,
		credentialScope,
		sha256Hex([]byte(canonicalRequest)),
	}, "\n")

	signingKey := deriveSigningKey(creds.SecretAccessKey, dateStamp, region, service)
	signature := hex.EncodeToString(hmacSHA256(signingKey, stringToSign))

	authHeader := fmt.Sprintf("%s Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		sigV4Algorithm, creds.AccessKeyID, credentialScope, signedHeaders, signature)
	req.Header.Set("Authorization", authHeader)

	return sigV4Result{
		CanonicalRequest: canonicalRequest,
		StringToSign:     stringToSign,
		SignedHeaders:    signedHeaders,
		Signature:        signature,
		Authorization:    authHeader,
		PayloadHash:      payloadHash,
	}
}

func deriveSigningKey(secretKey, dateStamp, region, service string) []byte {
	kDate := hmacSHA256([]byte("AWS4"+secretKey), dateStamp)
	kRegion := hmacSHA256(kDate, region)
	kService := hmacSHA256(kRegion, service)
	return hmacSHA256(kService, "aws4_request")
}

func hmacSHA256(key []byte, data string) []byte {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(data))
	return mac.Sum(nil)
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// canonicalURI computes the AWS SigV4 canonical URI for non-S3 services
// (including Amazon Bedrock), normalizing empty paths to "/" and applying
// AWS RFC 3986 URI encoding over the escaped path (double-encoding percent
// escapes per the SigV4 specification).
func canonicalURI(u *url.URL) string {
	if u == nil {
		return "/"
	}
	escaped := u.EscapedPath()
	if escaped == "" {
		return "/"
	}
	// Normalize dot segments while preserving trailing slash.
	trailingSlash := strings.HasSuffix(escaped, "/")
	cleaned := path.Clean(escaped)
	if !strings.HasPrefix(cleaned, "/") {
		cleaned = "/" + cleaned
	}
	if trailingSlash && cleaned != "/" {
		cleaned += "/"
	}
	return awsURIEncode(cleaned, false)
}

// canonicalQueryString encodes and sorts query parameters per AWS SigV4.
func canonicalQueryString(rawQuery string) string {
	if rawQuery == "" {
		return ""
	}
	type kv struct {
		k, v string
	}
	parts := strings.Split(rawQuery, "&")
	pairs := make([]kv, 0, len(parts))
	for _, part := range parts {
		if part == "" {
			continue
		}
		rawK, rawV, hasEq := strings.Cut(part, "=")
		decK, err := url.QueryUnescape(rawK)
		if err != nil {
			decK = rawK
		}
		var decV string
		if hasEq {
			decV, err = url.QueryUnescape(rawV)
			if err != nil {
				decV = rawV
			}
		}
		pairs = append(pairs, kv{
			k: awsURIEncode(decK, true),
			v: awsURIEncode(decV, true),
		})
	}
	sort.Slice(pairs, func(i, j int) bool {
		if pairs[i].k != pairs[j].k {
			return pairs[i].k < pairs[j].k
		}
		return pairs[i].v < pairs[j].v
	})
	var b strings.Builder
	for i, p := range pairs {
		if i > 0 {
			b.WriteByte('&')
		}
		b.WriteString(p.k)
		b.WriteByte('=')
		b.WriteString(p.v)
	}
	return b.String()
}

// canonicalHeaders returns the SigV4 canonical headers block (ending with "\n")
// and the semicolon-delimited sorted signed headers list.
func canonicalHeaders(req *http.Request) (string, string) {
	collected := make(map[string][]string, len(req.Header)+1)
	for name, vals := range req.Header {
		lower := strings.ToLower(strings.TrimSpace(name))
		if lower == "" || lower == "authorization" {
			continue
		}
		for _, v := range vals {
			collected[lower] = append(collected[lower], trimHeaderValue(v))
		}
	}
	if _, hasHost := collected["host"]; !hasHost {
		host := normalizeHost(req)
		if host != "" {
			collected["host"] = []string{host}
		}
	}

	names := make([]string, 0, len(collected))
	for name := range collected {
		names = append(names, name)
	}
	sort.Strings(names)

	var b strings.Builder
	for _, name := range names {
		b.WriteString(name)
		b.WriteByte(':')
		b.WriteString(strings.Join(collected[name], ","))
		b.WriteByte('\n')
	}
	return b.String(), strings.Join(names, ";")
}

func normalizeHost(req *http.Request) string {
	host := req.Host
	if host == "" && req.URL != nil {
		host = req.URL.Host
	}
	host = strings.TrimSpace(host)
	if req.URL != nil {
		switch req.URL.Scheme {
		case "http":
			host = strings.TrimSuffix(host, ":80")
		case "https":
			host = strings.TrimSuffix(host, ":443")
		}
	}
	return host
}

// trimHeaderValue trims leading/trailing whitespace and collapses sequential
// internal whitespace to a single space, per AWS SigV4 header canonicalization.
func trimHeaderValue(v string) string {
	trimmed := strings.TrimSpace(v)
	var b strings.Builder
	b.Grow(len(trimmed))
	inSpace := false
	for i := 0; i < len(trimmed); i++ {
		c := trimmed[i]
		if c == ' ' || c == '\t' || c == '\r' || c == '\n' {
			if !inSpace {
				b.WriteByte(' ')
				inSpace = true
			}
			continue
		}
		inSpace = false
		b.WriteByte(c)
	}
	return b.String()
}

// awsURIEncode encodes s according to AWS SigV4 UriEncode rules:
// unreserved characters A-Z a-z 0-9 - _ . ~ are left unencoded;
// '/' is left unencoded when encodeSlash is false;
// all other bytes are encoded as uppercase %XX.
func awsURIEncode(s string, encodeSlash bool) string {
	const upperHex = "0123456789ABCDEF"
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if isAWSUnreserved(c) || (!encodeSlash && c == '/') {
			b.WriteByte(c)
			continue
		}
		b.WriteByte('%')
		b.WriteByte(upperHex[c>>4])
		b.WriteByte(upperHex[c&0x0F])
	}
	return b.String()
}

func isAWSUnreserved(c byte) bool {
	return (c >= 'A' && c <= 'Z') ||
		(c >= 'a' && c <= 'z') ||
		(c >= '0' && c <= '9') ||
		c == '-' || c == '_' || c == '.' || c == '~'
}
