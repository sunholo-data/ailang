package runner

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/gorilla/websocket"
)

// streamServer answers for one run. transcript is what its scripted WebSocket
// client was sent.
type streamServer struct {
	*httptest.Server
	cancel     func()
	open       sync.WaitGroup // requests that have not ended
	mu         sync.Mutex
	transcript []string
	sockets    []*websocket.Conn
	ending     bool
}

// shutDown ends every request of a run and waits for it.
func (s *streamServer) shutDown() {
	s.CloseClientConnections()
	s.mu.Lock()
	s.ending = true
	for _, c := range s.sockets {
		c.Close()
	}
	s.mu.Unlock()
	s.open.Wait()
	s.Close()
}

func (s *streamServer) note(format string, args ...any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.transcript = append(s.transcript, fmt.Sprintf(format, args...))
}

func newStreamServer(t *testing.T) *streamServer {
	t.Helper()
	s := &streamServer{cancel: func() {}}
	up := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	mux := http.NewServeMux()
	handle := func(path string, f http.HandlerFunc) {
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			s.open.Add(1)
			defer s.open.Done()
			w.Header()["Date"] = nil // the program sees the headers
			f(w, r)
		})
	}
	sse := func(path string, f http.HandlerFunc) {
		handle(path, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			f(w, r)
		})
	}
	socket := func(path string, f func(*websocket.Conn)) {
		handle(path, func(w http.ResponseWriter, r *http.Request) {
			c, err := up.Upgrade(w, r, nil)
			if err != nil {
				return
			}
			defer c.Close()
			s.mu.Lock()
			s.sockets = append(s.sockets, c)
			ending := s.ending // the client may have come and gone already
			s.mu.Unlock()
			if !ending {
				f(c)
			}
		})
	}
	sse("/sse", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "data: hi %s\n\nevent: delta\ndata: a\ndata: é\n\n: comment\n\ndata: last\n\n", r.Header.Get("X-Test"))
	})
	sse("/many", func(w http.ResponseWriter, r *http.Request) {
		n := 0
		_, _ = fmt.Sscan(r.URL.Query().Get("n"), &n)
		for i := range n {
			if _, err := fmt.Fprintf(w, "data: %d\n\n", i); err != nil {
				return
			}
		}
	})
	sse("/hang", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "data: only\n\n")
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	})
	sse("/drop", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, "data: cut\n\n")
		w.(http.Flusher).Flush()
		panic(http.ErrAbortHandler)
	})
	sse("/echo-sse", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		fmt.Fprintf(w, "data: %q\n\n", body)
	})
	handle("/echo-lines", func(w http.ResponseWriter, r *http.Request) { _, _ = io.Copy(w, r.Body) })
	handle("/echo-500", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = io.Copy(w, r.Body)
	})
	socket("/ws-echo", func(c *websocket.Conn) {
		for {
			kind, data, err := c.ReadMessage()
			if err != nil || c.WriteMessage(kind, data) != nil {
				return
			}
		}
	})
	socket("/ws-close", func(c *websocket.Conn) {
		_ = c.WriteMessage(websocket.TextMessage, []byte("first"))
		_ = c.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseGoingAway, "moving"))
		_, _, _ = c.ReadMessage()
	})
	socket("/ws-cancel", func(c *websocket.Conn) {
		if _, _, err := c.ReadMessage(); err == nil {
			s.cancel()
		}
		_, _, _ = c.ReadMessage()
	})
	socket("/ws-dropping", func(c *websocket.Conn) {
		_ = c.WriteMessage(websocket.TextMessage, []byte("one"))
		_ = c.WriteMessage(websocket.TextMessage, []byte("drop"))
		_, _, err := c.ReadMessage()
		s.note("%v", err)
	})
	socket("/ws-script", func(c *websocket.Conn) {
		for _, m := range []struct {
			kind    int
			text    string
			answers bool
		}{
			{websocket.TextMessage, "one", true}, {websocket.TextMessage, "drop", false},
			{websocket.BinaryMessage, "raw", true}, {websocket.TextMessage, "two", true},
			{websocket.TextMessage, "stop", false},
		} {
			if c.WriteMessage(m.kind, []byte(m.text)) != nil {
				return
			}
			if m.answers {
				kind, data, err := c.ReadMessage()
				if err != nil {
					s.note("%v", err)
					return
				}
				s.note("%d %s", kind, data)
			}
		}
		_, _, err := c.ReadMessage()
		s.note("%v", err)
	})
	s.Server = httptest.NewServer(mux)
	return s
}
