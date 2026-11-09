package dto

import "time"

// ---- Requests ----

type RegisterRequest struct {
	Username string `json:"username"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

type LoginRequest struct {
	Username string `json:"username"` // or email
	Password string `json:"password"`
}

// ---- Responses ----

type UserResponse struct {
	ID        int64     `json:"id"`
	Username  string    `json:"username"`
	Email     string    `json:"email"`
	CreatedAt time.Time `json:"created_at"`
}

type AuthResponse struct {
	Token string       `json:"token"`
	User  UserResponse `json:"user"`
}

// ---- Validation ----

func (r RegisterRequest) Validate() error {
	if len(r.Username) < 3 || len(r.Username) > 32 {
		return ErrValidation("username must be 3–32 characters")
	}
	if len(r.Password) < 8 {
		return ErrValidation("password must be at least 8 characters")
	}
	if !looksLikeEmail(r.Email) {
		return ErrValidation("invalid email")
	}
	return nil
}

func (r LoginRequest) Validate() error {
	if r.Username == "" || r.Password == "" {
		return ErrValidation("username and password required")
	}
	return nil
}

// Small helper — full RFC 5322 validation is overkill here.
func looksLikeEmail(s string) bool {
	at := -1
	for i, c := range s {
		if c == '@' {
			if at >= 0 {
				return false
			}
			at = i
		}
	}
	if at <= 0 || at == len(s)-1 {
		return false
	}
	return true
}

// ---- Validation error type ----

type ValidationError struct{ Msg string }

func (e ValidationError) Error() string { return e.Msg }

func ErrValidation(msg string) ValidationError { return ValidationError{Msg: msg} }
