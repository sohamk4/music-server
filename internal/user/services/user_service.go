package services

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/sohamk4/music-server/internal/mail"
	"github.com/sohamk4/music-server/internal/mail/templates"
	"github.com/sohamk4/music-server/internal/user/models"
	"golang.org/x/crypto/bcrypt"

	"github.com/sohamk4/music-server/internal/platform"

	"github.com/sohamk4/music-server/internal/user/repository"
)

var (
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrUsernameTaken      = errors.New("username already taken")
	ErrEmailTaken         = errors.New("email already registered")
)

type UserService interface {
	Register(ctx context.Context, username, email, password string) (*models.User, error)
	Login(ctx context.Context, identifier, password string, clientIP net.IP) (*models.User, string, error)
	ParseToken(token string) (int64, error)
}

type userService struct {
	repo       repository.UserRepository
	cfg        platform.Config
	mailConfig mail.Config
}

func NewUserService(repo repository.UserRepository, cfg platform.Config, mailConfig mail.Config) UserService {
	return &userService{repo: repo, cfg: cfg, mailConfig: mailConfig}
}

func (s *userService) Register(ctx context.Context, username, email, password string) (*models.User, error) {
	username = strings.TrimSpace(strings.ToLower(username))
	email = strings.TrimSpace(strings.ToLower(email))

	// Pre-check duplicates for clean error messages (the DB constraint
	// is still the source of truth under concurrency).
	if _, err := s.repo.FindByUsername(ctx, username); err == nil {
		return nil, ErrUsernameTaken
	} else if !errors.Is(err, repository.ErrNotFound) {
		return nil, fmt.Errorf("check username: %w", err)
	}
	if _, err := s.repo.FindByEmail(ctx, email); err == nil {
		return nil, ErrEmailTaken
	} else if !errors.Is(err, repository.ErrNotFound) {
		return nil, fmt.Errorf("check email: %w", err)
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, fmt.Errorf("hash password: %w", err)
	}

	u, err := s.repo.Create(ctx, &models.User{
		Username:     username,
		Email:        email,
		PasswordHash: string(hash),
	})
	if err != nil {
		// A race can still hit the DB constraint — translate it.
		if errors.Is(err, repository.ErrDuplicateUser) {
			return nil, ErrUsernameTaken
		}
		return nil, fmt.Errorf("create user: %w", err)
	}
	tpl, _ := templates.GetRegistrationTemplate()
	data := templates.RegistrationData{Username: username, Email: email}
	err = mail.SendMail(s.mailConfig, email, "User Registration", tpl, data)
	if err != nil {
		fmt.Printf("Failed to send email: %v\n", err)
		return nil, errors.New("Failed to send Registration email")
	}
	return u, nil
}

func ipString(ip net.IP) string {
	if ip == nil {
		return ""
	}
	return ip.String()
}

func (s *userService) Login(ctx context.Context, identifier, password string, clientIP net.IP) (*models.User, string, error) {
	identifier = strings.TrimSpace(strings.ToLower(identifier))

	var (
		u   *models.User
		err error
	)
	// Accept either username or email.
	if strings.Contains(identifier, "@") {
		u, err = s.repo.FindByEmail(ctx, identifier)
	} else {
		u, err = s.repo.FindByUsername(ctx, identifier)
	}

	if errors.Is(err, repository.ErrNotFound) {
		// Constant-ish time: still run a bcrypt compare to avoid timing leaks.
		_ = bcrypt.CompareHashAndPassword([]byte("$2a$10$invalidinvalidinvalidinvalidinvalidinvalidinvalidinvalid"), []byte(password))
		return nil, "", ErrInvalidCredentials
	}
	if err != nil {
		return nil, "", fmt.Errorf("lookup user: %w", err)
	}

	if err := bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)); err != nil {
		return nil, "", ErrInvalidCredentials
	}

	token, err := s.issueToken(u.ID)
	if err != nil {
		return nil, "", fmt.Errorf("issue token: %w", err)
	}
	if u.Username != s.cfg.AppUsername {
		err = mail.NotifyDeveloperLogin(s.mailConfig, u.Username, u.Email, ipString(clientIP))
		if err != nil {
			fmt.Printf("Failed to send email: %v\n", err)
		}
	}
	return u, token, nil
}

func (s *userService) issueToken(userID int64) (string, error) {
	now := time.Now()
	claims := jwt.RegisteredClaims{
		Subject:   fmt.Sprintf("%d", userID),
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(s.cfg.JWTExpiry)),
		Issuer:    "music-server",
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return tok.SignedString(s.cfg.JWTSecret)
}

func (s *userService) ParseToken(tokenStr string) (int64, error) {
	claims := &jwt.RegisteredClaims{}
	tok, err := jwt.ParseWithClaims(tokenStr, claims, func(t *jwt.Token) (any, error) {
		if t.Method != jwt.SigningMethodHS256 {
			return nil, fmt.Errorf("unexpected signing method: %v", t.Method.Alg())
		}
		return s.cfg.JWTSecret, nil
	})
	if err != nil || !tok.Valid {
		return 0, errors.New("invalid token")
	}
	var id int64
	if _, err := fmt.Sscanf(claims.Subject, "%d", &id); err != nil {
		return 0, errors.New("invalid subject")
	}
	return id, nil
}
