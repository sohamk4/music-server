// ws/stream/protocol.go
package stream

import "encoding/json"

// Client → Server
type ClientMsg struct {
	Type   string `json:"type"`              // "open" | "seek" | "close"
	SongID int64  `json:"song_id,omitempty"` // for "open"
	Offset int64  `json:"offset,omitempty"`  // for "seek" (byte offset)
}

// Server → Client (text frames, JSON)
type ServerMsg struct {
	Type        string `json:"type"` // "meta" | "seeked" | "end" | "error"
	ContentType string `json:"content_type,omitempty"`
	Size        int64  `json:"size,omitempty"`
	Format      string `json:"format,omitempty"`
	Offset      int64  `json:"offset,omitempty"`
	Error       string `json:"error,omitempty"`
}

func (s ServerMsg) Bytes() []byte {
	b, _ := json.Marshal(s) // struct of primitives — cannot fail
	return b
}
