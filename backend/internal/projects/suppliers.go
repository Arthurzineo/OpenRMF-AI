package projects

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/auth"
)

var ErrSupplierLocked = errors.New("supplier or project lifecycle is locked")

type Supplier struct {
	ID              uuid.UUID `json:"id"`
	ProjectID       uuid.UUID `json:"project_id"`
	Name            string    `json:"name"`
	Component       string    `json:"component"`
	Purpose         string    `json:"purpose"`
	DataAccess      string    `json:"data_access"`
	Criticality     string    `json:"criticality"`
	ContingencyPlan string    `json:"contingency_plan"`
	ExitPlan        string    `json:"exit_plan"`
	Status          string    `json:"status"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

type SupplierCreateRequest struct {
	Name            string `json:"name"`
	Component       string `json:"component"`
	Purpose         string `json:"purpose"`
	DataAccess      string `json:"data_access"`
	Criticality     string `json:"criticality"`
	ContingencyPlan string `json:"contingency_plan"`
	ExitPlan        string `json:"exit_plan"`
}

type SupplierUpdateRequest struct {
	Name            *string `json:"name"`
	Component       *string `json:"component"`
	Purpose         *string `json:"purpose"`
	DataAccess      *string `json:"data_access"`
	Criticality     *string `json:"criticality"`
	ContingencyPlan *string `json:"contingency_plan"`
	ExitPlan        *string `json:"exit_plan"`
	Status          *string `json:"status"`
}

type SupplierService struct {
	pool     *pgxpool.Pool
	projects projectRepository
}

func NewSupplierService(pool *pgxpool.Pool, projects projectRepository) *SupplierService {
	return &SupplierService{pool: pool, projects: projects}
}

const supplierColumns = `id, project_id, name, component, purpose, data_access, criticality,
	contingency_plan, exit_plan, status, created_at, updated_at`

func scanSupplier(row pgx.Row) (*Supplier, error) {
	var item Supplier
	err := row.Scan(&item.ID, &item.ProjectID, &item.Name, &item.Component, &item.Purpose,
		&item.DataAccess, &item.Criticality, &item.ContingencyPlan, &item.ExitPlan,
		&item.Status, &item.CreatedAt, &item.UpdatedAt)
	return &item, err
}

func (s *SupplierService) List(ctx context.Context, orgID, projectID uuid.UUID, page, pageSize int, order string) ([]Supplier, int, error) {
	if _, err := s.projects.GetByID(ctx, orgID, projectID); err != nil {
		return nil, 0, err
	}
	var total int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM project_suppliers WHERE organization_id=$1 AND project_id=$2`, orgID, projectID).Scan(&total); err != nil {
		return nil, 0, err
	}
	orderSQL := "DESC"
	if order == "asc" {
		orderSQL = "ASC"
	}
	rows, err := s.pool.Query(ctx, `SELECT `+supplierColumns+` FROM project_suppliers
		WHERE organization_id=$1 AND project_id=$2 ORDER BY created_at `+orderSQL+`, id `+orderSQL+` LIMIT $3 OFFSET $4`,
		orgID, projectID, pageSize, (page-1)*pageSize)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := make([]Supplier, 0)
	for rows.Next() {
		item, err := scanSupplier(rows)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, *item)
	}
	return items, total, rows.Err()
}

func (s *SupplierService) Create(ctx context.Context, orgID, projectID uuid.UUID, req SupplierCreateRequest, role auth.Role, userID uuid.UUID) (*Supplier, []string, error) {
	item := Supplier{ProjectID: projectID, Name: strings.TrimSpace(req.Name), Component: strings.TrimSpace(req.Component),
		Purpose: strings.TrimSpace(req.Purpose), DataAccess: req.DataAccess, Criticality: req.Criticality,
		ContingencyPlan: strings.TrimSpace(req.ContingencyPlan), ExitPlan: strings.TrimSpace(req.ExitPlan), Status: "active"}
	if fields := validateSupplier(&item); len(fields) > 0 {
		return nil, fields, ErrInvalid
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, nil, err
	}
	defer tx.Rollback(ctx)
	if err := authorizeSupplierProject(ctx, tx, orgID, projectID, role, userID); err != nil {
		return nil, nil, err
	}
	item, err = supplierInsert(ctx, tx, orgID, item)
	if err != nil {
		return nil, nil, err
	}
	if err := auditSupplier(ctx, tx, orgID, userID, "created", item.ID, projectID, "", item.Status); err != nil {
		return nil, nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, nil, err
	}
	return &item, nil, nil
}

