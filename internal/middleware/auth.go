package middleware

import (
	"context"
	"net/http"
	"strings"
)

// TokenVerifier verifies an authentication token and returns its user ID.
type TokenVerifier interface {
	Verify(token string) (int64, error)
}

type contextKey string

const userIDKey contextKey = "user_id"

// RequireAuth rejects unauthenticated requests and stores user ID in context.
func RequireAuth(verifier TokenVerifier, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := tokenFromRequest(r)
		if token == "" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}

		userID, err := verifier.Verify(token)
		if err != nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}

		ctx := ContextWithUserID(r.Context(), userID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// ContextWithUserID returns a context containing the authenticated user ID.
func ContextWithUserID(ctx context.Context, userID int64) context.Context {
	return context.WithValue(ctx, userIDKey, userID)
}

// UserIDFromContext extracts the authenticated user ID from a request context.
func UserIDFromContext(ctx context.Context) (int64, bool) {
	userID, ok := ctx.Value(userIDKey).(int64)
	return userID, ok && userID > 0
}

func tokenFromRequest(r *http.Request) string {
	if token := cleanBearerToken(r.Header.Get("Authorization")); token != "" {
		return token
	}

	for _, name := range []string{"Authorization", "auth_token", "token"} {
		cookie, err := r.Cookie(name)
		if err == nil {
			if token := cleanBearerToken(cookie.Value); token != "" {
				return token
			}
		}
	}

	return ""
}

func cleanBearerToken(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if strings.HasPrefix(strings.ToLower(value), "bearer ") {
		return strings.TrimSpace(value[len("bearer "):])
	}
	return value
}
