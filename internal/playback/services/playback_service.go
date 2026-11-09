package services

import (
	"context"
	"encoding/json"
	"time"
)

// Broadcaster is the interface PlaybackService depends on to push
// messages to a room. RoomService implements it.
type Broadcaster interface {
	BroadcastToRoom(roomName string, msg []byte)
}

type PlaybackService struct {
	store PlaybackStore
	rooms Broadcaster // may be nil during construction; set via SetBroadcaster or NewPlaybackService
}

func NewPlaybackService(store PlaybackStore, rooms Broadcaster) *PlaybackService {
	return &PlaybackService{store: store, rooms: rooms}
}

// Get returns the current playback state for a room, or ErrNoPlayback.
func (s *PlaybackService) Get(ctx context.Context, room string) (*PlaybackState, error) {
	return s.store.Get(ctx, room)
}

// Play starts a song from offset 0 in a room. Replaces any existing state.
func (s *PlaybackService) Play(ctx context.Context, room string, songID int64) (*PlaybackState, error) {
	if songID <= 0 {
		return nil, ErrInvalidInput
	}
	st := &PlaybackState{
		SongID:        songID,
		StartedAt:     time.Now().UTC(),
		StartOffsetMs: 0,
		IsPlaying:     true,
		PausedAtMs:    0,
	}
	if err := s.store.Put(ctx, room, st); err != nil {
		return nil, err
	}
	s.broadcast(room, st)
	return st, nil
}

// Seek moves to a position within the current song. Re-anchors started_at
// so computed position == offsetMs right now.
func (s *PlaybackService) Seek(ctx context.Context, room string, offsetMs int64) (*PlaybackState, error) {
	if offsetMs < 0 {
		return nil, ErrInvalidInput
	}
	cur, err := s.store.Get(ctx, room)
	if err != nil {
		return nil, err
	}
	cur.StartedAt = time.Now().UTC()
	cur.StartOffsetMs = offsetMs
	cur.IsPlaying = true
	cur.PausedAtMs = 0
	if err := s.store.Put(ctx, room, cur); err != nil {
		return nil, err
	}
	s.broadcast(room, cur)
	return cur, nil
}

// Pause freezes the current position.
func (s *PlaybackService) Pause(ctx context.Context, room string) (*PlaybackState, error) {
	cur, err := s.store.Get(ctx, room)
	if err != nil {
		return nil, err
	}
	if !cur.IsPlaying {
		return cur, nil
	}
	elapsed := time.Since(cur.StartedAt).Milliseconds()
	cur.PausedAtMs = cur.StartOffsetMs + elapsed
	cur.IsPlaying = false
	if err := s.store.Put(ctx, room, cur); err != nil {
		return nil, err
	}
	s.broadcast(room, cur)
	return cur, nil
}

// Resume un-pauses by re-anchoring started_at so the computed position
// equals paused_at_ms right now.
func (s *PlaybackService) Resume(ctx context.Context, room string) (*PlaybackState, error) {
	cur, err := s.store.Get(ctx, room)
	if err != nil {
		return nil, err
	}
	if cur.IsPlaying {
		return cur, nil
	}
	cur.StartedAt = time.Now().UTC().Add(-time.Duration(cur.PausedAtMs) * time.Millisecond)
	cur.StartOffsetMs = 0
	cur.IsPlaying = true
	cur.PausedAtMs = 0
	if err := s.store.Put(ctx, room, cur); err != nil {
		return nil, err
	}
	s.broadcast(room, cur)
	return cur, nil
}

// broadcast marshals the state (including server_now for clock offset
// estimation) and pushes it to the room.
func (s *PlaybackService) broadcast(room string, st *PlaybackState) {
	if s.rooms == nil {
		return // not yet wired; safe no-op
	}
	msg, err := json.Marshal(map[string]any{
		"type":            "playback",
		"song_id":         st.SongID,
		"started_at":      st.StartedAt.UTC().Format(time.RFC3339Nano),
		"start_offset_ms": st.StartOffsetMs,
		"is_playing":      st.IsPlaying,
		"paused_at_ms":    st.PausedAtMs,
		"server_now":      time.Now().UTC().Format(time.RFC3339Nano),
	})
	if err != nil {
		return // cannot happen for this struct; ignore
	}
	s.rooms.BroadcastToRoom(room, msg)
}