func (s *SupplierService) Update(ctx context.Context, orgID, projectID, supplierID uuid.UUID, req SupplierUpdateRequest, role auth.Role, userID uuid.UUID) (*Supplier, []string, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, nil, err
	}
	defer tx.Rollback(ctx)
	if err := authorizeSupplierProject(ctx, tx, orgID, projectID, role, userID); err != nil {
		return nil, nil, err
	}
	item, err := scanSupplier(tx.QueryRow(ctx, `SELECT `+supplierColumns+` FROM project_suppliers
		WHERE organization_id=$1 AND project_id=$2 AND id=$3 FOR UPDATE`, orgID, projectID, supplierID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, ErrNotFound
	}
	if err != nil {
		return nil, nil, err
	}
	if item.Status == "ended" {
		return nil, nil, ErrSupplierLocked
	}
	oldStatus := item.Status
	if req.Name != nil {
		item.Name = strings.TrimSpace(*req.Name)
	}
	if req.Component != nil {
		item.Component = strings.TrimSpace(*req.Component)
	}
	if req.Purpose != nil {
		item.Purpose = strings.TrimSpace(*req.Purpose)
	}
	if req.DataAccess != nil {
		item.DataAccess = *req.DataAccess
	}
	if req.Criticality != nil {
		item.Criticality = *req.Criticality
	}
	if req.ContingencyPlan != nil {
		item.ContingencyPlan = strings.TrimSpace(*req.ContingencyPlan)
	}
	if req.ExitPlan != nil {
		item.ExitPlan = strings.TrimSpace(*req.ExitPlan)
	}
	if req.Status != nil {
		item.Status = *req.Status
	}
	if fields := validateSupplier(item); len(fields) > 0 {
		return nil, fields, ErrInvalid
	}
	item, err = scanSupplier(tx.QueryRow(ctx, `UPDATE project_suppliers SET name=$4, component=$5, purpose=$6,
		data_access=$7, criticality=$8, contingency_plan=$9, exit_plan=$10, status=$11, updated_at=now()
		WHERE organization_id=$1 AND project_id=$2 AND id=$3 RETURNING `+supplierColumns,
		orgID, projectID, supplierID, item.Name, item.Component, item.Purpose, item.DataAccess,
		item.Criticality, item.ContingencyPlan, item.ExitPlan, item.Status))
	if err != nil {
		return nil, nil, err
	}
	if err := auditSupplier(ctx, tx, orgID, userID, "updated", item.ID, projectID, oldStatus, item.Status); err != nil {
		return nil, nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, nil, err
	}
	return item, nil, nil
}

func authorizeSupplierProject(ctx context.Context, tx pgx.Tx, orgID, projectID uuid.UUID, role auth.Role, userID uuid.UUID) error {
	var project AIProject
	err := tx.QueryRow(ctx, `SELECT owner_user_id, status FROM ai_projects
		WHERE organization_id=$1 AND id=$2 FOR UPDATE`, orgID, projectID).Scan(&project.OwnerUserID, &project.Status)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if err := authorizeProjectOwnership(&project, role, userID); err != nil {
		return err
	}
	if project.Status == StatusRetired {
		return ErrSupplierLocked
	}
	return nil
}

func supplierInsert(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, item Supplier) (Supplier, error) {
	created, err := scanSupplier(tx.QueryRow(ctx, `INSERT INTO project_suppliers
		(organization_id, project_id, name, component, purpose, data_access, criticality, contingency_plan, exit_plan, status)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) RETURNING `+supplierColumns,
		orgID, item.ProjectID, item.Name, item.Component, item.Purpose, item.DataAccess,
		item.Criticality, item.ContingencyPlan, item.ExitPlan, item.Status))
	if err != nil {
		return Supplier{}, err
	}
	return *created, nil
}

func auditSupplier(ctx context.Context, tx pgx.Tx, orgID, userID uuid.UUID, action string, supplierID, projectID uuid.UUID, oldStatus, newStatus string) error {
	_, err := tx.Exec(ctx, `INSERT INTO audit_logs (organization_id,user_id,action,entity_type,entity_id,old_value,new_value,metadata)
		VALUES ($1,$2,$3,'project_supplier',$4,jsonb_build_object('status',$5::text),jsonb_build_object('status',$6::text),jsonb_build_object('project_id',$7::text))`,
		orgID, userID, action, supplierID, oldStatus, newStatus, projectID.String())
	return err
}

func validateSupplier(item *Supplier) []string {
	fields := make([]string, 0)
	for _, field := range []struct {
		name, value string
		max         int
	}{
		{"name", item.Name, 200}, {"component", item.Component, 200}, {"purpose", item.Purpose, 2000},
	} {
		if n := utf8.RuneCountInString(field.value); n == 0 || n > field.max {
			fields = append(fields, field.name)
		}
	}
	if item.DataAccess != "none" && item.DataAccess != "metadata" && item.DataAccess != "personal" && item.DataAccess != "sensitive" {
		fields = append(fields, "data_access")
	}
	if !Criticality(item.Criticality).Valid() {
		fields = append(fields, "criticality")
	}
	if utf8.RuneCountInString(item.ContingencyPlan) > 4000 || ((item.Criticality == "high" || item.Criticality == "critical") && item.ContingencyPlan == "") {
		fields = append(fields, "contingency_plan")
	}
	if utf8.RuneCountInString(item.ExitPlan) > 4000 || (item.Status == "ended" && item.ExitPlan == "") {
		fields = append(fields, "exit_plan")
	}
	if item.Status != "active" && item.Status != "ended" {
		fields = append(fields, "status")
	}
	return fields
}
