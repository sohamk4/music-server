package services

import (
	"fmt"
	"log"
	"net/http"
	"sync"
	"sync/atomic"

	"github.com/gorilla/websocket"
	"github.com/sohamk4/music-server/internal/user/repository"
)

const (
	readBufSize       = 1024
	writeBufSize      = 64*1024 + 1024
	messageBufferSize = 256
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  readBufSize,
	WriteBufferSize: writeBufSize,
	CheckOrigin:     func(r *http.Request) bool { return true }, // TODO(prod): allowlist
}

type TicketStore interface {
	Issue(userID int64) (string, error)
	Consume(ticket string) (int64, bool)
}

type RoomService struct {
	userRepo    repository.UserRepository
	seq         atomic.Uint64
	shutdown    chan struct{}
	once        sync.Once
	playbackSvc *PlaybackService
	tickets     TicketStore
}

func NewRoomService(userRepo repository.UserRepository, tickets TicketStore) *RoomService {
	return &RoomService{
		userRepo: userRepo,
		shutdown: make(chan struct{}),
		tickets:  tickets,
	}
}

// SetPlaybackService breaks the constructor cycle between RoomService and
// PlaybackService. Call exactly once at startup, before serving traffic.
func (s *RoomService) SetPlaybackService(p *PlaybackService) {
	if p == nil {
		panic("SetPlaybackService: nil")
	}
	if s.playbackSvc != nil {
		panic("SetPlaybackService: already set")
	}
	s.playbackSvc = p
}

func (s *RoomService) HandleRoom(w http.ResponseWriter, r *http.Request) {
	select {
	case <-s.shutdown:
		http.Error(w, "server shutting down", http.StatusServiceUnavailable)
		return
	default:
	}
	ticket := r.URL.Query().Get("ticket")
	userID, ok := s.tickets.Consume(ticket)
	if !ok {
		http.Error(w, `{"error":"invalid or expired ticket"}`, http.StatusUnauthorized)
		return
	}

	roomName := r.URL.Query().Get("room")
	if roomName == "" {
		http.Error(w, `{"error":"room name required"}`, http.StatusBadRequest)
		return
	}

	realRoom := getRoom(roomName)

	socket, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Println("ws upgrade error:", err)
		return
	}

	client := &Client{
		connection:  socket,
		receive:     make(chan []byte, messageBufferSize),
		room:        realRoom,
		name:        fmt.Sprintf("user_%d", userID),
		done:        make(chan struct{}),
		playbackSvc: s.playbackSvc,
	}

	realRoom.join <- client

	defer func() {
		realRoom.leave <- client
	}()

	// Sync-on-join: send current playback state if any.
	if s.playbackSvc != nil {
		if st, err := s.playbackSvc.Get(r.Context(), roomName); err == nil {
			client.sendPlaybackState(st)
		}
	}

	go client.writeMessages()
	client.readMessages(r.Context())
}

// BroadcastToRoom implements the Broadcaster interface. Non-blocking.
func (s *RoomService) BroadcastToRoom(roomName string, msg []byte) {
	r, ok := lookupRoom(roomName)
	if !ok {
		return
	}
	select {
	case r.forwardmsg <- msg:
	default:
		// room wedged; drop. Playback self-corrects on the client.
	}
}

func (s *RoomService) Shutdown() {
	s.once.Do(func() {
		close(s.shutdown)
		mu.Lock()
		for name, r := range rooms {
			close(r.shutdown)
			delete(rooms, name)
		}
		mu.Unlock()
	})
}
