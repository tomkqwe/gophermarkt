package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRequireAuthAuthorizationHeader(t *testing.T) {
	verifier := &fakeVerifier{userID: 12}
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		userID, ok := UserIDFromContext(r.Context())
		if !ok || userID != 12 {
			t.Fatalf("userID = %d, ok = %v", userID, ok)
		}
		w.WriteHeader(http.StatusOK)
	})

	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.Header.Set("Authorization", "Bearer token")
	recorder := httptest.NewRecorder()

	RequireAuth(verifier, next).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}
	if verifier.token != "token" {
		t.Fatalf("token = %q, want token", verifier.token)
	}
}

func TestRequireAuthCookie(t *testing.T) {
	verifier := &fakeVerifier{userID: 15}
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.AddCookie(&http.Cookie{Name: "auth_token", Value: "cookie-token"})
	recorder := httptest.NewRecorder()

	RequireAuth(verifier, next).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}
	if verifier.token != "cookie-token" {
		t.Fatalf("token = %q, want cookie-token", verifier.token)
	}
}

func TestRequireAuthRejectsMissingToken(t *testing.T) {
	verifier := &fakeVerifier{userID: 15}
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Fatal("next handler was called")
	})

	request := httptest.NewRequest(http.MethodGet, "/", nil)
	recorder := httptest.NewRecorder()

	RequireAuth(verifier, next).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusUnauthorized)
	}
}

type fakeVerifier struct {
	userID int64
	token  string
	err    error
}

func (f *fakeVerifier) Verify(token string) (int64, error) {
	f.token = token
	return f.userID, f.err
}
