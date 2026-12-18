package auth

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Claim one current recipient at a time. Re-evaluate role, verification and
// resolution on retry. SMTP delivery is at least once, not exactly once.
const claimNotice = `WITH active AS (
 SELECT e.*, CASE WHEN e.due_at<=now() THEN 'overdue'
 WHEN e.kind='incident' OR e.kind='submit' THEN 'open' ELSE 'due' END AS stage
 FROM project_reviews e JOIN ai_projects p ON p.id=e.project_id AND p.organization_id=e.organization_id
 WHERE p.status<>'retired' AND (
 (e.kind='incident' AND NOT EXISTS (SELECT FROM project_reviews r WHERE r.organization_id=e.organization_id AND r.project_id=e.project_id AND r.kind='resolve' AND r.details->>'reference'=e.id::text))
 OR (e.kind IN ('submit','approve') AND (e.kind='submit' OR e.due_at<=now()+interval '7 days')
 AND NOT EXISTS (SELECT FROM project_reviews r WHERE r.organization_id=e.organization_id AND r.project_id=e.project_id AND r.seq>e.seq AND r.kind IN ('submit','approve','reject','suspend'))))
), candidate AS (
 SELECT a.id,a.project_id,u.id recipient,u.email,a.stage,current_date notice_day
 FROM active a JOIN organization_members m ON m.organization_id=a.organization_id
 JOIN users u ON u.id=m.user_id AND u.is_active AND u.email_verified_at IS NOT NULL
 LEFT JOIN review_notices n ON n.event_id=a.id AND n.user_id=u.id AND n.notice_day=current_date AND n.stage=a.stage
 WHERE m.role IN ('ai_governance_manager','admin') AND n.sent_at IS NULL AND (n.retry_at IS NULL OR n.retry_at<=now())
 ORDER BY a.due_at,a.seq,u.id LIMIT 1
), claimed AS (
 INSERT INTO review_notices(event_id,user_id,notice_day,stage,retry_at)
 SELECT id,recipient,notice_day,stage,now()+interval '15 minutes' FROM candidate
 ON CONFLICT(event_id,user_id,notice_day,stage) DO UPDATE SET retry_at=excluded.retry_at
 WHERE review_notices.sent_at IS NULL AND review_notices.retry_at<=now()
 RETURNING *
) SELECT c.id,c.recipient,c.email,c.stage,c.project_id,c.notice_day FROM candidate c JOIN claimed n ON n.event_id=c.id`

func (s *Service) deliverNotice(ctx context.Context) (bool, error) {
	var event, user, project uuid.UUID
	var to, stage string
	var day time.Time
	err := s.pool.QueryRow(ctx, claimNotice).Scan(&event, &user, &to, &stage, &project, &day)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err = s.reviewMailer(ctx, to, stage, project.String()); err != nil {
		return true, err
	}
	_, err = s.pool.Exec(ctx, "UPDATE review_notices SET sent_at=now() WHERE event_id=$1 AND user_id=$2 AND stage=$3 AND notice_day=$4", event, user, stage, day)
	return true, err
}
func (s *Service) RunNotices(ctx context.Context, logger *slog.Logger) {
	if s.reviewMailer == nil {
		logger.Error("operational notices require SMTP configuration")
		return
	}
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	for {
		for i := 0; i < 50 && ctx.Err() == nil; i++ {
			found, err := s.deliverNotice(ctx)
			if err != nil {
				logger.Warn("operational notice failed; retry scheduled")
			}
			if !found {
				break
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
