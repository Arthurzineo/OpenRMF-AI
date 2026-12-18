//go:build integration

package auth

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/oauth2"
)

func TestOIDCVerifiedSubjectAndACR(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("isolated database required")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal("database unavailable")
	}
	defer pool.Close()
	id := uuid.New()
	if _, err = pool.Exec(ctx, "INSERT INTO users(id,name,email,password_hash) VALUES($1,'SSO',$2,'disabled')", id, id.String()+"@example.test"); err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, "DELETE FROM users WHERE id=$1", id)
	const issuer = "https://id.example.test"
	if _, err = pool.Exec(ctx, "INSERT INTO oidc_identities(issuer,subject,user_id) VALUES($1,$2,$3)", issuer, id.String(), id); err != nil {
		t.Fatal(err)
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	v := oauth2.GenerateVerifier()
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.FormValue("code_verifier") != v {
			w.WriteHeader(400)
			return
		}
		sub, acr := id.String(), "mfa"
		switch r.FormValue("code") {
		case "wrong-sub":
			sub = uuid.NewString()
		case "weak":
			acr = "weak"
		}
		raw, err := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{"iss": issuer, "sub": sub, "acr": acr, "aud": "test", "exp": time.Now().Add(time.Minute).Unix(), "iat": time.Now().Unix(), "nonce": bindFlow("nonce", v)}).SignedString(key)
		if err != nil {
			w.WriteHeader(500)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"access_token": uuid.NewString(), "token_type": "Bearer", "id_token": raw})
	}))
	defer provider.Close()
	s := &Service{cookieSecure: true, pool: pool, issuer: NewIssuer(make([]byte, 32), time.Minute), enterprise: &enterpriseLogin{
		acr: "mfa", oauth: oauth2.Config{ClientID: "test", Endpoint: oauth2.Endpoint{TokenURL: provider.URL}},
		verifier: oidc.NewVerifier(issuer, &oidc.StaticKeySet{PublicKeys: []crypto.PublicKey{&key.PublicKey}}, &oidc.Config{ClientID: "test"}),
	}}
	for code, want := range map[string]int{"weak": 401, "wrong-sub": 401, "ok": 303} {
		req := httptest.NewRequest("GET", "/auth/oidc/callback?code="+code+"&state="+bindFlow("state", v), nil)
		req.AddCookie(&http.Cookie{Name: flowCookie, Value: v})
		w := httptest.NewRecorder()
		NewHandler(s).finishOIDC(w, req)
		if w.Code != want {
			t.Fatalf("expected %d got %d", want, w.Code)
		}
	}
}
