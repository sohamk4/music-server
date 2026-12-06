package websocket

import (
	"fmt"
	"log"
	"net/http"
	"sync/atomic"

	"github.com/sohamk4/music-server/internal/user/repository"

	"github.com/gorilla/websocket"
)

const (
	socketBufferSize  = 1024
	messageBufferSize = 256
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  socketBufferSize,
	WriteBufferSize: socketBufferSize,

	// Change this in production to check the actual origin.
	CheckOrigin: func(r *http.Request) bool {
		return true
	},
}

type TicketStore interface {
	Issue(userID int64) (string, error)
	Consume(ticket string) (int64, bool)
}

type RoomService struct {
	userRepo repository.UserRepository
	seq      atomic.Uint64
	tickets  TicketStore
	shutdown chan struct{}
}

func NewRoomserivce(userRepo repository.UserRepository, tickets TicketStore) *RoomService {
	return &RoomService{
		userRepo: userRepo,
		tickets:  tickets,
	}
}

func (s *RoomService) HandleRoom(w http.ResponseWriter, r *http.Request) {
	roomName := r.URL.Query().Get("room")
	if roomName == "" {
		http.Error(w, `{"error":"room name required"}`, http.StatusBadRequest)
		return
	}

	realRoom := getRoom(roomName)

	socket, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		// Upgrade already wrote an HTTP error response.
		log.Println("ws upgrade error:", err)
		return
	}

	client := &Client{
		connection: socket,
		receive:    make(chan []byte, messageBufferSize),
		room:       realRoom,
		name:       fmt.Sprintf("user_%d", s.seq.Add(1)),
		done:       make(chan struct{}),
	}

	// Register. Use a select against a closed-service ctx if you have one.
	realRoom.join <- client

	// Cleanup must run no matter how we exit.
	defer func() {
		// Closing done unblocks the write pump.
		close(client.done)
		// Non-blocking-ish handoff; room loop always drains leave.
		realRoom.leave <- client
		_ = socket.Close()
	}()

	go client.writeMessages()

	// Blocks until the peer closes / read error.
	client.readMessages()
}

func (s *RoomService) Shutdown() { close(s.shutdown) }
