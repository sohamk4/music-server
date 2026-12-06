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

type PlaybackState struct {
	SongID        int64
	StartedAt     time.Time
	StartOffsetMs int64
	IsPlaying     bool
	PausedAtMs    int64
}

// PlaybackStore persists room playback state.
type PlaybackStore interface {
	Get(ctx context.Context, room string) (*PlaybackState, error)
	Put(ctx context.Context, room string, s *PlaybackState) error
}

// MemPlaybackStore is an in-memory PlaybackStore.
type MemPlaybackStore struct {
	mu   sync.RWMutex
	data map[string]*PlaybackState
}

func NewMemPlaybackStore() *MemPlaybackStore {
	return &MemPlaybackStore{data: make(map[string]*PlaybackState)}
}

func (s *PlaybackState) Clone() *PlaybackState {
	if s == nil {
		return nil
	}
	cp := *s
	return &cp
}

func (m *MemPlaybackStore) Get(_ context.Context, room string) (*PlaybackState, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	s, ok := m.data[room]
	if !ok {
		return nil, ErrNoPlayback
	}
	return s.Clone(), nil
}

func (m *MemPlaybackStore) Put(_ context.Context, room string, s *PlaybackState) error {
	if s == nil {
		return ErrInvalidInput
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.data[room] = s.Clone()
	return nil
}
