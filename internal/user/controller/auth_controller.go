package controller

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"

	"github.com/sohamk4/music-server/internal/httpx"
	"github.com/sohamk4/music-server/internal/middleware"
	"github.com/sohamk4/music-server/internal/user/models"
	"github.com/sohamk4/music-server/internal/user/services"

	"github.com/sohamk4/music-server/internal/user/dto"
)

type AuthController struct {
	svc     UserService
	log     *slog.Logger
	tickets TicketStore
}

type TicketStore interface {
	Issue(userID int64) (string, error)
	Consume(ticket string) (int64, bool)
}

// Narrow interface so the controller only sees what it needs.
type UserService interface {
	Register(ctx context.Context, username, email, password string) (*models.User, error)
	Login(ctx context.Context, identifier, password string, clientIP net.IP) (*models.User, string, error)
}

func NewAuthController(svc UserService, log *slog.Logger, tickets TicketStore) *AuthController {
	return &AuthController{svc: svc, log: log, tickets: tickets}
}

func (h *AuthController) IssueWSTicket(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserID(r.Context())
	if !ok {
		http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
		return
	}

	ticket, err := h.tickets.Issue(userID)
	if err != nil {
		http.Error(w, `{"error":"internal"}`, http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"ticket": ticket})
}

func (c *AuthController) Register(w http.ResponseWriter, r *http.Request) {
	var req dto.RegisterRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if err := req.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	u, err := c.svc.Register(r.Context(), req.Username, req.Email, req.Password)
	switch {
	case err == nil:
		// fallthrough to success
	case errors.Is(err, services.ErrUsernameTaken):
		writeError(w, http.StatusConflict, "username already taken")
		return
	case errors.Is(err, services.ErrEmailTaken):
		writeError(w, http.StatusConflict, "email already registered")
		return
	default:
		c.log.Error("register failed", "err", err)
		writeError(w, http.StatusInternalServerError, "could not register user")
		return
	}

	// Register returns the user but not a token (user logs in separately).
	// If you'd rather auto-login on register, call Login here.
	writeJSON(w, http.StatusCreated, dto.UserResponse{
		ID:        u.ID,
		Username:  u.Username,
		Email:     u.Email,
		CreatedAt: u.CreatedAt,
	})
}

func (c *AuthController) Login(w http.ResponseWriter, r *http.Request) {
	var req dto.LoginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if err := req.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	clientIP := httpx.ClientIP(r)

	u, token, err := c.svc.Login(r.Context(), req.Username, req.Password, clientIP)
	if err != nil {
		if errors.Is(err, services.ErrInvalidCredentials) {
			writeError(w, http.StatusUnauthorized, "invalid username or password")
			return
		}
		c.log.Error("login failed", "err", err)
		writeError(w, http.StatusInternalServerError, "could not log in")
		return
	}

	writeJSON(w, http.StatusOK, dto.AuthResponse{
		Token: token,
		User: dto.UserResponse{
			ID:        u.ID,
			Username:  u.Username,
			Email:     u.Email,
			CreatedAt: u.CreatedAt,
		},
	})
}

// ---- helpers ----

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
