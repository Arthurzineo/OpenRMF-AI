package platform

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/mail"
	"net/smtp"
	"strconv"
	"strings"
	"time"
)

type SMTPSender struct {
	Host     string
	Port     int
	Username string
	Password string
	From     string
}

func (s SMTPSender) Validate() error {
	from, err := mail.ParseAddress(s.From)
	if err != nil || from.Address != s.From {
		return errors.New("invalid SMTP sender address")
	}
	if s.Host == "" || s.Port < 1 || s.Port > 65535 || s.Username == "" || s.Password == "" {
		return ErrUnavailable
	}
	return nil
}

func (s SMTPSender) SendInvitation(ctx context.Context, recipient, link string) error {
	if err := s.Validate(); err != nil {
		return err
	}
	from := s.From
	var err error
	to, err := mail.ParseAddress(recipient)
	if err != nil || to.Address != recipient {
		return errors.New("invalid recipient address")
	}
	deadline, ok := ctx.Deadline()
	if !ok {
		deadline = time.Now().Add(15 * time.Second)
	}
	conn, err := (&net.Dialer{Timeout: time.Until(deadline)}).DialContext(ctx, "tcp", net.JoinHostPort(s.Host, strconv.Itoa(s.Port)))
	if err != nil {
		return err
	}
	defer conn.Close()
	if err := conn.SetDeadline(deadline); err != nil {
		return err
	}
	client, err := smtp.NewClient(conn, s.Host)
	if err != nil {
		return err
	}
	defer client.Close()
	if ok, _ := client.Extension("STARTTLS"); !ok {
		return errors.New("SMTP STARTTLS required")
	}
	if err := client.StartTLS(&tls.Config{ServerName: s.Host, MinVersion: tls.VersionTLS12}); err != nil {
		return err
	}
	if err := client.Auth(smtp.PlainAuth("", s.Username, s.Password, s.Host)); err != nil {
		return err
	}
	if err := client.Mail(from); err != nil {
		return err
	}
	if err := client.Rcpt(to.Address); err != nil {
		return err
	}
	w, err := client.Data()
	if err != nil {
		return err
	}
	message := "From: " + from + "\r\nTo: " + to.Address + "\r\nSubject: OpenRMF AI administrator invitation\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n" +
		"You have been invited to administer an OpenRMF AI institution.\r\nOpen this link within 48 hours:\r\n" + strings.ReplaceAll(link, "\n", "") + "\r\nIf you did not expect this, ignore this email.\r\n"
	if _, err := fmt.Fprint(w, message); err != nil {
		return err
	}
	return w.Close()
}
