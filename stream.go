package main

import (
	"fmt"
	"time"

	"github.com/gorilla/websocket"
	"github.com/jmoiron/jsonq"
)

const (
	pingPeriod     = 15 * time.Second
	reconnectDelay = 5 * time.Second
	readWait       = 15 * time.Second
)

// certStreamEventStream connects to the given CertStream WebSocket URL and
// returns channels of decoded events and connection errors. It reconnects
// automatically, matching the previous certstream-go client behavior.
func certStreamEventStream(certStreamURL string, skipHeartbeats bool) (chan jsonq.JsonQuery, chan error) {
	outputStream := make(chan jsonq.JsonQuery)
	errStream := make(chan error)

	go func() {
		for {
			c, _, err := websocket.DefaultDialer.Dial(certStreamURL, nil)
			if err != nil {
				errStream <- fmt.Errorf("Error connecting to certstream! Sleeping a few seconds and reconnecting... %w", err)
				time.Sleep(reconnectDelay)
				continue
			}

			done := make(chan struct{})

			go func() {
				ticker := time.NewTicker(pingPeriod)
				defer ticker.Stop()

				for {
					select {
					case <-ticker.C:
						c.WriteMessage(websocket.PingMessage, nil)
					case <-done:
						return
					}
				}
			}()

			for {
				var v interface{}
				c.SetReadDeadline(time.Now().Add(readWait))
				err = c.ReadJSON(&v)
				if err != nil {
					errStream <- fmt.Errorf("Error decoding json frame! %w", err)
					c.Close()
					break
				}

				jq := jsonq.NewQuery(v)

				res, err := jq.String("message_type")
				if err != nil {
					errStream <- fmt.Errorf("Could not create jq object. Malformed json input recieved. Skipping. %w", err)
					continue
				}

				if skipHeartbeats && res == "heartbeat" {
					continue
				}

				outputStream <- *jq
			}
			close(done)
		}
	}()

	return outputStream, errStream
}
