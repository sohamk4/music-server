package wsticket

import (
	"crypto/rand"
	"encoding/hex"
	"sync"
	"time"
)

type TicketStore interface {
	Issue(userID int64) (string, error)
	Consume(ticket string) (int64, bool)
}

type Store struct {
	mu      sync.Mutex
	tickets map[string]entry
	ttl     time.Duration
}

type entry struct {
	userID  int64
	expires time.Time
}

func NewStore(ttl time.Duration) TicketStore {
	s := &Store{
		tickets: make(map[string]entry),
		ttl:     ttl,
	}
	// go s.reap()
	return s
}

// Issue creates a new single-use ticket bound to userID.
func (s *Store) Issue(userID int64) (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	ticket := hex.EncodeToString(b)

	s.mu.Lock()
	s.tickets[ticket] = entry{userID: userID, expires: time.Now().Add(s.ttl)}
	s.mu.Unlock()
	return ticket, nil
}

// Consume atomically looks up and deletes the ticket.
// Returns (userID, true) only if the ticket existed and is unexpired.
func (s *Store) Consume(ticket string) (int64, bool) {
	s.mu.Lock()
	e, ok := s.tickets[ticket]
	if ok {
		delete(s.tickets, ticket) // delete regardless — single use
	}
	s.mu.Unlock()

	if !ok || time.Now().After(e.expires) {
		return 0, false
	}
	return e.userID, true
}

// reap periodically evicts expired tickets so the map doesn't grow forever
func (s *Store) reap() {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for range t.C {
		now := time.Now()
		s.mu.Lock()
		for k, e := range s.tickets {
			if now.After(e.expires) {
				delete(s.tickets, k)
			}
		}
		s.mu.Unlock()
	}
}
