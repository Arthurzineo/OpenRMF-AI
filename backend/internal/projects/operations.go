package projects

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/auth"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/middleware"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/server"
)

//go:embed review.sql
var reviewSQL string

type reviewInput struct {
	Kind       string   `json:"kind"`
	Note       string   `json:"note"`
	Version    string   `json:"version,omitempty"`
	Dimension  string   `json:"dimension,omitempty"`
	Metric     string   `json:"metric,omitempty"`
	Comparator string   `json:"comparator,omitempty"`
	Target     *float64 `json:"target,omitempty"`
	Result     *float64 `json:"result,omitempty"`
	Reference  string   `json:"reference,omitempty"`
	Severity   string   `json:"severity,omitempty"`
	Days       int      `json:"days,omitempty"`
	Exception  bool     `json:"exception,omitempty"`
}
type reviewEvent struct {
	ID           string      `json:"id"`
	Kind         string      `json:"kind"`
	Actor        uuid.UUID   `json:"actor"`
	Current      bool        `json:"current"`
	Investigated bool        `json:"investigated"`
	Overdue      bool        `json:"overdue"`
	Details      reviewInput `json:"details"`
	DueAt        *time.Time  `json:"due_at"`
}
type reviewState struct {
	Controlled  bool            `json:"controlled"`
	Threshold   int             `json:"threshold"`
	Status      string          `json:"status"`
	Owner       *uuid.UUID      `json:"owner"`
	Fingerprint string          `json:"fingerprint"`
	MapReady    bool            `json:"map_ready"`
	ProofReady  bool            `json:"proof_ready"`
	Measured    bool            `json:"measured"`
	Above       bool            `json:"above"`
	Risks       json.RawMessage `json:"risks"`
	Incidents   []reviewEvent   `json:"incidents"`
	Tests       []reviewEvent   `json:"tests"`
	Decision    *reviewEvent    `json:"decision"`
	History     json.RawMessage `json:"history"`
	Blockers    []string        `json:"blockers"`
}

var dimensions = []string{"bias", "robustness", "privacy", "security", "performance"}

func (in reviewInput) passed() bool {
	if in.Target == nil || in.Result == nil {
		return false
	}
	return (in.Comparator == "min" && *in.Result >= *in.Target) || (in.Comparator == "max" && *in.Result <= *in.Target)
}

func (s reviewState) blockers(version string) []string {
	b := []string{}
	if s.Threshold == 0 {
		b = append(b, "Activate a positive risk appetite limit.")
	}
	if !s.MapReady {
		b = append(b, "Complete or approve the active MAP assessment.")
	}
	if !s.Measured {
		b = append(b, "Measure residual risk for every linked risk.")
	}
	if !s.ProofReady {
		b = append(b, "Attach independently approved, valid project evidence.")
	}
	if len(s.Incidents) > 0 {
		b = append(b, "Investigate and resolve all incidents.")
	}
	if s.Status == "retired" {
		b = append(b, "Retired projects cannot be released.")
	}
	if version == "" && len(s.Tests) > 0 {
		version = s.Tests[0].Details.Version
	}
	for _, d := range dimensions {
		if !slices.ContainsFunc(s.Tests, func(t reviewEvent) bool {
			return t.Details.Dimension == d && t.Details.Version == version && t.Details.passed()
		}) {
			b = append(b, "Record a passing "+d+" evaluation for the same model version.")
		}
	}
	return b
}

