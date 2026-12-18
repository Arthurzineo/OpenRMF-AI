//go:build integration

package platform

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/auth"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/database"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/middleware"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/organizational_profile"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/organizations"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/users"
	"golang.org/x/crypto/bcrypt"
)

func TestPlatformHTTPContractsIntegration(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		url = "postgres://openrmf:openrmf@localhost:5433/openrmf_ai?sslmode=disable"
	}
	ctx := context.Background()
	if err := database.Up(ctx, url, filepath.Join("..", "..", "migrations")); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	actorID := uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO users(id,name,email,password_hash) VALUES($1,'http-operator',$2,'test-only')`, actorID, actorID.String()+"@example.test"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO platform_operators(user_id,role) VALUES($1,'owner')`, actorID); err != nil {
		t.Fatal(err)
	}
	var orgID uuid.UUID
	inviteEmail := "http-first-" + uuid.NewString() + "@example.test"
	t.Cleanup(func() {
		if orgID != uuid.Nil {
			pool.Exec(ctx, `DELETE FROM invitation_outbox WHERE invitation_id IN (SELECT id FROM organization_invitations WHERE organization_id=$1)`, orgID)
			pool.Exec(ctx, `DELETE FROM organization_invitations WHERE organization_id=$1`, orgID)
			pool.Exec(ctx, `DELETE FROM platform_create_requests WHERE organization_id=$1`, orgID)
			pool.Exec(ctx, `DELETE FROM organizations WHERE id=$1`, orgID)
		}
		pool.Exec(ctx, `DELETE FROM platform_operators WHERE user_id=$1`, actorID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, actorID)
		pool.Exec(ctx, `DELETE FROM users WHERE email=$1`, inviteEmail)
	})
	inviteKey := []byte("0123456789abcdefghijklmnopqrstuv")
	service := NewService(pool, Options{InviteKey: inviteKey, Profiles: organizational_profile.NewRepository(pool), Users: users.NewService(users.NewRepository(pool), bcrypt.MinCost), Members: organizations.NewMembersRepository(pool)})
	issuer := auth.NewIssuer([]byte("http-platform-test-secret"), time.Hour)
	jwt, err := issuer.Sign(actorID)
	if err != nil {
		t.Fatal(err)
	}
	router := chi.NewRouter()
	Mount(router, NewHandler(service), middleware.RequireJWT(issuer), nil)
	request := func(method, path, body, key string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+jwt)
		if key != "" {
			req.Header.Set("Idempotency-Key", key)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}
	if rec := request(http.MethodGet, "/platform/me", "", ""); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"role":"owner"`) {
		t.Fatalf("me: %d %s", rec.Code, rec.Body)
	}
	key := "http-test-" + uuid.NewString()
	createBody := `{"name":"HTTP Institute","admin_email":"` + inviteEmail + `"}`
	rec := request(http.MethodPost, "/platform/organizations", createBody, key)
	if rec.Code != http.StatusCreated || strings.Contains(rec.Body.String(), inviteEmail) || strings.Contains(rec.Body.String(), "token") {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	var created struct {
		Data OrganizationView `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	orgID = created.Data.ID
	if orgID == uuid.Nil || created.Data.Status != "pending_activation" {
		t.Fatalf("created=%#v", created)
	}
	for _, path := range []string{"/platform/summary", "/platform/organizations?page=1&page_size=10", "/platform/organizations/" + orgID.String(), "/platform/audit"} {
		if rec := request(http.MethodGet, path, "", ""); rec.Code != http.StatusOK {
			t.Fatalf("GET %s: %d %s", path, rec.Code, rec.Body)
		}
	}
	if rec := request(http.MethodPost, "/platform/organizations", createBody, key); rec.Code != http.StatusOK {
		t.Fatalf("idempotent replay: %d %s", rec.Code, rec.Body)
	}
	if rec := request(http.MethodPost, "/platform/organizations", `{"name":"Changed","admin_email":"`+inviteEmail+`"}`, key); rec.Code != http.StatusConflict {
		t.Fatalf("idempotency conflict: %d %s", rec.Code, rec.Body)
	}
	if rec := request(http.MethodPost, "/platform/organizations/"+orgID.String()+"/invitations/resend", "", ""); rec.Code != http.StatusConflict {
		t.Fatalf("resend cooldown: %d %s", rec.Code, rec.Body)
	}
	if rec := request(http.MethodPost, "/platform/organizations/"+orgID.String()+"/suspend", `{"reason_code":"policy"}`, ""); rec.Code != http.StatusConflict {
		t.Fatalf("pending suspension: %d %s", rec.Code, rec.Body)
	}
	if rec := request(http.MethodPost, "/invitations/accept", `{"token":"invalid-token-long-enough-to-parse","email":"`+inviteEmail+`","name":"Name","password":"StrongPassword123!"}`, ""); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid invitation: %d %s", rec.Code, rec.Body)
	}
	if rec := request(http.MethodGet, "/platform/summary?filter=private", "", ""); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("summary filter: %d %s", rec.Code, rec.Body)
	}
	if rec := request(http.MethodGet, "/platform/organizations?email="+inviteEmail, "", ""); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("list filter: %d %s", rec.Code, rec.Body)
	}
	if rec := request(http.MethodGet, "/platform/organizations/not-a-uuid", "", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("bad id: %d %s", rec.Code, rec.Body)
	}
	var invitationID uuid.UUID
	var nonce, ciphertext []byte
	if err := pool.QueryRow(ctx, `SELECT i.id,b.nonce,b.ciphertext FROM organization_invitations i JOIN invitation_outbox b ON b.invitation_id=i.id
		WHERE i.organization_id=$1`, orgID).Scan(&invitationID, &nonce, &ciphertext); err != nil {
		t.Fatal(err)
	}
	invite, err := decryptInvite(inviteKey, invitationID, nonce, ciphertext)
	if err != nil {
		t.Fatal(err)
	}
	acceptBody, err := json.Marshal(AcceptInvitationRequest{Token: invite.Token, Name: "First Admin", Email: inviteEmail, Password: "StrongPassword123!"})
	if err != nil {
		t.Fatal(err)
	}
	if rec := request(http.MethodPost, "/invitations/accept", string(acceptBody), ""); rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), invite.Token) {
		t.Fatalf("accept invitation: %d %s", rec.Code, rec.Body)
	}
	if rec := request(http.MethodPost, "/platform/organizations/"+orgID.String()+"/suspend", `{"reason_code":"policy"}`, ""); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"suspended"`) {
		t.Fatalf("suspend: %d %s", rec.Code, rec.Body)
	}
	if rec := request(http.MethodPost, "/platform/organizations/"+orgID.String()+"/resume", `{"reason_code":"operational"}`, ""); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"active"`) {
		t.Fatalf("resume: %d %s", rec.Code, rec.Body)
	}
}
