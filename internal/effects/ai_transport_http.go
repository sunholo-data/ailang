package effects

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"sort"
	"strings"

	"github.com/sunholo-data/ailang/pkg/ai"
)

const (
	transportMaxJSONBodyBytes = 32 * 1024 * 1024 // 32 MiB
	transportMaxErrBodyBytes  = 1 * 1024 * 1024  // 1 MiB
	transportMaxSSELineBytes  = 16 * 1024 * 1024 // 16 MiB
	transportMaxRedirects     = 5
)

var forbiddenGuestHeaders = map[string]bool{
	"authorization":       true,
	"proxy-authorization": true,
	"x-api-key":           true,
	"x-goog-api-key":      true,
	"cookie":              true,
	"set-cookie":          true,
	"host":                true,
	"content-length":      true,
	"transfer-encoding":   true,
	"connection":          true,
	"keep-alive":          true,
	"proxy-authenticate":  true,
	"te":                  true,
	"trailer":             true,
	"upgrade":             true,
}

func validateTransportPath(rawPath string, allowedPaths []string) error {
	if rawPath == "" {
		return ai.NewAIError(ai.CodeSchemaValidation, "AI transport path must not be empty", false)
	}
	if !strings.HasPrefix(rawPath, "/") {
		return ai.NewAIError(ai.CodeSchemaValidation, fmt.Sprintf("AI transport path %q must start with '/'", rawPath), false)
	}
	if strings.HasPrefix(rawPath, "//") {
		return ai.NewAIError(ai.CodeSchemaValidation, fmt.Sprintf("AI transport path %q must not be protocol-relative ('//')", rawPath), false)
	}
	if strings.Contains(rawPath, "://") {
		return ai.NewAIError(ai.CodeSchemaValidation, fmt.Sprintf("AI transport path %q must not contain a URL scheme", rawPath), false)
	}
	if strings.ContainsRune(rawPath, '\\') {
		return ai.NewAIError(ai.CodeSchemaValidation, fmt.Sprintf("AI transport path %q must not contain backslash", rawPath), false)
	}
	if strings.ContainsRune(rawPath, '#') {
		return ai.NewAIError(ai.CodeSchemaValidation, fmt.Sprintf("AI transport path %q must not contain URL fragment ('#')", rawPath), false)
	}
	for i := 0; i < len(rawPath); i++ {
		if rawPath[i] < 0x20 || rawPath[i] == 0x7f {
			return ai.NewAIError(ai.CodeSchemaValidation, "AI transport path must not contain control characters", false)
		}
	}
	u, err := url.ParseRequestURI(rawPath)
	if err != nil {
		return ai.NewAIError(ai.CodeSchemaValidation, fmt.Sprintf("invalid AI transport path %q: %v", rawPath, err), false)
	}
	if u.Scheme != "" || u.Host != "" || u.User != nil || u.Fragment != "" || u.Opaque != "" {
		return ai.NewAIError(ai.CodeSchemaValidation, fmt.Sprintf("AI transport path %q must be a relative path without scheme, host, userinfo, or fragment", rawPath), false)
	}
	pathOnly := rawPath
	if idx := strings.IndexByte(pathOnly, '?'); idx >= 0 {
		pathOnly = pathOnly[:idx]
	}
	for _, seg := range strings.Split(pathOnly, "/") {
		unescaped, err := url.PathUnescape(seg)
		if err != nil {
			return ai.NewAIError(ai.CodeSchemaValidation, fmt.Sprintf("invalid percent-encoding in AI transport path %q", rawPath), false)
		}
		if seg == ".." || unescaped == ".." || strings.Contains(unescaped, "/") || strings.ContainsRune(unescaped, '\\') {
			return ai.NewAIError(ai.CodeSchemaValidation, fmt.Sprintf("AI transport path %q must not contain path traversal segments", rawPath), false)
		}
	}
	if len(allowedPaths) > 0 {
		cleaned := path.Clean(u.Path)
		ok := false
		for _, p := range allowedPaths {
			cp := path.Clean(p)
			if cleaned == cp || strings.HasPrefix(cleaned, cp+"/") {
				ok = true
				break
			}
		}
		if !ok {
			return ai.NewAIError(ai.CodeSchemaValidation, fmt.Sprintf("AI transport path %q is not allowed by route configuration", rawPath), false)
		}
	}
	return nil
}

