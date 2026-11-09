package services

import (
	"context"
	"errors"
	"sync"
	"time"
)

var (
	ErrNoPlayback   = errors.New("no playback state")
	ErrInvalidInput = errors.New("invalid input")
)

// PlaybackState is the canonical anchor for a room's playback.
//
// The invariant is:
//
//	position_ms(now) = start_offset_ms + (now - started_at)   // when playing
//	position_ms      = paused_at_ms                            // when paused
//
// Every state change (play, seek, pause, resume) produces a fresh tuple
// of (started_at, start_offset_ms, is_playing, paused_at_ms) that
// preserves this invariant, so every client computing the position
// from the same tuple gets the same answer.
type PlaybackState struct {
	SongID        int64
	StartedAt     time.Time
	StartOffsetMs int64
	IsPlaying     bool
	PausedAtMs    int64
}

// Clone returns a deep copy. Safe because every field is a value type
// or an effectively-immutable time.Time (its *Location is never mutated).
func (s *PlaybackState) Clone() *PlaybackState {
	if s == nil {
		return nil
	}
	cp := *s
	return &cp
}

// PlaybackStore persists room playback state.
type PlaybackStore interface {
	Get(ctx context.Context, room string) (*PlaybackState, error)
	Put(ctx context.Context, room string, s *PlaybackState) error
}

// MemPlaybackStore is an in-memory PlaybackStore. Fine for a single process.
type MemPlaybackStore struct {
	mu   sync.RWMutex
	data map[string]*PlaybackState
}

func NewMemPlaybackStore() *MemPlaybackStore {
	return &MemPlaybackStore{data: make(map[string]*PlaybackState)}
}

func (m *MemPlaybackStore) Get(_ context.Context, room string) (*PlaybackState, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	s, ok := m.data[room]
	if !ok {
		return nil, ErrNoPlayback
	}
	return s.Clone(), nil // return a snapshot; caller can't reach into the store
}

func (m *MemPlaybackStore) Put(_ context.Context, room string, s *PlaybackState) error {
	if s == nil {
		return ErrInvalidInput
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.data[room] = s.Clone() // store a snapshot; caller can't mutate it later
	return nil
}
