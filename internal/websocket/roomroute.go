package websocket

import "github.com/go-chi/chi/v5"

func SetupRoomroute(r chi.Router, h *RoomHandler) {
	r.Get("/", h.roomjoining)
}
