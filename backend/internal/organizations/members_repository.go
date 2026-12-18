package organizations

import (
	"context"
	"errors"

	chimiddleware "github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type MembersRepository struct {
	pool *pgxpool.Pool
}

type Member struct {
	UserID uuid.UUID `json:"user_id"`
	Name   string    `json:"name"`
	Email  string    `json:"email"`
	Role   string    `json:"role"`
}

const uniqueViolationCode = "23505"

func NewMembersRepository(pool *pgxpool.Pool) *MembersRepository {
	return &MembersRepository{pool: pool}
}

func (r *MembersRepository) AddMemberInTx(ctx context.Context, tx pgx.Tx, organizationID, userID uuid.UUID, role string) error {
	const query = `
		INSERT INTO organization_members (organization_id, user_id, role)
		VALUES ($1, $2, $3)`

	_, err := tx.Exec(ctx, query, organizationID, userID, role)
	if err != nil {
		return translateMemberRepositoryError(err)
	}
	return recordMemberMutationTx(ctx, tx, organizationID, userID, "member_created", "", role)
}

func (r *MembersRepository) AddMember(ctx context.Context, organizationID, userID uuid.UUID, role string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	if err := r.AddMemberInTx(ctx, tx, organizationID, userID, role); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *MembersRepository) LookupRole(ctx context.Context, orgID, userID uuid.UUID) (string, error) {
	const query = `
		SELECT m.role
		FROM organization_members m
		JOIN organizations o ON o.id = m.organization_id
		JOIN users u ON u.id = m.user_id
		WHERE m.organization_id = $1 AND m.user_id = $2 AND o.status = 'active' AND u.is_active`

	var role string
	if err := r.pool.QueryRow(ctx, query, orgID, userID).Scan(&role); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrNotFound
		}
		return "", err
	}
	return role, nil
}

func (r *MembersRepository) ListMembers(ctx context.Context, orgID uuid.UUID) ([]Member, error) {
	const query = `
		SELECT u.id, u.name, u.email, m.role
		FROM organization_members m
		INNER JOIN users u ON u.id = m.user_id
		WHERE m.organization_id = $1
		ORDER BY u.name, u.email`

	rows, err := r.pool.Query(ctx, query, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	members := []Member{}
	for rows.Next() {
		var member Member
		if err := rows.Scan(&member.UserID, &member.Name, &member.Email, &member.Role); err != nil {
			return nil, err
		}
		members = append(members, member)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return members, nil
}

func (r *MembersRepository) GetMember(ctx context.Context, orgID, userID uuid.UUID) (*Member, error) {
	const query = `
		SELECT u.id, u.name, u.email, m.role
		FROM organization_members m
		INNER JOIN users u ON u.id = m.user_id
		WHERE m.organization_id = $1 AND m.user_id = $2`

	var member Member
	if err := r.pool.QueryRow(ctx, query, orgID, userID).Scan(&member.UserID, &member.Name, &member.Email, &member.Role); err != nil {
		return nil, translateMemberRepositoryError(err)
	}
	return &member, nil
}

func (r *MembersRepository) RemoveMemberChecked(ctx context.Context, orgID, userID uuid.UUID) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))

	admins, err := lockAdminIDs(ctx, tx, orgID)
	if err != nil {
		return err
	}
	role, err := memberRoleInTx(ctx, tx, orgID, userID)
	if err != nil {
		return translateMemberRepositoryError(err)
	}
	if role == roleAdmin && len(admins) <= 1 {
		return ErrLastAdmin
	}

	const query = `
		DELETE FROM organization_members
		WHERE organization_id = $1 AND user_id = $2`
	tag, err := tx.Exec(ctx, query, orgID, userID)
	if err != nil {
		return translateMemberRepositoryError(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if err := recordMemberMutationTx(ctx, tx, orgID, userID, "member_deleted", role, ""); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return nil
}

func (r *MembersRepository) UpdateRoleChecked(ctx context.Context, orgID, userID uuid.UUID, role string) (*Member, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))

	admins, err := lockAdminIDs(ctx, tx, orgID)
	if err != nil {
		return nil, err
	}
	currentRole, err := memberRoleInTx(ctx, tx, orgID, userID)
	if err != nil {
		return nil, translateMemberRepositoryError(err)
	}
	if currentRole == roleAdmin && role != roleAdmin && len(admins) <= 1 {
		return nil, ErrLastAdmin
	}
	if currentRole == role {
		// A repeated request is read-only: do not touch updated_at without an
		// accompanying audit event.
		return getMemberInTx(ctx, tx, orgID, userID)
	}

	const updateQuery = `
		UPDATE organization_members
		SET role = $3, updated_at = now()
		WHERE organization_id = $1 AND user_id = $2`
	if _, err := tx.Exec(ctx, updateQuery, orgID, userID, role); err != nil {
		return nil, translateMemberRepositoryError(err)
	}
	member, err := getMemberInTx(ctx, tx, orgID, userID)
	if err != nil {
		return nil, translateMemberRepositoryError(err)
	}
	if err := recordMemberMutationTx(ctx, tx, orgID, userID, "member_role_changed", currentRole, role); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return member, nil
}