func isValidHeaderToken(name string) bool {
	if name == "" {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		isAlpha := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
		isDigit := c >= '0' && c <= '9'
		isSym := strings.ContainsRune("!#$%&'*+-.^_`|~", rune(c))
		if !isAlpha && !isDigit && !isSym {
			return false
		}
	}
	return true
}

func sanitizeGuestHeaders(headers []AIHttpHeader) (http.Header, error) {
	out := make(http.Header)
	for _, h := range headers {
		if !isValidHeaderToken(h.Name) {
			return nil, ai.NewAIError(ai.CodeSchemaValidation, fmt.Sprintf("invalid HTTP header name %q", h.Name), false)
		}
		for i := 0; i < len(h.Value); i++ {
			c := h.Value[i]
			if c == '\r' || c == '\n' || c == 0 {
				return nil, ai.NewAIError(ai.CodeSchemaValidation, fmt.Sprintf("HTTP header %q value must not contain CR, LF, or NUL", h.Name), false)
			}
		}
		if forbiddenGuestHeaders[strings.ToLower(h.Name)] {
			return nil, ai.NewAIError(ai.CodeSchemaValidation, fmt.Sprintf("guest header %q is forbidden on std/ai/transport (host owns credentials and framing)", h.Name), false)
		}
		out.Set(h.Name, h.Value)
	}
	if out.Get("Content-Type") == "" {
		out.Set("Content-Type", "application/json")
	}
	return out, nil
}

func buildTransportRequest(ctx context.Context, target *AITransportTarget, rawPath, bodyJson string, guestHeaders []AIHttpHeader) (*http.Request, *http.Client, error) {
	if target == nil || strings.TrimSpace(target.BaseURL) == "" {
		return nil, nil, ai.NewAIError(ai.CodeProviderNotFound, "AI transport target has no configured base URL", false)
	}
	if err := validateTransportPath(rawPath, target.AllowedPaths); err != nil {
		return nil, nil, err
	}
	hdrs, err := sanitizeGuestHeaders(guestHeaders)
	if err != nil {
		return nil, nil, err
	}
	baseURL, err := url.Parse(strings.TrimRight(target.BaseURL, "/"))
	if err != nil || baseURL.Scheme == "" || baseURL.Host == "" {
		return nil, nil, ai.NewAIError(ai.CodeInternal, fmt.Sprintf("invalid AI transport base URL %q", target.BaseURL), false)
	}
	relURL, err := url.ParseRequestURI(rawPath)
	if err != nil {
		return nil, nil, ai.NewAIError(ai.CodeSchemaValidation, fmt.Sprintf("invalid AI transport path %q: %v", rawPath, err), false)
	}
	fullURL := baseURL.Scheme + "://" + baseURL.Host + baseURL.Path + relURL.Path
	if relURL.RawQuery != "" {
		fullURL += "?" + relURL.RawQuery
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, fullURL, strings.NewReader(bodyJson))
	if err != nil {
		return nil, nil, ai.NewAIError(ai.CodeInternal, fmt.Sprintf("build AI transport request: %v", err), false)
	}
	req.Header = hdrs
	// Host-owned auth headers are applied LAST so they are always authoritative.
	if target.AuthHeaders != nil {
		authHdrs, err := target.AuthHeaders()
		if err != nil {
			return nil, nil, err
		}
		for k, vals := range authHdrs {
			req.Header.Del(k)
			for _, v := range vals {
				req.Header.Add(k, v)
			}
		}
	}
	return req, sameOriginHTTPClient(baseURL, target.HTTPClient), nil
}

func sameOriginHTTPClient(base *url.URL, src *http.Client) *http.Client {
	var c http.Client
	if src != nil {
		c = *src
	}
	baseOrig := normalizedOrigin(base)
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= transportMaxRedirects {
			return ai.NewAIError(ai.CodeProtocolError, fmt.Sprintf("AI transport exceeded %d redirects", transportMaxRedirects), false)
		}
		if normalizedOrigin(req.URL) != baseOrig {
			return ai.NewAIError(ai.CodeSchemaValidation, fmt.Sprintf("AI transport refused cross-origin redirect to %s", req.URL.Redacted()), false)
		}
		return nil
	}
	return &c
}