func (s reviewState) validate(in *reviewInput, actor uuid.UUID, role auth.Role) string {
	if len(strings.TrimSpace(in.Note)) < 5 || len(in.Note) > 3000 || len(in.Version) > 120 || len(in.Metric) > 240 {
		return "Provide a rationale (5–3000 bytes) and concise version and metric."
	}
	in.Version = strings.TrimSpace(in.Version)
	if s.Status == "retired" {
		return "This project is retired."
	}
	switch in.Kind {
	case "test":
		if !slices.Contains(dimensions, in.Dimension) || in.Version == "" || strings.TrimSpace(in.Metric) == "" || in.Result == nil || in.Target == nil || (in.Comparator != "min" && in.Comparator != "max") {
			return "Provide version, dimension, metric, target, comparator and result."
		}
	case "submit":
		if in.Version == "" || in.Days < 1 || in.Days > 365 {
			return "Specify a model version and a review period of 1–365 days."
		}
		if len(s.blockers(in.Version)) > 0 {
			return "Complete the readiness checks for this model version."
		}
		if s.Above && !in.Exception {
			return "Explicit residual risk exception required."
		}
	case "approve", "reject":
		d := s.Decision
		if !auth.CanDo(role, auth.ActionGovernanceEdit) {
			return "Governance reviewer required."
		}
		if d == nil || d.Kind != "submit" || d.ID != in.Reference {
			return "Select the latest pending request."
		}
		if d.Actor == actor || s.Owner != nil && *s.Owner == actor {
			return "The requester and project owner cannot decide."
		}
		if in.Kind == "approve" {
			if !d.Current || len(s.blockers(d.Details.Version)) != 0 {
				return "Request expired or context changed. Submit again."
			}
			if s.Above && (!in.Exception || !d.Details.Exception) {
				return "Explicit residual risk exception required."
			}
			if slices.ContainsFunc(s.Tests, func(t reviewEvent) bool { return t.Actor == actor }) {
				return "An independent reviewer must decide."
			}
		}
		in.Version = d.Details.Version
	case "incident":
		if !slices.Contains([]string{"low", "medium", "high", "critical"}, in.Severity) {
			return "Incident severity required."
		}
	case "investigate", "resolve":
		i := slices.IndexFunc(s.Incidents, func(e reviewEvent) bool { return e.ID == in.Reference })
		if i < 0 {
			return "Select an open incident."
		}
		if in.Kind == "resolve" && (!s.Incidents[i].Investigated || !auth.CanDo(role, auth.ActionGovernanceEdit)) {
			return "Investigation and governance review required."
		}
	case "suspend":
		if !auth.CanDo(role, auth.ActionGovernanceEdit) || s.Status != "in_production" {
			return "Only governance can suspend a production project."
		}
	case "monitor":
		if s.Status != "in_production" {
			return "Monitoring requires a production project."
		}
	default:
		return "Unknown operational event."
	}
	return ""
}

func MountReviews(r chi.Router, pool *pgxpool.Pool, jwt, org func(http.Handler) http.Handler) {
	h := reviewHandler{pool}
	r.With(jwt, org, middleware.RequireAction(auth.ActionProjectRead)).Get("/operations/attention", h.attention)
	r.With(jwt, org, middleware.RequireAction(auth.ActionGovernanceEdit)).Get("/governance/items/{id}/versions", h.versions)
	r.With(jwt, org, middleware.RequireAction(auth.ActionProjectRead)).Get("/projects/{id}/operations", h.handle)
	r.With(jwt, org, middleware.RequireAction(auth.ActionRiskEdit)).Post("/projects/{id}/operations", h.handle)
}

type reviewHandler struct{ pool *pgxpool.Pool }

func reviewRolledBack(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && (pg.Code == "40001" || pg.Code == "40P01")
}

// Only retry errors that confirm PostgreSQL aborted the entire transaction.
// Never replay an ambiguous commit, network failure or application-level denial.
func retryReview(ctx context.Context, run func() error) error {
	for attempt := 1; ; attempt++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		err := run()
		if attempt == 3 || !reviewRolledBack(err) {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Duration(attempt) * 15 * time.Millisecond):
		}
	}
}

