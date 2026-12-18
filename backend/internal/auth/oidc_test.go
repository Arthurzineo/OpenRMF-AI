package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"golang.org/x/oauth2"
)

func TestEnterpriseOnlySignIn(t *testing.T) {
	s := &Service{cookieSecure: true, issuer: NewIssuer(make([]byte, 32), time.Hour)}
	if s.ConfigureOIDC(context.Background(), "http://id.example.test", "client", "", "", "") == nil {
		t.Fatal("partial setup accepted")
	}
	s.enterprise = &enterpriseLogin{acr: "mfa", oauth: oauth2.Config{ClientID: "test", Endpoint: oauth2.Endpoint{AuthURL: "https://id.example.test/authorize"}}}
	r := chi.NewRouter()
	Mount(r, s, func(next http.Handler) http.Handler { return next })
	for _, path := range []string{"/auth/login", "/auth/register"} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("POST", path, nil))
		if w.Code != 404 && w.Code != 405 {
			t.Fatal("local entry point available")
		}
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", "/auth/oidc/start", nil))
	dest, err := url.Parse(w.Header().Get("Location"))
	if err != nil || w.Code != 302 || len(w.Result().Cookies()) != 1 {
		t.Fatal("missing OIDC redirect or binding")
	}
	c := w.Result().Cookies()[0]
	q := dest.Query()
	if c.MaxAge != 300 || !c.Secure || !c.HttpOnly || c.SameSite != http.SameSiteLaxMode || q.Get("state") != bindFlow("state", c.Value) || q.Get("nonce") != bindFlow("nonce", c.Value) || q.Get("code_challenge") != oauth2.S256ChallengeFromVerifier(c.Value) || q.Get("acr_values") != "mfa" {
		t.Fatal("incorrect flow binding")
	}
	bad := httptest.NewRequest("GET", "/auth/oidc/callback?state=invalid&code=unused", nil)
	bad.AddCookie(c)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, bad)
	if w.Code != 401 {
		t.Fatal("mismatched state accepted")
	}
}
