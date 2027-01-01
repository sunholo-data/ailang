package apiserver

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// gatedBodies each run openTool on /mcp/connect/ once "gated" is swapped for
// it, or are refused; none may run the gated tool without a token.
var gatedBodies = map[string]string{
	"plain":                     `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"gated","arguments":{"doc":"a"}}}`,
	"second method, other case": `{"jsonrpc":"2.0","id":1,"method":"tools/call","Method":"ping","params":{"name":"gated","arguments":{"doc":"a"}}}`,
	"second name, other case":   `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"gated","Name":"openTool","arguments":{"doc":"a"}}}`,
	"second name, wrong type":   `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"gated","NAME":5,"arguments":{"doc":"a"}}}`,
	"second params":             `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"gated","arguments":{"doc":"a"}},"Params":{"name":"openTool"}}`,
	"repeated name":             `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"gated","name":"openTool","arguments":{"doc":"a"}}}`,
	"repeated name, gated last": `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"openTool","name":"gated","arguments":{"doc":"a"}}}`,
	"batch":                     `[{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"gated","arguments":{"doc":"a"}}},{"jsonrpc":"2.0","id":2,"method":"ping","params":{"name":5}}]`,
	"trailing message":          `{"jsonrpc":"2.0","id":2,"method":"ping"}` + "\n" + `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"gated","arguments":{"doc":"a"}}}`,
}

func postBody(t *testing.T, url, token, version, body string, header map[string]string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, url, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if version != "" {
		req.Header.Set("MCP-Protocol-Version", version)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for k, v := range header {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func TestMCPGate_UnusualBodiesNeedAToken(t *testing.T) {
	hs := gatedServer(t, "http://127.0.0.1:1/")
	for name, body := range gatedBodies {
		for _, version := range []string{"", "2025-03-26", "2025-06-18", "2025-11-25"} {
			st, out := postBody(t, hs.URL+listedMCPPath, "", version, body, nil)
			if strings.Contains(out, "parsed:") || (st != 400 && st != 401) {
				t.Errorf("%s (version %q): %d %s", name, version, st, out)
			}
		}
	}
	batch := "[" + gatedBodies["plain"] + "," + strings.Replace(gatedBodies["plain"], `"id":1`, `"id":2`, 1) + "]"
	if st, out := postBody(t, hs.URL+listedMCPPath, "good", "2025-03-26", batch, nil); st != 200 || strings.Count(out, "parsed:a") != 2 {
		t.Errorf("control, batch with a good token: %d %s", st, out)
	}
	if st, out := postBody(t, hs.URL+listedMCPPath, "good", "", gatedBodies["plain"], nil); st != 200 || !strings.Contains(out, "parsed:a") {
		t.Errorf("control, good token: %d %s", st, out)
	}
}

// The tool refuses by itself. This is the listed surface with no gate in
// front, as if the gate had read the body as calling nothing.
func TestMCPGatedToolRefusesWithoutAdmission(t *testing.T) {
	srv := gatedBackend(t, "http://127.0.0.1:1/")
	ungated := httptest.NewServer(withoutIdentityHeader(NewListedMCPServer(srv).HTTPHandler()))
	defer ungated.Close()
	for name, header := range map[string]map[string]string{
		"no header":      nil,
		"forged by hand": {admittedHeader: "1"},
	} {
		if st, out := postBody(t, ungated.URL, "good", "", gatedBodies["plain"], header); strings.Contains(out, "parsed:") || !strings.Contains(out, "sign in to use this tool") {
			t.Errorf("%s: %d %s", name, st, out)
		}
	}
	open := strings.NewReplacer(`"gated"`, `"openTool"`, `"doc"`, `"x"`).Replace(gatedBodies["plain"])
	if st, out := postBody(t, ungated.URL, "", "", open, nil); st != 200 || !strings.Contains(out, "open:a") {
		t.Errorf("control, open tool: %d %s", st, out)
	}
}
