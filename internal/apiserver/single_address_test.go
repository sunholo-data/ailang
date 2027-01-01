package apiserver

import (
	"bytes"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"strings"
	"testing"
)

const singleAddressModule = `module hook

import std/json (Json)

@raw
@route("POST", "/hook")
export func handle(req: {body: string, headers: Json, method: string, path: string, query: Json}) -> string = req.method

@route("POST", "/api/v1/echo")
export func echo(x: int) -> int = x

@route("POST", "/boom")
export func boom(n: int) -> int = 10 / n

@route("POST", "/refuse")
export func refuse(n: int) -> Result[int, string] = Err("no such order")

@noexpose
export func hiddenHelper(x: int) -> int = x

export func plain(x: int) -> int = x
`

func postJSON(t *testing.T, url, body string) (int, string) {
	t.Helper()
	resp, err := http.Post(url, "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, string(b)
}

func TestRoutesOnlyHasNoAutomaticAddress(t *testing.T) {
	_, ts := newSurfaceServer(t, Config{RoutesOnly: true, Bind: "127.0.0.1"}, map[string]string{"hook.ail": singleAddressModule})

	// Every name in the module, real or not, gets the same answer.
	_, want := postJSON(t, ts.URL+"/api/hook/NAME", `{}`)
	for _, name := range []string{"handle", "echo", "boom", "hiddenHelper", "plain", "missing"} {
		st, body := postJSON(t, ts.URL+"/api/hook/"+name, `{}`)
		if st != http.StatusNotFound || !strings.Contains(body, ErrCodeRouteNotFound) {
			t.Errorf("/api/hook/%s = %d %s, want a 404 ROUTE_NOT_FOUND", name, st, body)
		}
		if got := strings.ReplaceAll(body, "/api/hook/"+name, "/api/hook/NAME"); got != want {
			t.Errorf("/api/hook/%s differs from an unknown name:\n%s\nwant\n%s", name, got, want)
		}
	}
	// The declared paths still answer, one under /api/ included.
	for path, want := range map[string]string{"/hook": "POST", "/api/v1/echo": "7"} {
		if st, body := postJSON(t, ts.URL+path, `{"x": 7}`); st != 200 || !strings.Contains(body, want) {
			t.Errorf("%s = %d %s, want 200 with %s", path, st, body, want)
		}
	}
}

func TestRoutesOnlyWithoutRoutesIsNotFound(t *testing.T) {
	_, ts := newSurfaceServer(t, Config{RoutesOnly: true}, map[string]string{"m.ail": "module m\n\nexport func f(x: int) -> int = x\n"})
	if st, body := postJSON(t, ts.URL+"/api/m/f", `{"x": 1}`); st != 404 || !strings.Contains(body, ErrCodeRouteNotFound) {
		t.Errorf("got %d %s, want a 404 ROUTE_NOT_FOUND", st, body)
	}
}

func TestAutomaticAddressWithoutRoutesOnly(t *testing.T) {
	_, ts := newSurfaceServer(t, Config{}, map[string]string{"hook.ail": singleAddressModule})
	for _, name := range []string{"echo", "plain"} {
		if st, body := postJSON(t, ts.URL+"/api/hook/"+name, `{"x": 7}`); st != 200 {
			t.Errorf("%s = %d %s, want 200: it keeps its automatic address", name, st, body)
		}
	}
	if st, body := postJSON(t, ts.URL+"/api/hook/handle", `{}`); st != 404 {
		t.Errorf("@raw at its automatic address = %d %s, want 404", st, body)
	}
	st, body := postJSON(t, ts.URL+"/api/hook/missing", `{}`)
	if st != 404 || !strings.Contains(body, "plain") || strings.Contains(body, "hiddenHelper") {
		t.Errorf("not-found reply = %d %s, want it to list plain and not hiddenHelper", st, body)
	}
}

func TestFailureTextByAddress(t *testing.T) {
	var logged bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(prev) })
	for bind, public := range map[string]bool{"127.0.0.1": false, "0.0.0.0": true} {
		_, ts := newSurfaceServer(t, Config{Bind: bind}, map[string]string{"hook.ail": singleAddressModule})
		logged.Reset()
		st, body := postJSON(t, ts.URL+"/boom", `{"n": 0}`)
		if st != 500 || !strings.Contains(body, `"RT001"`) {
			t.Errorf("%s: boom = %d %s, want a 500 with code RT001", bind, st, body)
		}
		if leaked := strings.Contains(body, "hook.ail"); leaked == public {
			t.Errorf("%s: reply names the source file = %v: %s", bind, leaked, body)
		}
		if public != strings.Contains(body, internalFailure) {
			t.Errorf("%s: general message present = %v, want %v", bind, !public, public)
		}
		if !strings.Contains(logged.String(), "hook.ail") {
			t.Errorf("%s: the server log lost the details: %s", bind, logged.String())
		}
		// What the function itself returns is never replaced.
		if st, body := postJSON(t, ts.URL+"/refuse", `{"n": 1}`); st != 400 || !strings.Contains(body, "no such order") {
			t.Errorf("%s: refuse = %d %s, want 400 with the function's own text", bind, st, body)
		}
	}
}

func TestA2AFailureTextOnPublicAddress(t *testing.T) {
	srv := newExitHandlerTestServer(t)
	srv.bind = "0.0.0.0"
	response := callA2AFixture(t, srv, exitFixturePrefix+"exit_nonzero")
	if got := a2aTaskMessage(t, response); got != internalFailure {
		t.Errorf("A2A failure = %q, want %q", got, internalFailure)
	}
}

func TestA2AMessageFailureTextOnPublicAddress(t *testing.T) {
	var logged bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(prev) })
	ts := newA2AServerOn(t, "reply", "0.0.0.0")
	task := a2aPost(t, ts.URL, "message/send", a2aUserMessage("x"))["result"].(map[string]any)
	events, _ := a2aStream(t, ts.URL, "x")
	for name, status := range map[string]any{"send": task["status"], "stream": events[len(events)-1]["status"]} {
		b, err := json.Marshal(status)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(b), internalFailure) || strings.Contains(string(b), "division") {
			t.Errorf("%s failure = %s, want only the general message", name, b)
		}
	}
	// The A2A log never holds what a caller sent, and an engine error can quote it.
	if strings.Contains(logged.String(), "division") {
		t.Errorf("the log holds the engine's text: %s", logged.String())
	}
}
