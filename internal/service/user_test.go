package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
	"time"

	"github.com/tomkqwe/gophermarkt/internal/model"
	"github.com/tomkqwe/gophermarkt/internal/repository"
)

func TestAuthServiceRegister(t *testing.T) {
	tokens := NewTokenManager("secret", time.Hour)
	users := &fakeUserRepository{createdUser: model.User{ID: 7, Login: "user"}}
	svc := NewAuthService(users, tokens)

	token, err := svc.Register(context.Background(), " user ", "password")
	if err != nil {
		t.Fatalf("Register returned error: %v", err)
	}
	if users.createdLogin != "user" {
		t.Fatalf("created login = %q, want user", users.createdLogin)
	}
	if len(users.createdHash) == 0 || string(users.createdHash) == "password" {
		t.Fatalf("password hash was not generated: %q", users.createdHash)
	}
	userID, err := tokens.Verify(token)
	if err != nil {
		t.Fatalf("Verify returned error: %v", err)
	}
	if userID != 7 {
		t.Fatalf("token userID = %d, want 7", userID)
	}
}

func TestAuthServiceRegisterErrors(t *testing.T) {
	tests := []struct {
		name    string
		login   string
		pass    string
		repoErr error
		wantErr error
	}{
		{name: "long password", login: "user", pass: strings.Repeat("я", 37), wantErr: ErrInvalidInput},
		{name: "empty login", login: "", pass: "password", wantErr: ErrInvalidInput},
		{name: "empty password", login: "user", pass: " ", wantErr: ErrInvalidInput},
		{name: "duplicate login", login: "user", pass: "password", repoErr: repository.ErrUserExists, wantErr: ErrLoginTaken},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			users := &fakeUserRepository{createErr: tt.repoErr}
			svc := NewAuthService(users, NewTokenManager("secret", time.Hour))

			_, err := svc.Register(context.Background(), tt.login, tt.pass)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("Register error = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestAuthServiceLogin(t *testing.T) {
	hash, err := hashPassword("password")
	if err != nil {
		t.Fatalf("hashPassword returned error: %v", err)
	}

	tokens := NewTokenManager("secret", time.Hour)
	users := &fakeUserRepository{foundUser: model.User{ID: 9, Login: "user", PasswordHash: hash}}
	svc := NewAuthService(users, tokens)

	token, err := svc.Login(context.Background(), "user", "password")
	if err != nil {
		t.Fatalf("Login returned error: %v", err)
	}
	userID, err := tokens.Verify(token)
	if err != nil {
		t.Fatalf("Verify returned error: %v", err)
	}
	if userID != 9 {
		t.Fatalf("token userID = %d, want 9", userID)
	}
}

func TestAuthServiceLoginErrors(t *testing.T) {
	hash, err := hashPassword("password")
	if err != nil {
		t.Fatalf("hashPassword returned error: %v", err)
	}

	tests := []struct {
		name    string
		login   string
		pass    string
		user    model.User
		repoErr error
		wantErr error
	}{
		{name: "empty", login: "", pass: "password", wantErr: ErrInvalidInput},
		{name: "not found", login: "user", pass: "password", repoErr: repository.ErrUserNotFound, wantErr: ErrInvalidCredentials},
		{name: "wrong password", login: "user", pass: "bad", user: model.User{ID: 1, PasswordHash: hash}, wantErr: ErrInvalidCredentials},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			users := &fakeUserRepository{foundUser: tt.user, findErr: tt.repoErr}
			svc := NewAuthService(users, NewTokenManager("secret", time.Hour))

			_, err := svc.Login(context.Background(), tt.login, tt.pass)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("Login error = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestTokenManagerVerifyInvalid(t *testing.T) {
	tokens := NewTokenManager("secret", time.Hour)
	if _, err := tokens.Verify("not-a-token"); err == nil {
		t.Fatal("Verify returned nil error for malformed token")
	}

	tokens.now = func() time.Time { return time.Unix(100, 0) }
	token, err := tokens.Issue(1)
	if err != nil {
		t.Fatalf("Issue returned error: %v", err)
	}
	tokens.now = func() time.Time { return time.Unix(100, 0).Add(2 * time.Hour) }
	if _, err := tokens.Verify(token); err == nil {
		t.Fatal("Verify returned nil error for expired token")
	}
}

func TestVerifyPasswordRejectsMalformedHash(t *testing.T) {
	if verifyPassword([]byte("bad"), "password") {
		t.Fatal("verifyPassword accepted malformed hash")
	}
}

type fakeUserRepository struct {
	createdUser  model.User
	foundUser    model.User
	createErr    error
	findErr      error
	createdLogin string
	createdHash  []byte
}

func (f *fakeUserRepository) CreateUser(_ context.Context, login string, passwordHash []byte) (model.User, error) {
	f.createdLogin = login
	f.createdHash = passwordHash
	if f.createErr != nil {
		return model.User{}, f.createErr
	}
	return f.createdUser, nil
}

func (f *fakeUserRepository) UserByLogin(_ context.Context, _ string) (model.User, error) {
	if f.findErr != nil {
		return model.User{}, f.findErr
	}
	return f.foundUser, nil
}

func TestPasswordHashBcrypt(t *testing.T) {
	password := strings.Repeat("a", maxPasswordBytes)
	first, err := hashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	second, err := hashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	if string(first) == string(second) {
		t.Fatal("identical salted hashes")
	}
	cost, err := bcrypt.Cost(first)
	if err != nil || cost != bcrypt.DefaultCost {
		t.Fatalf("bcrypt cost = %d, %v", cost, err)
	}
	if !verifyPassword(first, password) {
		t.Fatal("correct password rejected")
	}
	for _, wrong := range []string{"wrong", password + "suffix"} {
		if verifyPassword(first, wrong) {
			t.Fatal("incorrect password accepted")
		}
	}
	if _, err := hashPassword(password + "a"); err == nil {
		t.Fatal("oversized password accepted")
	}
}

func TestTokenManagerEmptySecret(t *testing.T) {
	for _, secret := range []string{"", " \t"} {
		tokens := NewTokenManager(secret, time.Hour)
		if token, err := tokens.Issue(1); err == nil || token != "" {
			t.Fatal("issued token with empty secret")
		}
		valid, err := NewTokenManager("secret", time.Hour).Issue(1)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tokens.Verify(valid); err == nil {
			t.Fatal("accepted token with empty secret")
		}
	}
}
