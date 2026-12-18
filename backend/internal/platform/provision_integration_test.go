//go:build integration

package platform

import (
	"context"
	"crypto/sha256"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/database"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/organizational_profile"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/organizations"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/users"
	"golang.org/x/crypto/bcrypt"
)

type captureInvitationSender struct {
	recipient, link string
	calls           int
	fail            bool
}

func (s *captureInvitationSender) SendInvitation(_ context.Context, recipient, link string) error {
	s.recipient, s.link = recipient, link
	s.calls++
	if s.fail {
		return errors.New("synthetic SMTP unavailable")
	}
	return nil
}

func TestProvisionFirstAdminIntegration(t *testing.T) {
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
	actorID := uuid.New()
	email := "first-admin-" + uuid.NewString() + "@example.test"
	if _, err := pool.Exec(ctx, `INSERT INTO users(id,name,email,password_hash) VALUES($1,'operator',$2,'test-only')`, actorID, actorID.String()+"@example.test"); err != nil {
		t.Fatal(err)
	}
	var orgID uuid.UUID
	t.Cleanup(func() {
		if orgID != uuid.Nil {
			pool.Exec(ctx, `DELETE FROM invitation_outbox WHERE invitation_id IN (SELECT id FROM organization_invitations WHERE organization_id=$1)`, orgID)
			pool.Exec(ctx, `DELETE FROM organization_invitations WHERE organization_id=$1`, orgID)
			pool.Exec(ctx, `DELETE FROM platform_create_requests WHERE organization_id=$1`, orgID)
			pool.Exec(ctx, `DELETE FROM organizations WHERE id=$1`, orgID)
		}
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, actorID)
		pool.Exec(ctx, `DELETE FROM users WHERE email=$1`, email)
		pool.Close()
	})
	key := []byte("0123456789abcdefghijklmnopqrstuv")
	service := NewService(pool, Options{InviteKey: key, Profiles: organizational_profile.NewRepository(pool), Users: users.NewService(users.NewRepository(pool), bcrypt.MinCost), Members: organizations.NewMembersRepository(pool)})
	request := CreateOrganizationRequest{Name: "Research Institute", AdminEmail: email}
	idempotencyKey := "test-key-" + uuid.NewString()
	created, replay, err := service.CreateOrganization(ctx, actorID, request, idempotencyKey, "test-request")
	if err != nil || replay {
		t.Fatalf("create: replay=%t err=%v", replay, err)
	}
	orgID = created.ID
	duplicate, replay, err := service.CreateOrganization(ctx, actorID, request, idempotencyKey, "retry")
	if err != nil || !replay || duplicate.ID != orgID {
		t.Fatalf("idempotent retry=%#v replay=%t err=%v", duplicate, replay, err)
	}
	if _, _, err := service.CreateOrganization(ctx, actorID, CreateOrganizationRequest{Name: "Changed institution", AdminEmail: email}, idempotencyKey, "mismatch"); !errors.Is(err, ErrConflict) {
		t.Fatalf("changed payload retry err=%v", err)
	}
	concurrentRequest := CreateOrganizationRequest{Name: "Concurrent Institute", AdminEmail: "parallel-" + uuid.NewString() + "@example.test"}
	concurrentKey := "parallel-" + uuid.NewString()
	type creationResult struct {
		id     uuid.UUID
		replay bool
		err    error
	}
	results := make(chan creationResult, 2)
	var group sync.WaitGroup
	for i := 0; i < 2; i++ {
		group.Add(1)
		go func() {
			defer group.Done()
			item, replay, err := service.CreateOrganization(ctx, actorID, concurrentRequest, concurrentKey, "parallel-request")
			results <- creationResult{item.ID, replay, err}
		}()
	}
	group.Wait()
	close(results)
	var concurrentID uuid.UUID
	replays := 0
	for result := range results {
		if result.err != nil || result.id == uuid.Nil {
			t.Fatalf("concurrent create result=%#v", result)
		}
		if concurrentID == uuid.Nil {
			concurrentID = result.id
		} else if result.id != concurrentID {
			t.Fatalf("duplicate organizations: %s != %s", result.id, concurrentID)
		}
		if result.replay {
			replays++
		}
	}
	if replays != 1 {
		t.Fatalf("idempotent concurrent replay count=%d, want 1", replays)
	}
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM invitation_outbox WHERE invitation_id IN (SELECT id FROM organization_invitations WHERE organization_id=$1)`, concurrentID)
		pool.Exec(ctx, `DELETE FROM organization_invitations WHERE organization_id=$1`, concurrentID)
		pool.Exec(ctx, `DELETE FROM platform_create_requests WHERE organization_id=$1`, concurrentID)
		pool.Exec(ctx, `DELETE FROM organizations WHERE id=$1`, concurrentID)
	})
	if created.Status != "pending_activation" || created.HasAdmin || created.MembersBand != "0" {
		t.Fatalf("unexpected pending organization: %#v", created)
	}
	var invitationID uuid.UUID
	var hash, nonce, ciphertext []byte
	if err := pool.QueryRow(ctx, `SELECT i.id,i.token_hash,o.nonce,o.ciphertext FROM organization_invitations i
		JOIN invitation_outbox o ON o.invitation_id=i.id WHERE i.organization_id=$1`, orgID).Scan(&invitationID, &hash, &nonce, &ciphertext); err != nil {
		t.Fatal(err)
	}
	message, err := decryptInvite(key, invitationID, nonce, ciphertext)
	if err != nil {
		t.Fatal(err)
	}
	if message.Email != email {
		t.Fatalf("invitation recipient = %q", message.Email)
	}
	expected := sha256.Sum256([]byte(message.Token))
	if string(hash) != string(expected[:]) {
		t.Fatal("invitation token hash mismatch")
	}
	if string(ciphertext) == message.Token {
		t.Fatal("invitation outbox persisted plaintext token")
	}
	sender := &captureInvitationSender{}
	dispatcher := Dispatcher{Pool: pool, Key: key, BaseURL: "https://openrmf.example.test", Sender: sender}
	wrongKey := []byte("abcdefghijklmnopqrstuvwxyz012345")
	wrongDispatcher := Dispatcher{Pool: pool, Key: wrongKey, BaseURL: "https://openrmf.example.test", Sender: sender}
	processed, err := wrongDispatcher.DispatchOne(ctx)
	if !processed || err == nil || sender.calls != 0 {
		t.Fatalf("undecryptable invitation processed=%t err=%v calls=%d", processed, err, sender.calls)
	}
	var keyFailureStatus string
	var keyFailureAttempts int
	if err := pool.QueryRow(ctx, `SELECT status,attempts FROM invitation_outbox WHERE invitation_id=$1`, invitationID).Scan(&keyFailureStatus, &keyFailureAttempts); err != nil || keyFailureStatus != "failed" || keyFailureAttempts != 1 {
		t.Fatalf("key failure status=%q attempts=%d err=%v", keyFailureStatus, keyFailureAttempts, err)
	}
	if _, err := pool.Exec(ctx, `UPDATE invitation_outbox SET next_attempt_at=now()-interval '1 second' WHERE invitation_id=$1`, invitationID); err != nil {
		t.Fatal(err)
	}
	processed, err = dispatcher.DispatchOne(ctx)
	if err != nil || !processed || sender.recipient != email || !strings.Contains(sender.link, "#token="+message.Token) {
		t.Fatalf("dispatch: processed=%t recipient=%q err=%v", processed, sender.recipient, err)
	}
	processed, err = dispatcher.DispatchOne(ctx)
	if err != nil || !processed || sender.calls != 2 || sender.recipient != concurrentRequest.AdminEmail {
		t.Fatalf("second invitation dispatch: processed=%t calls=%d err=%v", processed, sender.calls, err)
	}
	processed, err = dispatcher.DispatchOne(ctx)
	if err != nil || processed || sender.calls != 2 {
		t.Fatalf("duplicate dispatch: processed=%t calls=%d err=%v", processed, sender.calls, err)
	}
	oldConcurrentToken := strings.TrimPrefix(sender.link, "https://openrmf.example.test/invitations/accept#token=")
	if err := service.ResendInvitation(ctx, actorID, concurrentID, "too-soon"); !errors.Is(err, ErrConflict) {
		t.Fatalf("invitation resend cooldown error=%v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE organization_invitations SET created_at=now()-interval '10 minutes' WHERE organization_id=$1`, concurrentID); err != nil {
		t.Fatal(err)
	}
	if err := service.ResendInvitation(ctx, actorID, concurrentID, "resend-request"); err != nil {
		t.Fatal(err)
	}
	var oldRevoked bool
	oldConcurrentHash := sha256.Sum256([]byte(oldConcurrentToken))
	if err := pool.QueryRow(ctx, `SELECT revoked_at IS NOT NULL FROM organization_invitations WHERE organization_id=$1 AND token_hash=$2`, concurrentID, oldConcurrentHash[:]).Scan(&oldRevoked); err != nil || !oldRevoked {
		t.Fatalf("old invitation revoked=%t err=%v", oldRevoked, err)
	}
	if _, err := service.AcceptInvitation(ctx, AcceptInvitationRequest{Token: oldConcurrentToken, Email: concurrentRequest.AdminEmail, Name: "Rejected", Password: "StrongPassword123!"}, "rejected-old-token"); !errors.Is(err, ErrInviteInvalid) {
		t.Fatalf("revoked token acceptance error=%v", err)
	}
	var newInviteID uuid.UUID
	var newNonce, newCiphertext []byte
	if err := pool.QueryRow(ctx, `SELECT i.id,b.nonce,b.ciphertext FROM organization_invitations i JOIN invitation_outbox b ON b.invitation_id=i.id
		WHERE i.organization_id=$1 AND i.revoked_at IS NULL AND i.consumed_at IS NULL`, concurrentID).Scan(&newInviteID, &newNonce, &newCiphertext); err != nil {
		t.Fatal(err)
	}
	newMessage, err := decryptInvite(key, newInviteID, newNonce, newCiphertext)
	if err != nil || newMessage.Token == oldConcurrentToken {
		t.Fatalf("replacement invitation invalid: %v", err)
	}
	failingSender := &captureInvitationSender{fail: true}
	retryDispatcher := Dispatcher{Pool: pool, Key: key, BaseURL: "https://openrmf.example.test", Sender: failingSender}
	processed, err = retryDispatcher.DispatchOne(ctx)
	if !processed || err == nil {
		t.Fatalf("delivery failure processed=%t err=%v", processed, err)
	}
	var retryStatus string
	var retryAttempts int
	if err := pool.QueryRow(ctx, `SELECT status,attempts FROM invitation_outbox WHERE invitation_id=$1`, newInviteID).Scan(&retryStatus, &retryAttempts); err != nil || retryStatus != "failed" || retryAttempts != 1 {
		t.Fatalf("delivery retry status=%q attempts=%d err=%v", retryStatus, retryAttempts, err)
	}
	if _, err := pool.Exec(ctx, `UPDATE invitation_outbox SET next_attempt_at=now()-interval '1 second' WHERE invitation_id=$1`, newInviteID); err != nil {
		t.Fatal(err)
	}
	failingSender.fail = false
	processed, err = retryDispatcher.DispatchOne(ctx)
	if !processed || err != nil || failingSender.calls != 2 {
		t.Fatalf("delivery retry processed=%t calls=%d err=%v", processed, failingSender.calls, err)
	}
	var erased bool
	if err := pool.QueryRow(ctx, `SELECT ciphertext IS NULL AND nonce IS NULL FROM invitation_outbox WHERE invitation_id=$1`, invitationID).Scan(&erased); err != nil || !erased {
		t.Fatalf("sent invitation secret erased=%t err=%v", erased, err)
	}
	var auditCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM platform_audit_events WHERE organization_id=$1 AND action='organization_created'`, orgID).Scan(&auditCount); err != nil || auditCount != 1 {
		t.Fatalf("audit count=%d err=%v", auditCount, err)
	}
	acceptedOrg, err := service.AcceptInvitation(ctx, AcceptInvitationRequest{Token: message.Token, Name: "First Admin", Email: email, Password: "StrongPassword123!"}, "accept-request")
	if err != nil || acceptedOrg != orgID {
		t.Fatalf("accept: org=%s err=%v", acceptedOrg, err)
	}
	active, err := service.Get(ctx, orgID)
	if err != nil || active.Status != "active" || !active.HasAdmin || active.MembersBand != "1-4" {
		t.Fatalf("active org=%#v err=%v", active, err)
	}
	if _, err := service.AcceptInvitation(ctx, AcceptInvitationRequest{Token: message.Token, Name: "First Admin", Email: email, Password: "StrongPassword123!"}, "replay"); !errors.Is(err, ErrInviteInvalid) {
		t.Fatalf("replayed token err=%v", err)
	}
	var retained int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM invitation_outbox WHERE invitation_id=$1`, invitationID).Scan(&retained); err != nil || retained != 0 {
		t.Fatalf("consumed invitation outbox retained=%d err=%v", retained, err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM platform_audit_events WHERE organization_id=$1 AND action='organization_activated'`, orgID).Scan(&auditCount); err != nil || auditCount != 1 {
		t.Fatalf("activation audit count=%d err=%v", auditCount, err)
	}
	var firstAdminID uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT user_id FROM organization_members WHERE organization_id=$1 AND role='admin'`, orgID).Scan(&firstAdminID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM organization_members WHERE organization_id=$1 AND user_id=$2`, orgID, firstAdminID); err == nil {
		t.Fatal("database allowed removal of last active admin")
	}
	if _, err := pool.Exec(ctx, `UPDATE users SET is_active=false WHERE id=$1`, firstAdminID); err == nil {
		t.Fatal("database allowed deactivation of last active admin")
	}
	if _, err := service.ChangeStatus(ctx, actorID, orgID, "suspended", "policy", "suspend-request"); err != nil {
		t.Fatal(err)
	}
	events, _, err := service.AuditEvents(ctx, 1, 100)
	if err != nil {
		t.Fatal(err)
	}
	foundReason := false
	for _, event := range events {
		if event.OrganizationID != nil && *event.OrganizationID == orgID && event.Action == "organization_suspended" {
			foundReason = event.ReasonCode != nil && *event.ReasonCode == "policy"
		}
	}
	if !foundReason {
		t.Fatal("suspension reason missing from platform audit projection")
	}
	if _, err := organizations.NewMembersRepository(pool).LookupRole(ctx, orgID, firstAdminID); err == nil {
		t.Fatal("suspended organization still authorizes membership")
	}
	if _, err := service.ChangeStatus(ctx, actorID, orgID, "active", "operational", "resume-request"); err != nil {
		t.Fatal(err)
	}
	if role, err := organizations.NewMembersRepository(pool).LookupRole(ctx, orgID, firstAdminID); err != nil || role != "admin" {
		t.Fatalf("resumed membership role=%q err=%v", role, err)
	}
	if _, err := pool.Exec(ctx, `UPDATE platform_audit_events SET action='tampered' WHERE organization_id=$1`, orgID); err == nil {
		t.Fatal("platform audit update was permitted")
	}
	if _, err := pool.Exec(ctx, `DELETE FROM platform_audit_events WHERE organization_id=$1`, orgID); err == nil {
		t.Fatal("platform audit delete was permitted")
	}
	_, err = pool.Exec(ctx, `CREATE FUNCTION test_reject_platform_audit() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN IF NEW.request_id='reject-audit-test' THEN RAISE EXCEPTION 'audit storage unavailable'; END IF; RETURN NEW; END $$`)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, `DROP FUNCTION IF EXISTS test_reject_platform_audit()`)
	if _, err := pool.Exec(ctx, `CREATE TRIGGER test_reject_platform_audit_trigger BEFORE INSERT ON platform_audit_events
		FOR EACH ROW EXECUTE FUNCTION test_reject_platform_audit()`); err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, `DROP TRIGGER IF EXISTS test_reject_platform_audit_trigger ON platform_audit_events`)
	failedName := "Audit Reject " + uuid.NewString()
	if _, _, err := service.CreateOrganization(ctx, actorID, CreateOrganizationRequest{Name: failedName, AdminEmail: email}, "audit-fail-"+uuid.NewString(), "reject-audit-test"); err == nil {
		t.Fatal("organization creation committed despite audit failure")
	}
	var failedCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM organizations WHERE name=$1`, failedName).Scan(&failedCount); err != nil || failedCount != 0 {
		t.Fatalf("un-audited organization count=%d err=%v", failedCount, err)
	}
}
