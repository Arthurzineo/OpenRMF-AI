package middleware

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/auth"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/server"
)

func TestRequireJWTRejectsMissingHeader(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/probe", nil)

	testJWTHandler(t, time.Hour, uuid.New()).ServeHTTP(rec, req)

	assertJWTError(t, rec, http.StatusUnauthorized, server.CodeUnauthorized, "invalid or missing token")
}

func TestRequireJWTRejectsMalformedHeader(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/probe", nil)
	req.Header.Set("Authorization", "Token abc")

	testJWTHandler(t, time.Hour, uuid.New()).ServeHTTP(rec, req)

	assertJWTError(t, rec, http.StatusUnauthorized, server.CodeUnauthorized, "invalid or missing token")
}

func TestRequireJWTRejectsBogusToken(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/probe", nil)
	req.Header.Set("Authorization", "Bearer not-a-token")

	testJWTHandler(t, time.Hour, uuid.New()).ServeHTTP(rec, req)

	assertJWTError(t, rec, http.StatusUnauthorized, server.CodeUnauthorized, "invalid or missing token")
}

func TestRequireJWTRejectsBadSignature(t *testing.T) {
	tokenIssuer := auth.NewIssuer([]byte("wrong-secret"), time.Hour)
	token, err := tokenIssuer.Sign(uuid.New())
	if err != nil {
		t.Fatalf("Sign() error = %v", err)
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/probe", nil)
	req.Header.Set("Authorization", "Bearer "+token)

	testJWTHandler(t, time.Hour, uuid.New()).ServeHTTP(rec, req)

	assertJWTError(t, rec, http.StatusUnauthorized, server.CodeUnauthorized, "invalid or missing token")
}

func TestRequireJWTRejectsWrongAlgorithm(t *testing.T) {
	userID := uuid.New()
	claims := auth.Claims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userID.String(),
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		},
	}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS384, claims).SignedString([]byte("test-secret"))
	if err != nil {
		t.Fatalf("SignedString() error = %v", err)
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/probe", nil)
	req.Header.Set("Authorization", "Bearer "+token)

	testJWTHandler(t, time.Hour, userID).ServeHTTP(rec, req)

	assertJWTError(t, rec, http.StatusUnauthorized, server.CodeUnauthorized, "invalid or missing token")
}

func TestRequireJWTRejectsExpiredToken(t *testing.T) {
	issuer := auth.NewIssuer([]byte("test-secret"), -time.Hour)
	userID := uuid.New()
	token, err := issuer.Sign(userID)
	if err != nil {
		t.Fatalf("Sign() error = %v", err)
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/probe", nil)
	req.Header.Set("Authorization", "Bearer "+token)

	testJWTHandlerWithIssuer(t, issuer, userID).ServeHTTP(rec, req)

	assertJWTError(t, rec, http.StatusUnauthorized, server.CodeTokenExpired, "token expired")
}

func TestRequireJWTPassesUserIDInContext(t *testing.T) {
	issuer := auth.NewIssuer([]byte("test-secret"), time.Hour)
	userID := uuid.New()
	token, err := issuer.Sign(userID)
	if err != nil {
		t.Fatalf("Sign() error = %v", err)
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/probe", nil)
	req.Header.Set("Authorization", "Bearer "+token)

	testJWTHandlerWithIssuer(t, issuer, userID).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
}

func TestRequireJWTReadsTokenFromCookie(t *testing.T) {
	issuer := auth.NewIssuer([]byte("test-secret"), time.Hour)
	userID := uuid.New()
	token, err := issuer.Sign(userID)
	if err != nil {
		t.Fatalf("Sign() error = %v", err)
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/probe", nil)
	req.AddCookie(&http.Cookie{Name: auth.AuthTokenCookieName, Value: token})

	testJWTHandlerWithIssuer(t, issuer, userID).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
}

func testJWTHandler(t *testing.T, ttl time.Duration, wantUserID uuid.UUID) http.Handler {
	t.Helper()
	return testJWTHandlerWithIssuer(t, auth.NewIssuer([]byte("test-secret"), ttl), wantUserID)
}

func testJWTHandlerWithIssuer(t *testing.T, issuer *auth.Issuer, wantUserID uuid.UUID) http.Handler {
	t.Helper()

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, ok := auth.UserIDFrom(r.Context())
		if !ok {
			t.Fatal("user_id missing from context")
		}
		if got != wantUserID {
			t.Fatalf("user_id = %v, want %v", got, wantUserID)
		}
		w.WriteHeader(http.StatusOK)
	})

	return RequireJWT(issuer)(next)
}

func assertJWTError(t *testing.T, rec *httptest.ResponseRecorder, wantStatus int, wantCode server.ErrorCode, wantMessage string) {
	t.Helper()

	if rec.Code != wantStatus {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, wantStatus, rec.Body.String())
	}

	var body struct {
		Error struct {
			Code    server.ErrorCode `json:"code"`
			Message string           `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("response is not valid JSON: %v", err)
	}
	if body.Error.Code != wantCode {
		t.Fatalf("error.code = %v, want %v", body.Error.Code, wantCode)
	}
	if body.Error.Message != wantMessage {
		t.Fatalf("error.message = %q, want %q", body.Error.Message, wantMessage)
	}
}
