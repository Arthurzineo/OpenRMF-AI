package auth

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"net/http"
	"net/url"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/google/uuid"
	"golang.org/x/oauth2"
)

type enterpriseLogin struct {
	oauth    oauth2.Config
	verifier *oidc.IDTokenVerifier
	acr      string
}

func httpsEndpoint(v string) bool {
	u, err := url.Parse(v)
	return err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && u.Fragment == "" && u.RawQuery == ""
}

func (s *Service) ConfigureOIDC(ctx context.Context, issuer, client, secret, callback, acr string) error {
	if issuer == "" && client == "" && secret == "" && callback == "" && acr == "" {
		return nil
	}
	invalid := errors.New("invalid enterprise sign-in configuration")
	u, err := url.Parse(callback)
	if err != nil || !httpsEndpoint(issuer) || !httpsEndpoint(callback) || u.Path != "/api/v1/auth/oidc/callback" || client == "" || secret == "" || acr == "" || !s.cookieSecure || s.TokenTTLSeconds() > 3600 || s.TokenTTLSeconds() < 1 {
		return invalid
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	p, err := oidc.NewProvider(ctx, issuer)
	if err != nil {
		return invalid
	}
	var info struct {
		JWKS string `json:"jwks_uri"`
	}
	ep := p.Endpoint()
	if p.Claims(&info) != nil || !httpsEndpoint(info.JWKS) || !httpsEndpoint(ep.AuthURL) || !httpsEndpoint(ep.TokenURL) {
		return invalid
	}
	s.enterprise = &enterpriseLogin{oauth: oauth2.Config{ClientID: client, ClientSecret: secret, Endpoint: ep, RedirectURL: callback, Scopes: []string{oidc.ScopeOpenID}}, verifier: p.Verifier(&oidc.Config{ClientID: client}), acr: acr}
	return nil
}

const flowCookie = "__Host-openrmf-flow"

func bindFlow(purpose, verifier string) string {
	hash := sha256.Sum256([]byte(purpose + ":" + verifier))
	return base64.RawURLEncoding.EncodeToString(hash[:])
}
func setFlow(w http.ResponseWriter, v string, age int) {
	http.SetCookie(w, &http.Cookie{Name: flowCookie, Value: v, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: age})
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
}
func (h *Handler) startOIDC(w http.ResponseWriter, r *http.Request) {
	p := h.service.enterprise
	verifier := oauth2.GenerateVerifier()
	setFlow(w, verifier, 300)
	dest := p.oauth.AuthCodeURL(bindFlow("state", verifier), oauth2.S256ChallengeOption(verifier), oidc.Nonce(bindFlow("nonce", verifier)), oauth2.SetAuthURLParam("acr_values", p.acr))
	http.Redirect(w, r, dest, http.StatusFound)
}
func (h *Handler) finishOIDC(w http.ResponseWriter, r *http.Request) {
	setFlow(w, "", -1)
	fail := func() { http.Error(w, "Enterprise sign-in could not be completed.", http.StatusUnauthorized) }
	c, err := r.Cookie(flowCookie)
	q := r.URL.Query()
	if err != nil || len(c.Value) != 43 || len(q["state"]) != 1 || len(q["code"]) != 1 || q.Get("code") == "" || q.Has("error") || subtle.ConstantTimeCompare([]byte(q.Get("state")), []byte(bindFlow("state", c.Value))) != 1 {
		fail()
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	p := h.service.enterprise
	tok, err := p.oauth.Exchange(ctx, q.Get("code"), oauth2.VerifierOption(c.Value))
	if err != nil {
		fail()
		return
	}
	raw, _ := tok.Extra("id_token").(string)
	id, err := p.verifier.Verify(ctx, raw)
	if err != nil || id.Subject == "" || id.Nonce != bindFlow("nonce", c.Value) {
		fail()
		return
	}
	var claims struct {
		ACR string `json:"acr"`
		AZP string `json:"azp"`
	}
	if id.Claims(&claims) != nil || claims.ACR != p.acr || ((len(id.Audience) > 1 || claims.AZP != "") && claims.AZP != p.oauth.ClientID) {
		fail()
		return
	}
	var user uuid.UUID
	var version int64
	err = h.service.pool.QueryRow(ctx, `SELECT u.id,u.session_version FROM users u JOIN oidc_identities i ON i.user_id=u.id WHERE i.issuer=$1 AND i.subject=$2 AND u.is_active`, id.Issuer, id.Subject).Scan(&user, &version)
	if err != nil {
		fail()
		return
	}
	token, err := h.service.issuer.signVersion(user, version)
	if err != nil || !h.setSessionCookies(w, token, h.service.TokenTTLSeconds()) {
		fail()
		return
	}
	http.Redirect(w, r, "/dashboard", http.StatusSeeOther)
}
