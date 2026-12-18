package platform

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestDispatcherRejectsInsecureInvitationOrigin(t *testing.T) {
	d := &Dispatcher{Pool: &pgxpool.Pool{}, BaseURL: "http://example.test", Key: make([]byte, 32), Sender: SMTPSender{}}
	if !errors.Is(d.Validate(), ErrInvalidInput) {
		t.Fatal("cleartext origin accepted")
	}
	d.BaseURL = "https://user:pass@example.test"
	if !errors.Is(d.Validate(), ErrInvalidInput) {
		t.Fatal("credentialed origin accepted")
	}
	d.Pool = nil
	d.BaseURL = "https://example.test"
	if _, err := d.DispatchOne(context.Background()); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("missing pool error=%v", err)
	}
}

func TestSMTPSenderRefusesCleartextServerBeforeAuthentication(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	commands := make(chan string, 1)
	go func() {
		conn, acceptErr := listener.Accept()
		if acceptErr != nil {
			return
		}
		defer conn.Close()
		_, _ = fmt.Fprint(conn, "220 local.test ESMTP\r\n")
		reader := bufio.NewReader(conn)
		line, readErr := reader.ReadString('\n')
		if readErr != nil {
			return
		}
		commands <- line
		_, _ = fmt.Fprint(conn, "250 local.test\r\n")
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	sender := SMTPSender{Host: "127.0.0.1", Port: listener.Addr().(*net.TCPAddr).Port,
		Username: "test-user", Password: "synthetic-password", From: "invites@example.test"}
	err = sender.SendInvitation(ctx, "first@example.test", "https://example.test/invitations/accept#token=fake")
	if err == nil || !strings.Contains(err.Error(), "STARTTLS") {
		t.Fatalf("cleartext SMTP error=%v", err)
	}
	select {
	case command := <-commands:
		if !strings.HasPrefix(command, "EHLO ") {
			t.Fatalf("unexpected SMTP command before STARTTLS: %q", command)
		}
	case <-ctx.Done():
		t.Fatal("SMTP test server did not receive EHLO")
	}
}

func TestSMTPSenderRejectsInvalidConfigurationBeforeNetwork(t *testing.T) {
	valid := SMTPSender{Host: "smtp.example.test", Port: 587, Username: "user", Password: "secret", From: "invites@example.test"}
	if err := valid.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []SMTPSender{
		{Host: valid.Host, Port: valid.Port, Username: valid.Username, Password: valid.Password, From: "bad\r\nBcc: attacker@example.test"},
		{Host: valid.Host, Port: 0, Username: valid.Username, Password: valid.Password, From: valid.From},
		{Host: valid.Host, Port: valid.Port, Username: valid.Username, From: valid.From},
	} {
		if err := bad.Validate(); err == nil {
			t.Fatal("invalid SMTP sender accepted")
		}
	}
}
