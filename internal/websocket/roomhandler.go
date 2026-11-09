package websocket

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

type RoomHandler struct {
	RoomService *RoomService
}

func NewRoomHandler(rs *RoomService) *RoomHandler {
	return &RoomHandler{RoomService: rs}
}

// roomjoining is a plain http.HandlerFunc — chi can call it directly.
func (h *RoomHandler) roomjoining(w http.ResponseWriter, r *http.Request) {
	h.RoomService.HandleRoom(w, r)
}

func SetupRoomRoute(r chi.Router, h *RoomHandler) {
	r.Get("/", h.roomjoining)
}
