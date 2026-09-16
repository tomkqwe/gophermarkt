package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/tomkqwe/gophermarkt/internal/model"
	"github.com/tomkqwe/gophermarkt/internal/repository"
)

// UserRepository is the storage contract required by AuthService.
type UserRepository interface {
	CreateUser(ctx context.Context, login string, passwordHash []byte) (model.User, error)
	UserByLogin(ctx context.Context, login string) (model.User, error)
}

// AuthService handles registration and login use cases.
type AuthService struct {
	users  UserRepository
	tokens *TokenManager
}

// NewAuthService creates an authentication service.
func NewAuthService(users UserRepository, tokens *TokenManager) *AuthService {
	return &AuthService{users: users, tokens: tokens}
}

// Register creates a user and returns an authentication token.
func (s *AuthService) Register(ctx context.Context, login string, password string) (string, error) {
	login = strings.TrimSpace(login)
	if login == "" || strings.TrimSpace(password) == "" {
		return "", ErrInvalidInput
	}

	if len(password) > maxPasswordBytes {
		return "", ErrInvalidInput
	}

	passwordHash, err := hashPassword(password)
	if err != nil {
		return "", err
	}

	user, err := s.users.CreateUser(ctx, login, passwordHash)
	if err != nil {
		if errors.Is(err, repository.ErrUserExists) {
			return "", ErrLoginTaken
		}
		return "", fmt.Errorf("register user: %w", err)
	}

	return s.tokens.Issue(user.ID)
}

// Login authenticates a user and returns an authentication token.
func (s *AuthService) Login(ctx context.Context, login string, password string) (string, error) {
	login = strings.TrimSpace(login)
	if login == "" || strings.TrimSpace(password) == "" {
		return "", ErrInvalidInput
	}

	user, err := s.users.UserByLogin(ctx, login)
	if err != nil {
		if errors.Is(err, repository.ErrUserNotFound) {
			return "", ErrInvalidCredentials
		}
		return "", fmt.Errorf("find user: %w", err)
	}
	if !verifyPassword(user.PasswordHash, password) {
		return "", ErrInvalidCredentials
	}

	return s.tokens.Issue(user.ID)
}