func normalizedOrigin(u *url.URL) string {
	if u == nil {
		return ""
	}
	scheme := strings.ToLower(u.Scheme)
	host := strings.ToLower(u.Hostname())
	port := u.Port()
	if (scheme == "http" && port == "80") || (scheme == "https" && port == "443") {
		port = ""
	}
	if port != "" {
		return scheme + "://" + host + ":" + port
	}
	return scheme + "://" + host
}

func sortedReplyHeaders(h http.Header) []AIHttpHeader {
	var out []AIHttpHeader
	for k, vals := range h {
		lk := strings.ToLower(k)
		for _, v := range vals {
			out = append(out, AIHttpHeader{Name: lk, Value: v})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].Value < out[j].Value
	})
	if out == nil {
		out = []AIHttpHeader{}
	}
	return out
}

func executeTransportPostJson(ctx context.Context, target *AITransportTarget, rawPath, bodyJson string, guestHeaders []AIHttpHeader) (*AIHttpReply, error) {
	req, client, err := buildTransportRequest(ctx, target, rawPath, bodyJson, guestHeaders)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, transportMaxJSONBodyBytes+1))
	if err != nil {
		return nil, err
	}
	if len(body) > transportMaxJSONBodyBytes {
		return nil, ai.NewAIError(ai.CodeProtocolError, fmt.Sprintf("AI transport response exceeded %d bytes", transportMaxJSONBodyBytes), false)
	}
	return &AIHttpReply{
		Status:  resp.StatusCode,
		Headers: sortedReplyHeaders(resp.Header),
		Body:    string(body),
	}, nil
}

func executeTransportPostSse(ctx context.Context, target *AITransportTarget, rawPath, bodyJson string, guestHeaders []AIHttpHeader, onFrame func(AISseFrame) (bool, error)) error {
	req, client, err := buildTransportRequest(ctx, target, rawPath, bodyJson, guestHeaders)
	if err != nil {
		return err
	}
	if req.Header.Get("Accept") == "" {
		req.Header.Set("Accept", "text/event-stream, application/json")
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		errBody, _ := io.ReadAll(io.LimitReader(resp.Body, transportMaxErrBodyBytes))
		return ai.ClassifyHTTPError(target.Provider, resp.StatusCode, string(errBody))
	}

	ct := strings.ToLower(strings.TrimSpace(resp.Header.Get("Content-Type")))
	if strings.HasPrefix(ct, "text/event-stream") {
		return readSSEFrames(resp.Body, onFrame)
	}
	return readNDJSONFrames(resp.Body, onFrame)
}

func readSSEFrames(r io.Reader, onFrame func(AISseFrame) (bool, error)) error {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), transportMaxSSELineBytes)

	var eventType string
	var dataLines []string
	flush := func() (bool, error) {
		if len(dataLines) == 0 && eventType == "" {
			return true, nil
		}
		frame := AISseFrame{
			EventType: eventType,
			Data:      strings.Join(dataLines, "\n"),
		}
		eventType = ""
		dataLines = dataLines[:0]
		return onFrame(frame)
	}

	for scanner.Scan() {
		line := strings.TrimSuffix(scanner.Text(), "\r")
		if line == "" {
			keep, err := flush()
			if err != nil {
				return err
			}
			if !keep {
				return nil
			}
			continue
		}
		if strings.HasPrefix(line, ":") {
			continue
		}
		field, val, hasColon := strings.Cut(line, ":")
		if hasColon && strings.HasPrefix(val, " ") {
			val = val[1:]
		}
		switch field {
		case "event":
			eventType = val
		case "data":
			dataLines = append(dataLines, val)
		}
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	_, err := flush()
	return err
}

func readNDJSONFrames(r io.Reader, onFrame func(AISseFrame) (bool, error)) error {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), transportMaxSSELineBytes)
	for scanner.Scan() {
		line := strings.TrimSuffix(scanner.Text(), "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		keep, err := onFrame(AISseFrame{Line: line, IsLine: true})
		if err != nil {
			return err
		}
		if !keep {
			return nil
		}
	}
	return scanner.Err()
}
