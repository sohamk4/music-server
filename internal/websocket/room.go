package websocket

import (
	"sync"
)

type room struct {
	name       string
	clients    map[*Client]struct{}
	join       chan *Client
	leave      chan *Client
	forwardmsg chan []byte
}

func NewRoom(name string) *room {
	return &room{
		name:       name,
		clients:    make(map[*Client]struct{}),
		join:       make(chan *Client),
		leave:      make(chan *Client),
		forwardmsg: make(chan []byte, 64), // buffered
	}
}

func (r *room) roomroutine() {
	for {
		select {
		case client := <-r.join:
			r.clients[client] = struct{}{}

		case client := <-r.leave:
			if _, ok := r.clients[client]; ok {
				delete(r.clients, client)
				close(client.receive)
				_ = client.connection.Close() // unblock reader
			}

		case msg := <-r.forwardmsg:
			for client := range r.clients {
				select {
				case client.receive <- msg:
				default:
					// slow client — drop & evict
					delete(r.clients, client)
					close(client.receive)
					_ = client.connection.Close()
				}
			}
		}
	}
}

var (
	rooms = make(map[string]*room)
	mu    sync.Mutex
)

func getRoom(name string) *room {
	mu.Lock()
	defer mu.Unlock()
	if r, ok := rooms[name]; ok {
		return r
	}
	r := NewRoom(name)
	rooms[name] = r
	go r.roomroutine() // safe: started under lock → exactly once per name
	return r
}
