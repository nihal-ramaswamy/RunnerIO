package runner_ws

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// Issue 26: a quiet connection stays open, and one to a phone that is gone does not
func TestKeepAlive(t *testing.T) {
	closed := make(chan struct{}, 1)
	upgrader := websocket.Upgrader{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		defer ws.Close()
		defer keepAlive(ws, 20*time.Millisecond, 200*time.Millisecond)()
		ws.ReadMessage()
		closed <- struct{}{}
	}))
	defer server.Close()

	ws, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()

	var answering atomic.Bool
	answering.Store(true)
	answer := ws.PingHandler()
	ws.SetPingHandler(func(data string) error {
		if !answering.Load() {
			return nil
		}
		return answer(data)
	})
	go ws.ReadMessage()

	select {
	case <-closed:
		t.Fatal("Expected a quiet connection that answers pings to stay open")
	case <-time.After(time.Second):
	}
	answering.Store(false)
	select {
	case <-closed:
	case <-time.After(2 * time.Second):
		t.Error("Expected the connection to close when the pings are not answered")
	}
}
