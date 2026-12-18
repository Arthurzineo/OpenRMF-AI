package platform

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/organizations"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/users"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/validate"
)

var ErrInvalidInput = errors.New("invalid platform request")
var ErrConflict = errors.New("platform operation conflict")
var ErrInviteInvalid = errors.New("invitation is invalid or expired")
var ErrUnavailable = errors.New("platform provisioning is unavailable")

type ProfileSeeder interface {
	SeedDefaultsInTx(context.Context, pgx.Tx, uuid.UUID) error
}
type Options struct {
	InviteKey []byte
	Profiles  ProfileSeeder
	Users     *users.Service
	Members   *organizations.MembersRepository
}

type CreateOrganizationRequest struct {
	Name       string `json:"name"`
	AdminEmail string `json:"admin_email"`
}

func normalizeCreateRequest(req CreateOrganizationRequest) (CreateOrganizationRequest, error) {
	req.Name = strings.TrimSpace(req.Name)
	req.AdminEmail = strings.ToLower(strings.TrimSpace(req.AdminEmail))
	if len(req.Name) < 2 || len(req.Name) > 200 || validate.Email(req.AdminEmail) != nil {
		return req, ErrInvalidInput
	}
	return req, nil
}

func (s *Service) CreateOrganization(ctx context.Context, actorID uuid.UUID, req CreateOrganizationRequest, idempotencyKey, requestID string) (OrganizationView, bool, error) {
	if len(s.options.InviteKey) != 32 || s.options.Profiles == nil {
		return OrganizationView{}, false, ErrUnavailable
	}
	req, err := normalizeCreateRequest(req)
	if err != nil || len(idempotencyKey) < 8 || len(idempotencyKey) > 128 {
		return OrganizationView{}, false, ErrInvalidInput
	}
	payloadHash := sha256.Sum256([]byte(req.Name + "\x00" + req.AdminEmail))
	token, tokenHash, err := newInviteToken()
	if err != nil {
		return OrganizationView{}, false, err
	}
	orgID, inviteID := uuid.New(), uuid.New()
	slug := organizationSlug(req.Name, orgID)
	ciphertext, nonce, err := encryptInvite(s.options.InviteKey, inviteID, req.AdminEmail, token)
	if err != nil {
		return OrganizationView{}, false, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return OrganizationView{}, false, err
	}
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, `INSERT INTO organizations (id,name,slug,status) VALUES ($1,$2,$3,'pending_activation')`, orgID, req.Name, slug)
	if err != nil {
		return OrganizationView{}, false, err
	}
	if err := s.options.Profiles.SeedDefaultsInTx(ctx, tx, orgID); err != nil {
		return OrganizationView{}, false, err
	}
	_, err = tx.Exec(ctx, `INSERT INTO organization_invitations (id,organization_id,email,token_hash,expires_at)
		VALUES ($1,$2,$3,$4,now()+interval '48 hours')`, inviteID, orgID, req.AdminEmail, tokenHash[:])
	if err != nil {
		return OrganizationView{}, false, err
	}
	_, err = tx.Exec(ctx, `INSERT INTO invitation_outbox (invitation_id,ciphertext,nonce) VALUES ($1,$2,$3)`, inviteID, ciphertext, nonce)
	if err != nil {
		return OrganizationView{}, false, err
	}
	_, err = tx.Exec(ctx, `INSERT INTO platform_create_requests (actor_user_id,idempotency_key,payload_hash,organization_id)
		VALUES ($1,$2,$3,$4)`, actorID, idempotencyKey, payloadHash[:], orgID)
	if isUniqueViolation(err) {
		_ = tx.Rollback(ctx)
		var existingID uuid.UUID
		var existingHash []byte
		lookupErr := s.pool.QueryRow(ctx, `SELECT organization_id,payload_hash FROM platform_create_requests
			WHERE actor_user_id=$1 AND idempotency_key=$2`, actorID, idempotencyKey).Scan(&existingID, &existingHash)
		if lookupErr != nil {
			return OrganizationView{}, false, lookupErr
		}
		if subtle.ConstantTimeCompare(existingHash, payloadHash[:]) != 1 {
			return OrganizationView{}, false, ErrConflict
		}
		item, getErr := s.Get(ctx, existingID)
		return item, true, getErr
	}
	if err != nil {
		return OrganizationView{}, false, err
	}
	if err := writePlatformAudit(ctx, tx, actorID, &orgID, "organization_created", "organization", orgID, requestID, []string{"name", "slug", "status"}); err != nil {
		return OrganizationView{}, false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return OrganizationView{}, false, err
	}
	item, err := s.Get(ctx, orgID)
	return item, false, err
}

