package platform

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// InvitationSender must reject cleartext transport in non-test deployments.
type InvitationSender interface {
	SendInvitation(context.Context, string, string) error
}

type Dispatcher struct {
	Pool    *pgxpool.Pool
	Key     []byte
	BaseURL string
	Sender  InvitationSender
}

func (d *Dispatcher) DispatchOne(ctx context.Context) (bool, error) {
	if err := d.Validate(); err != nil {
		return false, err
	}
	tx, err := d.Pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	var outboxID, invitationID uuid.UUID
	var ciphertext, nonce []byte
	err = tx.QueryRow(ctx, `SELECT b.id,b.invitation_id,b.ciphertext,b.nonce
		FROM invitation_outbox b JOIN organization_invitations i ON i.id=b.invitation_id
		WHERE b.status IN ('pending','failed') AND b.next_attempt_at<=now()
		AND i.consumed_at IS NULL AND i.revoked_at IS NULL AND i.expires_at>now()
		ORDER BY b.created_at,b.id FOR UPDATE OF b SKIP LOCKED LIMIT 1`).
		Scan(&outboxID, &invitationID, &ciphertext, &nonce)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	msg, err := decryptInvite(d.Key, invitationID, nonce, ciphertext)
	if err != nil {
		if updateErr := markInvitationDeliveryFailed(ctx, tx, outboxID); updateErr != nil {
			return true, updateErr
		}
		if commitErr := tx.Commit(ctx); commitErr != nil {
			return true, commitErr
		}
		return true, fmt.Errorf("invitation payload could not be decrypted: %w", err)
	}
	// A fragment is never sent in HTTP requests or Referer headers.
	link := strings.TrimRight(d.BaseURL, "/") + "/invitations/accept#token=" + url.QueryEscape(msg.Token)
	sendCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if err := d.Sender.SendInvitation(sendCtx, msg.Email, link); err != nil {
		if updateErr := markInvitationDeliveryFailed(ctx, tx, outboxID); updateErr != nil {
			return true, updateErr
		}
		if commitErr := tx.Commit(ctx); commitErr != nil {
			return true, commitErr
		}
		return true, fmt.Errorf("invitation delivery failed: %w", err)
	}
	_, err = tx.Exec(ctx, `UPDATE invitation_outbox SET status='sent',attempts=attempts+1,sent_at=now(),
		ciphertext=NULL,nonce=NULL WHERE id=$1`, outboxID)
	if err != nil {
		return true, err
	}
	return true, tx.Commit(ctx)
}

func markInvitationDeliveryFailed(ctx context.Context, tx pgx.Tx, outboxID uuid.UUID) error {
	_, err := tx.Exec(ctx, `UPDATE invitation_outbox SET status='failed',attempts=attempts+1,
		next_attempt_at=now()+least(interval '1 hour',interval '1 minute' * power(2,least(attempts,6))) WHERE id=$1`, outboxID)
	return err
}

func (d *Dispatcher) Validate() error {
	if d.Pool == nil || d.Sender == nil || len(d.Key) != 32 {
		return ErrUnavailable
	}
	base, err := url.Parse(d.BaseURL)
	if err != nil || base.Scheme != "https" || base.Host == "" || base.User != nil || base.RawQuery != "" || base.Fragment != "" {
		return ErrInvalidInput
	}
	return nil
}
