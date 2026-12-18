package platform

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrNotFound = errors.New("platform organization not found")

type Service struct {
	pool    *pgxpool.Pool
	options Options
}

func NewService(pool *pgxpool.Pool, options ...Options) *Service {
	s := &Service{pool: pool}
	if len(options) > 0 {
		s.options = options[0]
	}
	return s
}

type Action string

const (
	ActionRead    Action = "platform.organizations.read"
	ActionCreate  Action = "platform.organizations.create"
	ActionManage  Action = "platform.organizations.manage"
	ActionMetrics Action = "platform.metrics.read"
	ActionAudit   Action = "platform.audit.read"
)

func roleAllows(role string, action Action) bool {
	known := action == ActionRead || action == ActionCreate || action == ActionManage || action == ActionMetrics || action == ActionAudit
	if !known {
		return false
	}
	switch role {
	case "owner":
		return true
	case "operator":
		return action != ActionAudit
	case "auditor":
		return action == ActionRead || action == ActionMetrics || action == ActionAudit
	default:
		return false
	}
}

func (s *Service) Authorize(ctx context.Context, userID uuid.UUID, action Action) (string, bool, error) {
	var role string
	err := s.pool.QueryRow(ctx, `SELECT p.role FROM platform_operators p JOIN users u ON u.id=p.user_id
		WHERE p.user_id=$1 AND p.is_active AND u.is_active`, userID).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return role, roleAllows(role, action), nil
}

type OrganizationView struct {
	ID           uuid.UUID  `json:"id"`
	Name         string     `json:"name"`
	Slug         string     `json:"slug"`
	Status       string     `json:"status"`
	CreatedAt    time.Time  `json:"created_at"`
	ActivatedAt  *time.Time `json:"activated_at"`
	MembersBand  string     `json:"members_band"`
	ProjectsBand string     `json:"projects_band"`
	HasAdmin     bool       `json:"has_admin"`
	AsOf         time.Time  `json:"as_of"`
}

const organizationProjection = `SELECT o.id, o.name, coalesce(o.slug,''), o.status, o.created_at, o.activated_at,
  (SELECT count(*) FROM organization_members m WHERE m.organization_id=o.id),
  (SELECT count(*) FROM ai_projects p WHERE p.organization_id=o.id),
  EXISTS(SELECT 1 FROM organization_members m JOIN users u ON u.id=m.user_id
    WHERE m.organization_id=o.id AND m.role='admin' AND u.is_active)
  FROM organizations o`

func scanOrganization(row pgx.Row) (OrganizationView, error) {
	var item OrganizationView
	var members, projects int
	err := row.Scan(&item.ID, &item.Name, &item.Slug, &item.Status, &item.CreatedAt,
		&item.ActivatedAt, &members, &projects, &item.HasAdmin)
	item.MembersBand = countBand(members)
	item.ProjectsBand = countBand(projects)
	item.AsOf = time.Now().UTC()
	return item, err
}

func (s *Service) List(ctx context.Context, page, pageSize int) ([]OrganizationView, int, error) {
	var total int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM organizations`).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.pool.Query(ctx, organizationProjection+` ORDER BY o.created_at DESC, o.id DESC LIMIT $1 OFFSET $2`, pageSize, (page-1)*pageSize)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := make([]OrganizationView, 0)
	for rows.Next() {
		item, err := scanOrganization(rows)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, item)
	}
	return items, total, rows.Err()
}

func (s *Service) Get(ctx context.Context, orgID uuid.UUID) (OrganizationView, error) {
	item, err := scanOrganization(s.pool.QueryRow(ctx, organizationProjection+` WHERE o.id=$1`, orgID))
	if errors.Is(err, pgx.ErrNoRows) {
		return OrganizationView{}, ErrNotFound
	}
	return item, err
}

type Summary struct {
	Organizations   int       `json:"organizations"`
	Active          int       `json:"active"`
	Pending         int       `json:"pending"`
	Suspended       int       `json:"suspended"`
	DeliveryPending int       `json:"delivery_pending"`
	DeliveryFailed  int       `json:"delivery_failed"`
	AsOf            time.Time `json:"as_of"`
}

func (s *Service) Summary(ctx context.Context) (Summary, error) {
	var item Summary
	err := s.pool.QueryRow(ctx, `WITH organizations_summary AS (
		SELECT count(*) total,count(*) FILTER (WHERE status='active') active,
		count(*) FILTER (WHERE status='pending_activation') pending,
		count(*) FILTER (WHERE status='suspended') suspended FROM organizations
	), delivery_summary AS (
		SELECT count(*) FILTER (WHERE b.status='pending') pending,
		count(*) FILTER (WHERE b.status='failed') failed FROM invitation_outbox b
		JOIN organization_invitations i ON i.id=b.invitation_id
		WHERE i.consumed_at IS NULL AND i.revoked_at IS NULL AND i.expires_at>now()
	)
	SELECT o.total,o.active,o.pending,o.suspended,d.pending,d.failed
	FROM organizations_summary o CROSS JOIN delivery_summary d`).
		Scan(&item.Organizations, &item.Active, &item.Pending, &item.Suspended, &item.DeliveryPending, &item.DeliveryFailed)
	item.AsOf = time.Now().UTC()
	return item, err
}

type AuditEvent struct {
	ID             uuid.UUID  `json:"id"`
	ActorUserID    *uuid.UUID `json:"actor_user_id"`
	OrganizationID *uuid.UUID `json:"organization_id"`
	Action         string     `json:"action"`
	EntityType     string     `json:"entity_type"`
	EntityID       *uuid.UUID `json:"entity_id"`
	RequestID      *string    `json:"request_id"`
	ChangedFields  []string   `json:"changed_fields"`
	ReasonCode     *string    `json:"reason_code,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
}

func (s *Service) AuditEvents(ctx context.Context, page, pageSize int) ([]AuditEvent, int, error) {
	var total int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM platform_audit_events`).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.pool.Query(ctx, `SELECT id,actor_user_id,organization_id,action,entity_type,entity_id,request_id,changed_fields,metadata->>'reason_code',created_at
		FROM platform_audit_events ORDER BY created_at DESC,id DESC LIMIT $1 OFFSET $2`, pageSize, (page-1)*pageSize)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := make([]AuditEvent, 0)
	for rows.Next() {
		var item AuditEvent
		if err := rows.Scan(&item.ID, &item.ActorUserID, &item.OrganizationID, &item.Action, &item.EntityType, &item.EntityID, &item.RequestID, &item.ChangedFields, &item.ReasonCode, &item.CreatedAt); err != nil {
			return nil, 0, err
		}
		items = append(items, item)
	}
	return items, total, rows.Err()
}