func organizationSlug(name string, id uuid.UUID) string {
	var b strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(name) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			if b.Len() < 50 {
				b.WriteRune(r)
			}
			lastDash = false
		} else if b.Len() > 0 && !lastDash && b.Len() < 50 {
			b.WriteByte('-')
			lastDash = true
		}
	}
	base := strings.Trim(b.String(), "-")
	if base == "" {
		base = "org"
	}
	return base + "-" + strings.ReplaceAll(id.String(), "-", "")
}

func newInviteToken() (string, [32]byte, error) {
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", [32]byte{}, err
	}
	token := base64.RawURLEncoding.EncodeToString(raw[:])
	return token, sha256.Sum256([]byte(token)), nil
}

type inviteMessage struct {
	Email string `json:"email"`
	Token string `json:"token"`
}

func encryptInvite(key []byte, invitationID uuid.UUID, email, token string) ([]byte, []byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, nil, err
	}
	plaintext, err := json.Marshal(inviteMessage{Email: email, Token: token})
	if err != nil {
		return nil, nil, err
	}
	return gcm.Seal(nil, nonce, plaintext, invitationID[:]), nonce, nil
}

func decryptInvite(key []byte, invitationID uuid.UUID, nonce, ciphertext []byte) (inviteMessage, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return inviteMessage{}, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return inviteMessage{}, err
	}
	plaintext, err := gcm.Open(nil, nonce, ciphertext, invitationID[:])
	if err != nil {
		return inviteMessage{}, err
	}
	var message inviteMessage
	if err := json.Unmarshal(plaintext, &message); err != nil {
		return inviteMessage{}, err
	}
	return message, nil
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func writePlatformAudit(ctx context.Context, tx pgx.Tx, actorID uuid.UUID, orgID *uuid.UUID, action, entityType string, entityID uuid.UUID, requestID string, changedFields []string) error {
	_, err := tx.Exec(ctx, `INSERT INTO platform_audit_events
		(actor_user_id,organization_id,action,entity_type,entity_id,request_id,changed_fields)
		VALUES ($1,$2,$3,$4,$5,$6,$7)`, actorID, orgID, action, entityType, entityID, requestID, changedFields)
	return err
}