func (h reviewHandler) handle(w http.ResponseWriter, r *http.Request) {
	org, id, ok := routeContext(w, r)
	if !ok {
		return
	}
	role, actor, ok := callerContext(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	var in reviewInput
	change := r.Method == "POST"
	if change {
		r.Body = http.MaxBytesReader(w, r.Body, 8192)
		if !decodeJSON(w, r, &in) {
			return
		}
	}
	var state reviewState
	var invalid string
	err := retryReview(ctx, func() error {
		// A retry must not reuse decoded state or input derived from a prior snapshot.
		state = reviewState{}
		invalid = ""
		request := in
		return pgx.BeginTxFunc(ctx, h.pool, pgx.TxOptions{IsoLevel: pgx.Serializable}, func(tx pgx.Tx) error {
			if change {
				var locked uuid.UUID
				if err := tx.QueryRow(ctx, "SELECT id FROM ai_projects WHERE organization_id=$1 AND id=$2 FOR UPDATE", org, id).Scan(&locked); err != nil {
					return err
				}
			}
			if err := tx.QueryRow(ctx, reviewSQL, org, id).Scan(&state); err != nil {
				return err
			}
			if !change {
				version := ""
				if state.Decision != nil && state.Decision.Kind == "submit" {
					version = state.Decision.Details.Version
				}
				state.Blockers = state.blockers(version)
				return nil
			}
			invalid = state.validate(&request, actor, role)
			if invalid != "" {
				return nil
			}
			return recordReview(ctx, tx, org, id, actor, request, state)
		})
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		server.WriteNotFound(w, "project not found")
	case reviewRolledBack(err):
		server.WriteConflict(w, "Concurrent change. Refresh and retry.")
	case err != nil:
		server.WriteInternal(w)
	case invalid != "":
		server.WriteValidationError(w, invalid, nil)
	case change:
		server.WriteJSON(w, 201, map[string]string{"kind": in.Kind}, nil)
	default:
		server.WriteJSON(w, 200, state, nil)
	}
}

func recordReview(ctx context.Context, tx pgx.Tx, org, id, actor uuid.UUID, in reviewInput, s reviewState) error {
	var due *time.Time
	switch in.Kind {
	case "approve":
		due = s.Decision.DueAt
	case "submit":
		t := time.Now().UTC().AddDate(0, 0, in.Days)
		due = &t
	case "incident":
		hours := map[string]int{"critical": 4, "high": 24, "medium": 72, "low": 168}
		t := time.Now().UTC().Add(time.Duration(hours[in.Severity]) * time.Hour)
		due = &t
	}
	var event uuid.UUID
	err := tx.QueryRow(ctx, `INSERT INTO project_reviews(organization_id,project_id,actor_id,kind,details,snapshot,due_at)
 VALUES($1,$2,$3,$4,$5,$6,$7) RETURNING id`, org, id, actor, in.Kind, in, s.Fingerprint, due).Scan(&event)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO audit_logs(organization_id,user_id,action,entity_type,entity_id,metadata)
 VALUES($1,$2,$3,'project',$4,jsonb_build_object('review_id',$5::uuid))`, org, actor, "operational_"+in.Kind, id, event)
	if err != nil {
		return err
	}
	if in.Kind != "approve" && in.Kind != "suspend" {
		return nil
	}
	status, env := "suspended", "suspended"
	if in.Kind == "approve" {
		status, env = "in_production", "production"
	}
	if _, err = tx.Exec(ctx, `SELECT set_config('openrmf.actor_user_id',$1,true),set_config('openrmf.release_project',$2,true)`, actor.String(), id.String()); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE ai_projects SET status=$3,environment=$4,updated_at=now() WHERE organization_id=$1 AND id=$2`, org, id, status, env)
	return err
}

func (h reviewHandler) versions(w http.ResponseWriter, r *http.Request) {
	org, id, ok := routeContext(w, r)
	if !ok {
		return
	}
	var versions json.RawMessage
	err := h.pool.QueryRow(r.Context(), `SELECT coalesce(jsonb_agg(v ORDER BY revision DESC),'[]'::jsonb)
 FROM (SELECT revision,operation,document,recorded_at FROM governance_versions
 WHERE organization_id=$1 AND item_id=$2 ORDER BY revision DESC LIMIT 50) v`, org, id).Scan(&versions)
	if err != nil {
		server.WriteInternal(w)
		return
	}
	server.WriteJSON(w, 200, versions, nil)
}

func (h reviewHandler) attention(w http.ResponseWriter, r *http.Request) {
	org, ok := auth.OrgIDFrom(r.Context())
	if !ok {
		server.WriteUnauthorized(w, "organization required")
		return
	}
	var tasks json.RawMessage
	err := h.pool.QueryRow(r.Context(), `SELECT coalesce(jsonb_agg(item ORDER BY due_at,seq),'[]'::jsonb)
 FROM (SELECT p.name,e.project_id,e.seq,e.kind,e.due_at,e.due_at<now() AS overdue,e.details->>'severity' AS severity
 FROM project_reviews e JOIN ai_projects p ON p.organization_id=e.organization_id AND p.id=e.project_id
 WHERE e.organization_id=$1 AND p.status<>'retired' AND (
 (e.kind='incident' AND NOT EXISTS(SELECT FROM project_reviews x WHERE x.organization_id=$1 AND x.project_id=e.project_id AND x.kind='resolve' AND x.details->>'reference'=e.id::text))
 OR (e.kind IN ('approve','submit') AND (e.kind='submit' OR e.due_at<=now()+interval '7 days')
 AND NOT EXISTS(SELECT FROM project_reviews x WHERE x.organization_id=$1 AND x.project_id=e.project_id AND x.seq>e.seq AND x.kind IN ('submit','reject','approve','suspend'))))
 ORDER BY e.due_at,e.seq LIMIT 100) item`, org).Scan(&tasks)
	if err != nil {
		server.WriteInternal(w)
		return
	}
	server.WriteJSON(w, 200, tasks, nil)
}