// Audit contains only the role transition, never member PII or credentials.
// The insert shares the business transaction; failure rolls back the mutation.
func recordMemberMutationTx(ctx context.Context, tx pgx.Tx, orgID, targetID uuid.UUID, action, oldRole, newRole string) error {
	var actor *uuid.UUID
	if id, ok := ActorIDFrom(ctx); ok && id != uuid.Nil {
		actor = &id
	}
	_, err := tx.Exec(ctx, `INSERT INTO audit_logs
		(organization_id,user_id,action,entity_type,entity_id,old_value,new_value,metadata)
		VALUES ($1,$2,$3,'organization_member',$4,
			CASE WHEN $5::text='' THEN NULL ELSE jsonb_build_object('role',$5::text) END,
			CASE WHEN $6::text='' THEN NULL ELSE jsonb_build_object('role',$6::text) END,
			jsonb_build_object('request_id',NULLIF($7::text,'')))`,
		orgID, actor, action, targetID, oldRole, newRole, chimiddleware.GetReqID(ctx))
	return err
}

func lockAdminIDs(ctx context.Context, tx pgx.Tx, orgID uuid.UUID) ([]uuid.UUID, error) {
	const query = `
		SELECT user_id
		FROM organization_members
		WHERE organization_id = $1 AND role = 'admin'
		ORDER BY user_id
		FOR UPDATE`
	rows, err := tx.Query(ctx, query, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	admins := make([]uuid.UUID, 0)
	for rows.Next() {
		var adminID uuid.UUID
		if err := rows.Scan(&adminID); err != nil {
			return nil, err
		}
		admins = append(admins, adminID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return admins, nil
}

func memberRoleInTx(ctx context.Context, tx pgx.Tx, orgID, userID uuid.UUID) (string, error) {
	const query = `
		SELECT role
		FROM organization_members
		WHERE organization_id = $1 AND user_id = $2
		FOR UPDATE`
	var role string
	if err := tx.QueryRow(ctx, query, orgID, userID).Scan(&role); err != nil {
		return "", err
	}
	return role, nil
}

func getMemberInTx(ctx context.Context, tx pgx.Tx, orgID, userID uuid.UUID) (*Member, error) {
	const query = `
		SELECT u.id, u.name, u.email, m.role
		FROM organization_members m
		INNER JOIN users u ON u.id = m.user_id
		WHERE m.organization_id = $1 AND m.user_id = $2`
	var member Member
	if err := tx.QueryRow(ctx, query, orgID, userID).Scan(&member.UserID, &member.Name, &member.Email, &member.Role); err != nil {
		return nil, err
	}
	return &member, nil
}

func (r *MembersRepository) CountAdmins(ctx context.Context, orgID uuid.UUID) (int, error) {
	const query = `
		SELECT COUNT(*)
		FROM organization_members
		WHERE organization_id = $1 AND role = 'admin'`

	var count int
	if err := r.pool.QueryRow(ctx, query, orgID).Scan(&count); err != nil {
		return 0, err
	}
	return count, nil
}

func translateMemberRepositoryError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolationCode {
		return ErrMemberExists
	}

	return err
}
