package websocket

import (
	"encoding/json"
	"log"
	"time"

	"github.com/gorilla/websocket"
)

type Client struct {
	//Socket connection of the user
	connection *websocket.Conn

	//Reciecve Channel
	receive chan []byte

	//Room in which the client is
	room *room

	name string

	done chan struct{}
}

const (
	// A peer must respond to a ping within pongWait, or readMessages
	// gives up and tears down the connection.
	pongWait = 60 * time.Second

	// Send a ping slightly more often than pongWait so the client has
	// time to respond before the deadline expires.
	pingPeriod = (pongWait * 9) / 10 // 54s

	// Every write (message OR ping) gets this deadline. If the OS send
	// buffer is full for this long, the peer is wedged — bail out.
	writeWait = 10 * time.Second

	// Protect against giant frames from a malicious/buggy client.
	maxMessageSize = 4096
)

// Used to send messages from Client to Room(indirectly to all Clients in the room)
func (c *Client) readMessages() {
	defer close(c.done)
	defer c.connection.Close() // ensure the socket is torn down even if writer is stuck

	c.connection.SetReadLimit(maxMessageSize)
	_ = c.connection.SetReadDeadline(time.Now().Add(pongWait))
	c.connection.SetPongHandler(func(string) error {
		// Each pong from the peer resets the deadline.
		return c.connection.SetReadDeadline(time.Now().Add(pongWait))
	})

	for {
		_, msg, err := c.connection.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err,
				websocket.CloseGoingAway, websocket.CloseNormalClosure) {
				log.Printf("client %s read error: %v", c.name, err)
			}
			return
		}

		outgoing := map[string]string{
			"name":    c.name,
			"message": string(msg),
		}
		jsMessage, err := json.Marshal(outgoing)
		if err != nil {
			// Can't happen for map[string]string, but guard anyway.
			log.Printf("client %s marshal error: %v", c.name, err)
			continue
		}

		select {
		case c.room.forwardmsg <- jsMessage:
			// handed off to the room for broadcast
		case <-c.done:
			return
		}
	}
}

// Used to Recieve Message from Room(from other clients) to Client
// It does NOT own c.done — it only observes it.
func (c *Client) writeMessages() {
	ticker := time.NewTicker(pingPeriod)
	defer ticker.Stop()
	defer c.connection.Close()

	for {
		select {
		case msg, ok := <-c.receive:
			_ = c.connection.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				// Room closed c.receive → we've been evicted; send a
				// polite close frame before exiting.
				_ = c.connection.WriteMessage(websocket.CloseMessage,
					websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""))
				return
			}
			if err := c.connection.WriteMessage(websocket.TextMessage, msg); err != nil {
				log.Printf("client %s write error: %v", c.name, err)
				return
			}

		case <-ticker.C:
			_ = c.connection.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.connection.WriteMessage(websocket.PingMessage, nil); err != nil {
				log.Printf("client %s ping error: %v", c.name, err)
				return
			}

		case <-c.done:
			return
		}
	}
}
