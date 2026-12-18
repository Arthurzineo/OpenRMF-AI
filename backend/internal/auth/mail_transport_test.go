package auth

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/http/httptest"
	"net/textproto"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

// Only the loopback listener sees the generated test messages. Do not log
// SMTP payloads, including the AUTH command or verification code, on failure.
func TestMailImplicitTLS(t *testing.T) {
	fixture := httptest.NewTLSServer(nil)
	cert := fixture.TLS.Certificates[0]
	roots := x509.NewCertPool()
	roots.AddCert(fixture.Certificate())
	fixture.Close()
	listener, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12})
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	svc := &Service{}
	host := listener.Addr().String()
	password := uuid.NewString()
	if err := svc.ConfigureMail(host, "sender@example.test", "test", password); err != nil {
		t.Fatal(err)
	}
	failed := make(chan error, 1)
	go func() {
		conn, err := listener.Accept()
		if err == nil {
			defer conn.Close()
			_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
			err = conn.(*tls.Conn).Handshake()
		}
		failed <- err
	}()
	err = svc.reviewMailer(ctx, "review@example.test", "due", uuid.NewString())
	var unknown x509.UnknownAuthorityError
	if !errors.As(err, &unknown) {
		t.Fatal("untrusted TLS certificate was not rejected")
	}
	if <-failed == nil {
		t.Fatal("unexpected TLS handshake success")
	}
	if err := svc.configureMail(host, "sender@example.test", "test", password, roots); err != nil {
		t.Fatal(err)
	}
	code, project := uuid.NewString(), uuid.NewString()
	for _, mode := range []string{"verification", "notice", "relay-failure"} {
		t.Run(mode, func(t *testing.T) {
			received := make(chan string, 1)
			go func() { received <- captureMessage(listener, mode == "relay-failure") }()
			var sendErr error
			if mode == "verification" {
				sendErr = svc.mailer(ctx, "review@example.test", code)
			} else {
				sendErr = svc.reviewMailer(ctx, "review@example.test", "overdue", project)
			}
			var body string
			select {
			case body = <-received:
			case <-ctx.Done():
				t.Fatal("SMTP test timed out")
			}
			if body == "" {
				t.Fatal("SMTP conversation failed before delivery")
			}
			if mode == "relay-failure" {
				if sendErr == nil {
					t.Fatal("relay rejection reported as delivery")
				}
				return
			}
			if sendErr != nil {
				t.Fatal("test delivery failed")
			}
			if mode == "verification" {
				if !strings.Contains(body, code) || strings.Contains(body, project) {
					t.Fatal("verification body mismatch")
				}
			} else if !strings.Contains(body, project) || !strings.Contains(body, "overdue") || strings.Contains(body, code) {
				t.Fatal("notice body mismatch")
			}
		})
	}
}

func captureMessage(l net.Listener, reject bool) string {
	c, err := l.Accept()
	if err != nil {
		return ""
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	r := textproto.NewReader(bufio.NewReader(c))
	fmt.Fprint(c, "220 localhost ESMTP\r\n")
	for _, step := range []struct{ command, reply string }{
		{"EHLO ", "250-localhost\r\n250 AUTH PLAIN"},
		{"AUTH PLAIN ", "235 authenticated"},
		{"MAIL FROM:<sender@example.test>", "250 OK"},
		{"RCPT TO:<review@example.test>", "250 OK"},
		{"DATA", "354 continue"},
	} {
		line, err := r.ReadLine()
		if err != nil || !strings.HasPrefix(line, step.command) {
			return ""
		}
		fmt.Fprint(c, step.reply+"\r\n")
	}
	body, err := r.ReadDotBytes()
	if err != nil {
		return ""
	}
	if reject {
		fmt.Fprint(c, "451 try again later\r\n")
	} else {
		fmt.Fprint(c, "250 accepted\r\n")
	}
	return string(body)
}
