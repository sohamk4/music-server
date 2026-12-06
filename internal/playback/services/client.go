package services

import (
	"context"
	"encoding/json"
	"log"
	"time"

	"github.com/gorilla/websocket"
)

type Client struct {
	connection  *websocket.Conn
	receive     chan []byte
	room        *room
	name        string
	done        chan struct{}
	playbackSvc *PlaybackService
}

const (
	pongWait       = 60 * time.Second
	pingPeriod     = (pongWait * 9) / 10
	writeWait      = 10 * time.Second
	maxMessageSize = 4096
)

// readMessages reads frames, dispatches them, and owns c.done.
func (c *Client) readMessages(ctx context.Context) {
	defer close(c.done)
	defer c.connection.Close()

	c.connection.SetReadLimit(maxMessageSize)
	_ = c.connection.SetReadDeadline(time.Now().Add(pongWait))
	c.connection.SetPongHandler(func(string) error {
		return c.connection.SetReadDeadline(time.Now().Add(pongWait))
	})

	for {
		_, raw, err := c.connection.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err,
				websocket.CloseGoingAway, websocket.CloseNormalClosure) {
				log.Printf("client %s read error: %v", c.name, err)
			}
			return
		}

		c.handleMessage(ctx, raw)

		select {
		case <-c.done:
			return
		default:
		}
	}
}

func (c *Client) handleMessage(ctx context.Context, raw []byte) {
	var msg struct {
		Type     string `json:"type"`
		Content  string `json:"content,omitempty"`
		SongID   int64  `json:"song_id,omitempty"`
		OffsetMs int64  `json:"offset_ms,omitempty"`
	}
	if err := json.Unmarshal(raw, &msg); err != nil {
		c.sendJSON(map[string]string{"type": "error", "error": "bad json"})
		return
	}

	switch msg.Type {
	case "chat":
		c.handleChat(raw)

	case "play":
		if c.playbackSvc == nil {
			c.sendJSON(map[string]string{"type": "error", "error": "playback not configured"})
			return
		}
		if _, err := c.playbackSvc.Play(ctx, c.room.name, msg.SongID); err != nil {
			c.sendJSON(map[string]string{"type": "error", "error": err.Error()})
		}

	case "seek":
		if c.playbackSvc == nil {
			c.sendJSON(map[string]string{"type": "error", "error": "playback not configured"})
			return
		}
		if _, err := c.playbackSvc.Seek(ctx, c.room.name, msg.OffsetMs); err != nil {
			c.sendJSON(map[string]string{"type": "error", "error": err.Error()})
		}

	case "pause":
		if c.playbackSvc == nil {
			c.sendJSON(map[string]string{"type": "error", "error": "playback not configured"})
			return
		}
		if _, err := c.playbackSvc.Pause(ctx, c.room.name); err != nil {
			c.sendJSON(map[string]string{"type": "error", "error": err.Error()})
		}

	case "resume":
		if c.playbackSvc == nil {
			c.sendJSON(map[string]string{"type": "error", "error": "playback not configured"})
			return
		}
		if _, err := c.playbackSvc.Resume(ctx, c.room.name); err != nil {
			c.sendJSON(map[string]string{"type": "error", "error": err.Error()})
		}

	case "state":
		if c.playbackSvc == nil {
			c.sendJSON(map[string]any{"type": "playback", "is_playing": false})
			return
		}
		st, err := c.playbackSvc.Get(ctx, c.room.name)
		if err != nil {
			c.sendJSON(map[string]any{"type": "playback", "is_playing": false})
			return
		}
		c.sendPlaybackState(st)

	default:
		c.sendJSON(map[string]string{"type": "error", "error": "unknown type"})
	}
}

func (c *Client) handleChat(raw []byte) {
	outgoing := map[string]string{
		"name":    c.name,
		"message": string(raw),
		"type":    "chat",
	}
	jsMessage, err := json.Marshal(outgoing)
	if err != nil {
		log.Printf("client %s marshal error: %v", c.name, err)
		return
	}
	select {
	case c.room.forwardmsg <- jsMessage:
	case <-c.done:
	default:
		// room buffer full — drop rather than block the reader
	}
}

func (c *Client) sendJSON(v any) {
	b, err := json.Marshal(v)
	if err != nil {
		log.Printf("client %s sendJSON marshal error: %v", c.name, err)
		return
	}
	select {
	case c.receive <- b:
	case <-c.done:
	default:
		// slow client — drop
	}
}

func (c *Client) sendPlaybackState(st *PlaybackState) {
	c.sendJSON(map[string]any{
		"type":            "playback",
		"song_id":         st.SongID,
		"started_at":      st.StartedAt.UTC().Format(time.RFC3339Nano),
		"start_offset_ms": st.StartOffsetMs,
		"is_playing":      st.IsPlaying,
		"paused_at_ms":    st.PausedAtMs,
		"server_now":      time.Now().UTC().Format(time.RFC3339Nano),
	})
}

func (c *Client) writeMessages() {
	ticker := time.NewTicker(pingPeriod)
	defer ticker.Stop()
	defer c.connection.Close()

	for {
		select {
		case msg, ok := <-c.receive:
			_ = c.connection.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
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
			_ = c.connection.SetWriteDeadline(time.Now().Add(writeWait))
			_ = c.connection.WriteMessage(websocket.CloseMessage,
				websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""))
			return
		}
	}
}
