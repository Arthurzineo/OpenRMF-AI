package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/mail"
	"net/smtp"
	"time"

	"github.com/jackc/pgx/v5"
)

// ConfigureMail requires implicit TLS. Without a relay, verification stays disabled.
func (s *Service) ConfigureMail(address, from, user, password string) error {
	return s.configureMail(address, from, user, password, nil)
}

// Production uses the system trust store. Tests supply a loopback CA.
func (s *Service) configureMail(address, from, user, password string, roots *x509.CertPool) error {
	if address == "" && from == "" && user == "" && password == "" {
		return nil
	}
	host, port, err := net.SplitHostPort(address)
	sender, parseErr := mail.ParseAddress(from)
	if err != nil || host == "" || port == "" || parseErr != nil || sender.Address != from || user == "" || password == "" {
		return errors.New("invalid SMTP configuration")
	}
	deliver := func(ctx context.Context, to, message string) error {
		recipient, err := mail.ParseAddress(to)
		if err != nil || recipient.Address != to {
			return errors.New("invalid recipient")
		}
		d := tls.Dialer{NetDialer: &net.Dialer{Timeout: 5 * time.Second}, Config: &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12, RootCAs: roots}}
		conn, err := d.DialContext(ctx, "tcp", address)
		if err != nil {
			return err
		}
		defer conn.Close()
		if err = conn.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
			return err
		}
		c, err := smtp.NewClient(conn, host)
		if err != nil {
			return err
		}
		defer c.Close()
		if err = c.Auth(smtp.PlainAuth("", user, password, host)); err != nil {
			return err
		}
		if err = c.Mail(from); err != nil {
			return err
		}
		if err = c.Rcpt(to); err != nil {
			return err
		}
		w, err := c.Data()
		if err != nil {
			return err
		}
		if _, err = fmt.Fprintf(w, "From: %s\r\nTo: %s\r\nSubject: %s\r\n", from, to, message); err != nil {
			return err
		}
		return w.Close()
	}
	s.mailer = func(ctx context.Context, to, code string) error {
		return deliver(ctx, to, "Verify your OpenRMF AI email\r\n\r\nYour single-use verification code (valid for 15 minutes): "+code)
	}
	s.reviewMailer = func(ctx context.Context, to, stage, project string) error {
		return deliver(ctx, to, "OpenRMF AI operational review: "+stage+"\r\n\r\nSign in to your usual OpenRMF AI workspace and review project "+project+". No reply or credentials are required.")
	}
	return nil
}

func (s *Service) sendVerification(ctx context.Context, id string) error {
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return err
	}
	code := base64.RawURLEncoding.EncodeToString(random[:])
	hash := sha256.Sum256([]byte(code))
	var email string
	err := s.pool.QueryRow(ctx, `UPDATE users SET verification_digest=$2,verification_sent_at=now()
 WHERE id=$1 AND is_active AND email_verified_at IS NULL
 AND (verification_sent_at IS NULL OR verification_sent_at < now()-interval '1 minute') RETURNING email`, id, hash[:]).Scan(&email)
	if err != nil {
		return err
	}
	return s.mailer(ctx, email, code)
}

func (h *Handler) SendVerification(w http.ResponseWriter, r *http.Request) {
	id, ok := UserIDFrom(r.Context())
	if !ok {
		writeUnauthorized(w, "login required")
		return
	}
	if h.service.mailer == nil {
		http.NotFound(w, r)
		return
	}
	err := h.service.sendVerification(r.Context(), id.String())
	if errors.Is(err, pgx.ErrNoRows) {
		w.WriteHeader(http.StatusTooManyRequests)
		return
	}
	if err != nil {
		writeInternal(w)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Service) confirmVerification(ctx context.Context, id, code string) (bool, error) {
	hash := sha256.Sum256([]byte(code))
	tag, err := s.pool.Exec(ctx, `UPDATE users SET email_verified_at=now(),verification_digest=NULL
 WHERE id=$1 AND is_active AND email_verified_at IS NULL AND verification_digest=$2
 AND verification_sent_at>now()-interval '15 minutes'`, id, hash[:])
	return tag.RowsAffected() == 1, err
}

func (h *Handler) ConfirmVerification(w http.ResponseWriter, r *http.Request) {
	id, ok := UserIDFrom(r.Context())
	if !ok {
		writeUnauthorized(w, "login required")
		return
	}
	if h.service.mailer == nil {
		http.NotFound(w, r)
		return
	}
	var body struct{ Code string }
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 512)).Decode(&body) != nil || len(body.Code) != 22 {
		writeBadRequestValidationError(w, "invalid code", []string{"code"})
		return
	}
	valid, err := h.service.confirmVerification(r.Context(), id.String(), body.Code)
	if err != nil {
		writeInternal(w)
		return
	}
	if !valid {
		writeBadRequestValidationError(w, "invalid or expired code", []string{"code"})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
