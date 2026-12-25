package runner_ws

import (
	"time"

	"github.com/gorilla/websocket"
)

const (
	// A phone that takes longer than this to receive a message is disconnected
	writeTimeout = 10 * time.Second
	// The phones only send small messages
	maxMessageBytes = 4096
)

// keepAlive sends pings, so networks do not drop a quiet connection. Phones answer them by themselves.
// Reading fails once a phone has been silent for the timeout. The result stops the pings.
func keepAlive(ws *websocket.Conn, interval, timeout time.Duration) (stop func()) {
	ws.SetReadLimit(maxMessageBytes)
	ws.SetReadDeadline(time.Now().Add(timeout))
	ws.SetPongHandler(func(string) error {
		return ws.SetReadDeadline(time.Now().Add(timeout))
	})

	done := make(chan struct{})
	go func() {
		ping := time.NewTicker(interval)
		defer ping.Stop()
		for {
			select {
			case <-done:
				return
			case <-ping.C:
				// WriteControl is the one write that is allowed next to another
				if err := ws.WriteControl(websocket.PingMessage, nil, time.Now().Add(writeTimeout)); err != nil {
					return
				}
			}
		}
	}()
	return func() { close(done) }
}