type AcceptInvitationRequest struct {
	Token    string `json:"token"`
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (s *Service) AcceptInvitation(ctx context.Context, req AcceptInvitationRequest, requestID string) (uuid.UUID, error) {
	if s.options.Users == nil || s.options.Members == nil {
		return uuid.Nil, ErrUnavailable
	}
	req.Token = strings.TrimSpace(req.Token)
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	if len(req.Token) < 30 || validate.Email(req.Email) != nil {
		return uuid.Nil, ErrInviteInvalid
	}
	hash := sha256.Sum256([]byte(req.Token))
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	defer tx.Rollback(ctx)
	var inviteID, orgID uuid.UUID
	var expectedEmail string
	var expires time.Time
	var consumed, revoked *time.Time
	err = tx.QueryRow(ctx, `SELECT id,organization_id,email,expires_at,consumed_at,revoked_at
		FROM organization_invitations WHERE token_hash=$1 FOR UPDATE`, hash[:]).Scan(&inviteID, &orgID, &expectedEmail, &expires, &consumed, &revoked)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, ErrInviteInvalid
	}
	if err != nil {
		return uuid.Nil, err
	}
	if consumed != nil || revoked != nil || !expires.After(time.Now()) || expectedEmail != req.Email {
		return uuid.Nil, ErrInviteInvalid
	}
	var status string
	if err := tx.QueryRow(ctx, `SELECT status FROM organizations WHERE id=$1 FOR UPDATE`, orgID).Scan(&status); err != nil {
		return uuid.Nil, err
	}
	if status != "pending_activation" {
		return uuid.Nil, ErrConflict
	}
	var userID uuid.UUID
	existing, err := s.options.Users.GetByEmail(ctx, req.Email)
	if err != nil && !errors.Is(err, users.ErrNotFound) {
		return uuid.Nil, err
	}
	if existing != nil {
		authenticated, authErr := s.options.Users.Authenticate(ctx, req.Email, req.Password)
		if authErr != nil {
			return uuid.Nil, ErrInviteInvalid
		}
		userID = authenticated.ID
	} else {
		created, createErr := s.options.Users.RegisterInTx(ctx, tx, req.Name, req.Email, req.Password)
		if createErr != nil {
			return uuid.Nil, ErrInvalidInput
		}
		userID = created.ID
	}
	if err := s.options.Members.AddMemberInTx(ctx, tx, orgID, userID, "admin"); err != nil {
		return uuid.Nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE organization_invitations SET consumed_at=now() WHERE id=$1`, inviteID); err != nil {
		return uuid.Nil, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM invitation_outbox WHERE invitation_id=$1`, inviteID); err != nil {
		return uuid.Nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE organizations SET status='active',activated_at=now(),updated_at=now() WHERE id=$1`, orgID); err != nil {
		return uuid.Nil, err
	}
	if err := writePlatformAudit(ctx, tx, userID, &orgID, "organization_activated", "organization", orgID, requestID, []string{"status"}); err != nil {
		return uuid.Nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return uuid.Nil, err
	}
	return orgID, nil
}

func (s *Service) ChangeStatus(ctx context.Context, actorID, orgID uuid.UUID, target, reasonCode, requestID string) (OrganizationView, error) {
	if target != "suspended" && target != "active" {
		return OrganizationView{}, ErrInvalidInput
	}
	if reasonCode != "request" && reasonCode != "policy" && reasonCode != "operational" {
		return OrganizationView{}, ErrInvalidInput
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return OrganizationView{}, err
	}
	defer tx.Rollback(ctx)
	var current string
	if err := tx.QueryRow(ctx, `SELECT status FROM organizations WHERE id=$1 FOR UPDATE`, orgID).Scan(&current); errors.Is(err, pgx.ErrNoRows) {
		return OrganizationView{}, ErrNotFound
	} else if err != nil {
		return OrganizationView{}, err
	}
	if current == target || current == "pending_activation" {
		return OrganizationView{}, ErrConflict
	}
	if _, err := tx.Exec(ctx, `UPDATE organizations SET status=$2,updated_at=now() WHERE id=$1`, orgID, target); err != nil {
		return OrganizationView{}, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO platform_audit_events
		(actor_user_id,organization_id,action,entity_type,entity_id,request_id,changed_fields,metadata)
		VALUES ($1,$2,$3,'organization',$2,$4,ARRAY['status'],jsonb_build_object('reason_code',$5::text))`,
		actorID, orgID, "organization_"+target, requestID, reasonCode); err != nil {
		return OrganizationView{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return OrganizationView{}, err
	}
	return s.Get(ctx, orgID)
}

func (s *Service) ResendInvitation(ctx context.Context, actorID, orgID uuid.UUID, requestID string) error {
	if len(s.options.InviteKey) != 32 {
		return ErrUnavailable
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var status string
	if err := tx.QueryRow(ctx, `SELECT status FROM organizations WHERE id=$1 FOR UPDATE`, orgID).Scan(&status); errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	} else if err != nil {
		return err
	}
	if status != "pending_activation" {
		return ErrConflict
	}
	var email string
	var created time.Time
	var oldID uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT id,email,created_at FROM organization_invitations WHERE organization_id=$1 AND consumed_at IS NULL AND revoked_at IS NULL FOR UPDATE`, orgID).Scan(&oldID, &email, &created); err != nil {
		return err
	}
	if time.Since(created) < 5*time.Minute {
		return ErrConflict
	}
	if _, err := tx.Exec(ctx, `UPDATE organization_invitations SET revoked_at=now() WHERE id=$1`, oldID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM invitation_outbox WHERE invitation_id=$1`, oldID); err != nil {
		return err
	}
	token, hash, err := newInviteToken()
	if err != nil {
		return err
	}
	id := uuid.New()
	ciphertext, nonce, err := encryptInvite(s.options.InviteKey, id, email, token)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO organization_invitations (id,organization_id,email,token_hash,expires_at) VALUES ($1,$2,$3,$4,now()+interval '48 hours')`, id, orgID, email, hash[:]); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO invitation_outbox (invitation_id,ciphertext,nonce) VALUES ($1,$2,$3)`, id, ciphertext, nonce); err != nil {
		return err
	}
	if err := writePlatformAudit(ctx, tx, actorID, &orgID, "invitation_resent", "organization_invitation", id, requestID, []string{"token_hash"}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
