package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/database"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/organizational_profile"
	"golang.org/x/crypto/bcrypt"
)

const (
	demoOrgName  = "Acme AI"
	demoOrgSlug  = "acme-ai"
	demoPassword = "Demo1234!"
)

type demoUser struct {
	Name  string
	Email string
	Role  string
}

type demoState struct {
	OrgID        uuid.UUID
	Users        map[string]uuid.UUID
	Projects     map[string]uuid.UUID
	Maps         map[string]uuid.UUID
	Risks        map[string]uuid.UUID
	Measurements map[string]uuid.UUID
	Actions      map[string]uuid.UUID
	Evidences    map[string]uuid.UUID
	Reports      map[string]uuid.UUID
	Profiles     map[string]uuid.UUID
	Governance   map[string]uuid.UUID
}

var demoUsers = []demoUser{
	{Name: "Acme Admin", Email: "admin@acme.test", Role: "admin"},
	{Name: "Acme Governance Manager", Email: "manager@acme.test", Role: "ai_governance_manager"},
	{Name: "Acme Risk Analyst", Email: "analyst@acme.test", Role: "risk_analyst"},
}

type profileItemPatch struct {
	Current          int
	Target           int
	Priority         string
	OwnerEmail       string
	DueMonths        int
	DueDays          int
	Status           string
	EvidenceRequired bool
	PlanNotes        string
}

var demoProfilePatches = map[string]profileItemPatch{
	"GOVERN 1.1":   {Current: 3, Target: 5, Priority: "high", OwnerEmail: "manager@acme.test", DueMonths: 2, Status: "in_progress", EvidenceRequired: true, PlanNotes: "Refresh AI policy mapping against business unit intake."},
	"GOVERN 1.2":   {Current: 4, Target: 5, Priority: "medium", OwnerEmail: "manager@acme.test", DueMonths: 4, Status: "monitoring", EvidenceRequired: true, PlanNotes: "Keep trustworthy AI principles aligned with SDLC controls."},
	"GOVERN 1.6":   {Current: 2, Target: 5, Priority: "critical", OwnerEmail: "admin@acme.test", DueMonths: 1, DueDays: 15, Status: "in_progress", EvidenceRequired: true, PlanNotes: "Complete inventory coverage for shadow AI tools."},
	"GOVERN 2.1":   {Current: 3, Target: 4, Priority: "high", OwnerEmail: "manager@acme.test", DueMonths: 3, Status: "implemented", EvidenceRequired: false, PlanNotes: "Publish updated RACI and escalation paths."},
	"GOVERN 2.2":   {Current: 1, Target: 4, Priority: "high", OwnerEmail: "manager@acme.test", DueMonths: 2, DueDays: 10, Status: "in_progress", EvidenceRequired: true, PlanNotes: "Roll out role-based AI risk training."},
	"GOVERN 4.2":   {Current: 2, Target: 4, Priority: "medium", OwnerEmail: "analyst@acme.test", DueMonths: 5, Status: "in_progress", EvidenceRequired: false, PlanNotes: "Standardize impact documentation in project reviews."},
	"MAP 1.1":      {Current: 4, Target: 5, Priority: "high", OwnerEmail: "manager@acme.test", DueMonths: 2, Status: "monitoring", EvidenceRequired: true, PlanNotes: "Tie context documentation to project launch checklist."},
	"MAP 1.6":      {Current: 2, Target: 4, Priority: "medium", OwnerEmail: "analyst@acme.test", DueMonths: 3, DueDays: 5, Status: "in_progress", EvidenceRequired: false, PlanNotes: "Capture socio-technical requirements in map assessments."},
	"MAP 2.1":      {Current: 3, Target: 4, Priority: "medium", OwnerEmail: "analyst@acme.test", DueMonths: 4, Status: "implemented", EvidenceRequired: false, PlanNotes: "Document task definitions for active AI systems."},
	"MAP 3.5":      {Current: 2, Target: 5, Priority: "high", OwnerEmail: "manager@acme.test", DueMonths: 2, DueDays: 20, Status: "in_progress", EvidenceRequired: true, PlanNotes: "Improve human oversight evidence for high-impact workflows."},
	"MAP 5.1":      {Current: 1, Target: 4, Priority: "critical", OwnerEmail: "analyst@acme.test", DueMonths: 1, DueDays: 20, Status: "in_progress", EvidenceRequired: true, PlanNotes: "Build repeatable impact likelihood assessment templates."},
	"MEASURE 1.1":  {Current: 2, Target: 4, Priority: "high", OwnerEmail: "analyst@acme.test", DueMonths: 3, Status: "in_progress", EvidenceRequired: true, PlanNotes: "Select standard metrics for top risk categories."},
	"MEASURE 2.3":  {Current: 2, Target: 5, Priority: "high", OwnerEmail: "analyst@acme.test", DueMonths: 2, DueDays: 15, Status: "in_progress", EvidenceRequired: true, PlanNotes: "Expand validation evidence for production-like conditions."},
	"MEASURE 2.7":  {Current: 1, Target: 4, Priority: "critical", OwnerEmail: "admin@acme.test", DueMonths: 2, Status: "not_started", EvidenceRequired: true, PlanNotes: "Add AI security and resilience checks to release gates."},
	"MEASURE 2.11": {Current: 2, Target: 4, Priority: "high", OwnerEmail: "analyst@acme.test", DueMonths: 4, Status: "in_progress", EvidenceRequired: true, PlanNotes: "Run fairness evaluations for triage and support models."},
	"MEASURE 3.1":  {Current: 3, Target: 4, Priority: "medium", OwnerEmail: "analyst@acme.test", DueMonths: 5, Status: "monitoring", EvidenceRequired: false, PlanNotes: "Connect emerging risk tracking to risk register review."},
	"MANAGE 1.2":   {Current: 3, Target: 5, Priority: "high", OwnerEmail: "manager@acme.test", DueMonths: 3, Status: "implemented", EvidenceRequired: false, PlanNotes: "Review treatment priority rubric with governance council."},
	"MANAGE 1.3":   {Current: 2, Target: 5, Priority: "critical", OwnerEmail: "manager@acme.test", DueMonths: 1, DueDays: 25, Status: "in_progress", EvidenceRequired: true, PlanNotes: "Standardize treatment plans for critical and high risks."},
	"MANAGE 2.3":   {Current: 1, Target: 4, Priority: "high", OwnerEmail: "manager@acme.test", DueMonths: 2, DueDays: 5, Status: "not_started", EvidenceRequired: true, PlanNotes: "Define recovery path for newly discovered AI risks."},
	"MANAGE 4.1":   {Current: 2, Target: 5, Priority: "critical", OwnerEmail: "manager@acme.test", DueMonths: 2, DueDays: 10, Status: "in_progress", EvidenceRequired: true, PlanNotes: "Complete post-deployment monitoring playbook."},
	"MANAGE 4.3":   {Current: 1, Target: 4, Priority: "high", OwnerEmail: "admin@acme.test", DueMonths: 3, Status: "not_started", EvidenceRequired: true, PlanNotes: "Formalize incident communication workflow for affected actors."},
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "seed-demo error: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	var reset bool
	flag.BoolVar(&reset, "reset", false, "delete demo organization and users before seeding")
	flag.Parse()
	if flag.NArg() != 0 {
		return errors.New("usage: seed_demo [--reset]")
	}

	databaseURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if databaseURL == "" {
		return errors.New("DATABASE_URL is required")
	}

	ctx := context.Background()
	pool, err := database.New(ctx, databaseURL)
	if err != nil {
		return fmt.Errorf("database connection: %w", err)
	}
	defer pool.Close()

	state, err := seed(ctx, pool, reset)
	if err != nil {
		return err
	}

	fmt.Printf("seeded demo org %q (%s): users=%d profile_items=%d governance=%d projects=%d maps=%d risks=%d measurements=%d actions=%d evidences=%d reports=%d\n",
		demoOrgName,
		state.OrgID,
		len(state.Users),
		len(state.Profiles),
		len(state.Governance),
		len(state.Projects),
		len(state.Maps),
		len(state.Risks),
		len(state.Measurements),
		len(state.Actions),
		len(state.Evidences),
		len(state.Reports),
	)
	return nil
}

func seed(ctx context.Context, pool *pgxpool.Pool, reset bool) (*demoState, error) {
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, fmt.Errorf("begin transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	if reset {
		if err := resetDemo(ctx, tx); err != nil {
			return nil, err
		}
	}

	state := &demoState{
		Users:        map[string]uuid.UUID{},
		Projects:     map[string]uuid.UUID{},
		Maps:         map[string]uuid.UUID{},
		Risks:        map[string]uuid.UUID{},
		Measurements: map[string]uuid.UUID{},
		Actions:      map[string]uuid.UUID{},
		Evidences:    map[string]uuid.UUID{},
		Reports:      map[string]uuid.UUID{},
		Profiles:     map[string]uuid.UUID{},
		Governance:   map[string]uuid.UUID{},
	}

	if err := ensureUsers(ctx, tx, state); err != nil {
		return nil, err
	}
	if err := ensureOrganization(ctx, tx, state); err != nil {
		return nil, err
	}
	if err := cleanOrganizationDataset(ctx, tx, state.OrgID); err != nil {
		return nil, err
	}
	if err := ensureMemberships(ctx, tx, state); err != nil {
		return nil, err
	}
	if err := seedProfileItems(ctx, tx, state); err != nil {
		return nil, err
	}
	if err := seedGovernance(ctx, tx, state); err != nil {
		return nil, err
	}
	if err := seedProjects(ctx, tx, state); err != nil {
		return nil, err
	}
	if err := seedMaps(ctx, tx, state); err != nil {
		return nil, err
	}
	if err := seedRisks(ctx, tx, state); err != nil {
		return nil, err
	}
	if err := seedMeasurements(ctx, tx, state); err != nil {
		return nil, err
	}
	if err := seedManagementActions(ctx, tx, state); err != nil {
		return nil, err
	}
	if err := seedReports(ctx, tx, state); err != nil {
		return nil, err
	}
	if err := seedEvidences(ctx, tx, state); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit transaction: %w", err)
	}
	return state, nil
}

func resetDemo(ctx context.Context, tx pgx.Tx) error {
	if _, err := tx.Exec(ctx, "DELETE FROM organizations WHERE slug = $1 OR name = $2", demoOrgSlug, demoOrgName); err != nil {
		return fmt.Errorf("delete demo organization: %w", err)
	}
	emails := make([]string, 0, len(demoUsers))
	for _, user := range demoUsers {
		emails = append(emails, user.Email)
	}
	if _, err := tx.Exec(ctx, "DELETE FROM users WHERE email = ANY($1)", emails); err != nil {
		return fmt.Errorf("delete demo users: %w", err)
	}
	return nil
}

func cleanOrganizationDataset(ctx context.Context, tx pgx.Tx, orgID uuid.UUID) error {
	statements := []string{
		"DELETE FROM audit_logs WHERE organization_id = $1",
		"DELETE FROM evidences WHERE organization_id = $1",
		"DELETE FROM reports WHERE organization_id = $1",
		"DELETE FROM management_actions WHERE organization_id = $1",
		"DELETE FROM risk_measurements WHERE organization_id = $1",
		"DELETE FROM risks WHERE organization_id = $1",
		"DELETE FROM map_assessments WHERE organization_id = $1",
		"DELETE FROM ai_projects WHERE organization_id = $1",
		"DELETE FROM governance_items WHERE organization_id = $1",
		"DELETE FROM profile_items WHERE organization_id = $1",
	}
	for _, statement := range statements {
		if _, err := tx.Exec(ctx, statement, orgID); err != nil {
			return fmt.Errorf("clean organization dataset: %w", err)
		}
	}
	return nil
}

func ensureUsers(ctx context.Context, tx pgx.Tx, state *demoState) error {
	hash, err := bcrypt.GenerateFromPassword([]byte(demoPassword), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("hash demo password: %w", err)
	}

	const query = `
		INSERT INTO users (name, email, password_hash, is_active)
		VALUES ($1, $2, $3, true)
		ON CONFLICT (email) DO UPDATE
		SET name = EXCLUDED.name,
			password_hash = EXCLUDED.password_hash,
			is_active = true,
			updated_at = now()
		RETURNING id`

	for _, user := range demoUsers {
		var id uuid.UUID
		if err := tx.QueryRow(ctx, query, user.Name, user.Email, string(hash)).Scan(&id); err != nil {
			return fmt.Errorf("upsert user %s: %w", user.Email, err)
		}
		state.Users[user.Email] = id
	}
	return nil
}

func ensureOrganization(ctx context.Context, tx pgx.Tx, state *demoState) error {
	description := "Demo organization for OpenRMF AI."
	const query = `
		INSERT INTO organizations (name, slug, description)
		VALUES ($1, $2, $3)
		ON CONFLICT (slug) DO UPDATE
		SET name = EXCLUDED.name,
			description = EXCLUDED.description,
			updated_at = now()
		RETURNING id`

	if err := tx.QueryRow(ctx, query, demoOrgName, demoOrgSlug, description).Scan(&state.OrgID); err != nil {
		return fmt.Errorf("upsert demo organization: %w", err)
	}
	return nil
}

func ensureMemberships(ctx context.Context, tx pgx.Tx, state *demoState) error {
	const query = `
		INSERT INTO organization_members (organization_id, user_id, role)
		VALUES ($1, $2, $3)
		ON CONFLICT (organization_id, user_id) DO UPDATE
		SET role = EXCLUDED.role,
			updated_at = now()`

	for _, user := range demoUsers {
		if _, err := tx.Exec(ctx, query, state.OrgID, state.Users[user.Email], user.Role); err != nil {
			return fmt.Errorf("upsert membership %s: %w", user.Email, err)
		}
	}
	return nil
}

func seedProfileItems(ctx context.Context, tx pgx.Tx, state *demoState) error {
	const query = `
		INSERT INTO profile_items (
			organization_id, function, category, code, title, description,
			current_level, target_level, priority, owner_user_id, due_date,
			status, evidence_required, plan_notes
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11::date, $12, $13, $14)
		RETURNING id`

	for i, item := range organizational_profile.DefaultProfileItems {
		patch := defaultProfileItemPatch(item, i)
		if override, ok := demoProfilePatches[item.Code]; ok {
			patch = override
		}

		var owner any
		if patch.OwnerEmail != "" {
			owner = state.Users[patch.OwnerEmail]
		}

		var dueDate any
		if patch.DueMonths != 0 || patch.DueDays != 0 {
			dueDate = time.Now().UTC().AddDate(0, patch.DueMonths, patch.DueDays).Format("2006-01-02")
		}

		var planNotes any
		if patch.PlanNotes != "" {
			planNotes = patch.PlanNotes
		}

		description := fmt.Sprintf("NIST AI RMF 1.0 subcategory %s seeded for the Acme AI demo.", item.Code)
		var id uuid.UUID
		if err := tx.QueryRow(ctx, query,
			state.OrgID,
			string(item.Function),
			item.Category,
			item.Code,
			item.Title,
			description,
			patch.Current,
			patch.Target,
			patch.Priority,
			owner,
			dueDate,
			patch.Status,
			patch.EvidenceRequired,
			planNotes,
		).Scan(&id); err != nil {
			return fmt.Errorf("insert profile item %s: %w", item.Code, err)
		}
		state.Profiles[item.Code] = id
	}
	return nil
}

func defaultProfileItemPatch(item organizational_profile.DefaultProfileItem, index int) profileItemPatch {
	target := 3
	switch item.Function {
	case organizational_profile.FunctionGovern, organizational_profile.FunctionManage:
		target = 4
	case organizational_profile.FunctionMap, organizational_profile.FunctionMeasure:
		target = 3
	}

	priority := "medium"
	if index%9 == 0 {
		priority = "high"
	}

	return profileItemPatch{
		Current:          0,
		Target:           target,
		Priority:         priority,
		Status:           "not_started",
		EvidenceRequired: false,
	}
}

func seedGovernance(ctx context.Context, tx pgx.Tx, state *demoState) error {
	items := []struct {
		Key, Type, Title, Status string
		Maturity                 int
		EvidenceRequired         bool
	}{
		{"policy", "ai_policy", "Enterprise AI Use Policy", "active", 4, true},
		{"roles", "roles_responsibilities", "AI Risk Roles and Escalation Paths", "active", 3, true},
		{"risk-appetite", "risk_appetite", "AI Risk Appetite Statement", "under_review", 3, true},
		{"approval", "approval_criteria", "High Impact AI Approval Criteria", "active", 4, false},
		{"incident", "incident_response_criteria", "AI Incident Response Criteria", "draft", 2, true},
	}
	const query = `
		INSERT INTO governance_items (
			organization_id, type, title, description, status, maturity_level,
			owner_user_id, last_review_at, next_review_at, evidence_required
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, now() - interval '30 days', now() + interval '90 days', $8)
		RETURNING id`
	for _, item := range items {
		description := "Demo governance control for " + item.Title + "."
		var id uuid.UUID
		if err := tx.QueryRow(ctx, query, state.OrgID, item.Type, item.Title, description, item.Status, item.Maturity, state.Users["manager@acme.test"], item.EvidenceRequired).Scan(&id); err != nil {
			return fmt.Errorf("insert governance item %s: %w", item.Key, err)
		}
		state.Governance[item.Key] = id
	}
	return nil
}

func seedProjects(ctx context.Context, tx pgx.Tx, state *demoState) error {
	items := []struct {
		Key, Name, AIType, Environment, Status, Criticality string
		Owner                                               uuid.UUID
	}{
		{"support-assistant", "Customer Support Copilot", "llm_chatbot", "production", "in_production", "high", state.Users["manager@acme.test"]},
		{"claims-triage", "Claims Triage Model", "classical_ml", "production", "in_production", "critical", state.Users["analyst@acme.test"]},
		{"policy-rag", "Policy Knowledge RAG", "rag", "homologation", "under_assessment", "medium", state.Users["manager@acme.test"]},
		{"vision-qc", "Vision Quality Control", "computer_vision", "development", "approved", "high", state.Users["analyst@acme.test"]},
	}
	const query = `
		INSERT INTO ai_projects (
			organization_id, name, description, owner_user_id, department, ai_type,
			model_name, provider, purpose, input_data, output_data, affected_users,
			environment, status, criticality
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
		RETURNING id`
	for _, item := range items {
		description := "Demo AI project: " + item.Name + "."
		modelName := item.Name + " v1"
		provider := "Acme AI Platform"
		purpose := "Demonstrate NIST AI RMF workflow coverage."
		inputData := "Business records, policy text, and operational telemetry."
		outputData := "Recommendations, classifications, summaries, and risk signals."
		affectedUsers := "Customers, support agents, analysts, and operations teams."
		var id uuid.UUID
		if err := tx.QueryRow(ctx, query,
			state.OrgID,
			item.Name,
			description,
			item.Owner,
			"AI Governance",
			item.AIType,
			modelName,
			provider,
			purpose,
			inputData,
			outputData,
			affectedUsers,
			item.Environment,
			item.Status,
			item.Criticality,
		).Scan(&id); err != nil {
			return fmt.Errorf("insert project %s: %w", item.Key, err)
		}
		state.Projects[item.Key] = id
	}
	return nil
}

func seedMaps(ctx context.Context, tx pgx.Tx, state *demoState) error {
	const query = `
		INSERT INTO map_assessments (
			organization_id, project_id, purpose, context_of_use, direct_users,
			indirectly_affected_users, internal_stakeholders, external_stakeholders,
			input_data_description, output_data_description, personal_data, sensitive_data,
			external_dependencies, vendors, integrations, known_limitations,
			misuse_scenarios, potential_impacts, human_oversight, documentation_status, status
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21)
		RETURNING id`
	for key, projectID := range state.Projects {
		status := "completed"
		if key == "vision-qc" {
			status = "in_progress"
		}
		var id uuid.UUID
		if err := tx.QueryRow(ctx, query,
			state.OrgID,
			projectID,
			"Map AI system context for "+key,
			"Used in Acme AI demo business workflows.",
			"Internal business users",
			"Customers and downstream reviewers",
			"AI governance, security, risk, product",
			"Vendors and customers",
			"Structured business data and curated text",
			"Risk-ranked recommendations and summaries",
			key != "vision-qc",
			key == "claims-triage",
			"Cloud model hosting and internal data platform",
			"Acme AI Platform",
			"CRM, ticketing, data warehouse",
			"Known limitations documented in demo map assessment.",
			"Prompt injection, model drift, overreliance, data leakage",
			"Potential customer impact, operational errors, fairness issues",
			"Human approval required for high-impact decisions",
			"drafted",
			status,
		).Scan(&id); err != nil {
			return fmt.Errorf("insert map %s: %w", key, err)
		}
		state.Maps[key] = id
	}
	return nil
}

func seedRisks(ctx context.Context, tx pgx.Tx, state *demoState) error {
	type riskSeed struct {
		Key, Project, Title, Source, Category, Status, Treatment string
		Impact, Probability                                      int
	}
	items := []riskSeed{
		{"prompt-injection", "support-assistant", "Prompt injection manipulates support guidance", "map", "security", "treatment_planned", "mitigate", 5, 4},
		{"hallucinated-policy", "support-assistant", "Hallucinated policy answer reaches customer", "manual", "hallucination", "in_treatment", "mitigate", 4, 4},
		{"privacy-leak", "support-assistant", "Conversation summary leaks personal data", "incident", "privacy", "under_review", "avoid", 5, 3},
		{"claims-bias", "claims-triage", "Claims triage disparate impact", "map", "bias", "measured", "mitigate", 5, 5},
		{"claims-drift", "claims-triage", "Model drift reduces triage quality", "manual", "monitoring_failure", "monitoring", "monitor", 4, 3},
		{"automation-overreliance", "claims-triage", "Analysts over-rely on model priority", "gap_analysis", "human_oversight", "accepted", "accept", 3, 3},
		{"stale-policy", "policy-rag", "RAG retrieves stale policy text", "map", "data_quality", "treatment_planned", "mitigate", 4, 3},
		{"rag-vendor", "policy-rag", "External embedding service outage", "manual", "vendor_dependency", "under_review", "transfer", 3, 4},
		{"rag-transparency", "policy-rag", "Citations insufficient for reviewer", "manual", "transparency", "new", "monitor", 3, 2},
		{"vision-false-pass", "vision-qc", "Vision model misses quality defect", "map", "robustness", "in_treatment", "mitigate", 5, 4},
		{"vision-data-quality", "vision-qc", "Training images underrepresent edge cases", "manual", "data_quality", "new", "mitigate", 4, 2},
		{"vision-safety", "vision-qc", "Unsafe product batch released after false pass", "map", "operational", "treatment_planned", "avoid", 5, 3},
	}
	const query = `
		INSERT INTO risks (
			organization_id, project_id, map_assessment_id, title, description,
			source, category, cause, consequence, impact, probability, severity,
			owner_user_id, status, treatment_decision
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
		RETURNING id`
	for i, item := range items {
		severity := item.Impact * item.Probability
		owner := state.Users["analyst@acme.test"]
		if i%3 == 0 {
			owner = state.Users["manager@acme.test"]
		}
		description := "Demo risk for " + item.Project + "."
		cause := "Demo cause: process, data, model, or operating context weakness."
		consequence := "Demo consequence: degraded trustworthiness, operational impact, or user harm."
		var id uuid.UUID
		if err := tx.QueryRow(ctx, query,
			state.OrgID,
			state.Projects[item.Project],
			state.Maps[item.Project],
			item.Title,
			description,
			item.Source,
			item.Category,
			cause,
			consequence,
			item.Impact,
			item.Probability,
			severity,
			owner,
			item.Status,
			item.Treatment,
		).Scan(&id); err != nil {
			return fmt.Errorf("insert risk %s: %w", item.Key, err)
		}
		state.Risks[item.Key] = id
	}
	return nil
}

func seedMeasurements(ctx context.Context, tx pgx.Tx, state *demoState) error {
	items := []struct {
		Key, Risk, Confidence, Detectability string
		InImpact, InProb, ResImpact, ResProb int
	}{
		{"m1", "prompt-injection", "high", "medium", 5, 4, 3, 3},
		{"m2", "hallucinated-policy", "medium", "medium", 4, 4, 3, 2},
		{"m3", "claims-bias", "high", "low", 5, 5, 4, 3},
		{"m4", "claims-drift", "medium", "high", 4, 3, 3, 2},
		{"m5", "stale-policy", "medium", "medium", 4, 3, 2, 2},
		{"m6", "vision-false-pass", "high", "low", 5, 4, 4, 3},
	}
	const query = `
		INSERT INTO risk_measurements (
			organization_id, risk_id, inherent_impact, inherent_probability,
			inherent_score, residual_impact, residual_probability, residual_score,
			confidence_level, detectability, existing_controls, notes, measured_by
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
		RETURNING id`
	for _, item := range items {
		controls := "Demo controls: review workflow, logging, periodic sampling."
		notes := "Demo measurement used for dashboard and reports."
		var id uuid.UUID
		if err := tx.QueryRow(ctx, query,
			state.OrgID,
			state.Risks[item.Risk],
			item.InImpact,
			item.InProb,
			item.InImpact*item.InProb,
			item.ResImpact,
			item.ResProb,
			item.ResImpact*item.ResProb,
			item.Confidence,
			item.Detectability,
			controls,
			notes,
			state.Users["analyst@acme.test"],
		).Scan(&id); err != nil {
			return fmt.Errorf("insert measurement %s: %w", item.Key, err)
		}
		state.Measurements[item.Key] = id
	}
	return nil
}

func seedManagementActions(ctx context.Context, tx pgx.Tx, state *demoState) error {
	items := []struct {
		Key, Risk, Profile, Title, Decision, Priority, Status string
		Days                                                  int
	}{
		{"a1", "prompt-injection", "", "Add adversarial prompt tests", "mitigate", "critical", "new", 10},
		{"a2", "hallucinated-policy", "", "Require citation threshold for support answers", "mitigate", "high", "under_review", 18},
		{"a3", "claims-bias", "", "Run fairness analysis on triage outcomes", "mitigate", "critical", "plan_defined", 25},
		{"a4", "claims-drift", "", "Create drift monitoring job", "monitor", "high", "in_mitigation", 32},
		{"a5", "stale-policy", "", "Automate policy corpus freshness checks", "mitigate", "medium", "waiting_evidence", 40},
		{"a6", "vision-false-pass", "", "Add human review for high-risk defect class", "avoid", "critical", "mitigated", 12},
		{"a7", "", "GOVERN 2.1", "Publish AI accountability RACI", "mitigate", "high", "monitoring", 21},
		{"a8", "", "MANAGE 4.3", "Document incident response playbook", "mitigate", "medium", "closed", -5},
	}
	const query = `
		INSERT INTO management_actions (
			organization_id, risk_id, profile_item_id, title, description,
			treatment_decision, owner_user_id, due_date, priority, status,
			expected_evidence, residual_risk_notes
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8::date, $9, $10, $11, $12)
		RETURNING id`
	for _, item := range items {
		var riskID any
		var profileID any
		if item.Risk != "" {
			riskID = state.Risks[item.Risk]
		}
		if item.Profile != "" {
			profileID = state.Profiles[item.Profile]
		}
		description := "Demo management action for kanban coverage."
		expectedEvidence := "Evidence of completion, review notes, or approval record."
		residualNotes := "Residual risk to be reviewed after action completion."
		dueDate := time.Now().UTC().AddDate(0, 0, item.Days).Format("2006-01-02")
		var id uuid.UUID
		if err := tx.QueryRow(ctx, query,
			state.OrgID,
			riskID,
			profileID,
			item.Title,
			description,
			item.Decision,
			state.Users["manager@acme.test"],
			dueDate,
			item.Priority,
			item.Status,
			expectedEvidence,
			residualNotes,
		).Scan(&id); err != nil {
			return fmt.Errorf("insert management action %s: %w", item.Key, err)
		}
		state.Actions[item.Key] = id
	}
	return nil
}

func seedReports(ctx context.Context, tx pgx.Tx, state *demoState) error {
	reportTypes := []string{
		"organizational_maturity",
		"current_vs_target",
		"gap_analysis",
		"ai_project",
		"risk_register",
		"risk_treatment_plan",
		"pending_evidence",
	}
	const query = `
		INSERT INTO reports (
			organization_id, type, name, description, parameters, content, generated_by
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id`
	for _, reportType := range reportTypes {
		parameters := mustJSON(map[string]any{
			"demo":       true,
			"project_id": state.Projects["support-assistant"].String(),
		})
		content := mustJSON(map[string]any{
			"type":          reportType,
			"organization":  demoOrgName,
			"summary":       "Demo report content generated by seed-demo.",
			"risks_total":   len(state.Risks),
			"actions_total": len(state.Actions),
		})
		description := "Demo report for " + reportType + "."
		var id uuid.UUID
		if err := tx.QueryRow(ctx, query,
			state.OrgID,
			reportType,
			"Demo "+strings.ReplaceAll(reportType, "_", " "),
			description,
			parameters,
			content,
			state.Users["manager@acme.test"],
		).Scan(&id); err != nil {
			return fmt.Errorf("insert report %s: %w", reportType, err)
		}
		state.Reports[reportType] = id
	}
	return nil
}

func seedEvidences(ctx context.Context, tx pgx.Tx, state *demoState) error {
	fileEvidencePath, fileSize, err := ensureDemoEvidenceFile(state.OrgID)
	if err != nil {
		return err
	}
	items := []struct {
		Key, EntityType string
		EntityID        uuid.UUID
		EvidenceType    string
		FileName        *string
		MimeType        *string
		FilePath        *string
		FileSize        *int64
		URL             *string
		Description     string
		Status          string
		Reviewed        bool
	}{
		{"e1", "project", state.Projects["support-assistant"], "document", strPtr("support-copilot-model-card.md"), strPtr("text/markdown"), &fileEvidencePath, &fileSize, nil, "Model card for support copilot.", "approved", true},
		{"e2", "risk", state.Risks["prompt-injection"], "link", nil, nil, nil, nil, strPtr("https://example.com/acme/prompt-injection-test"), "Prompt injection test run.", "pending", false},
		{"e3", "management_action", state.Actions["a3"], "test_record", nil, nil, nil, nil, strPtr("https://example.com/acme/fairness-analysis"), "Fairness analysis notebook.", "approved", true},
		{"e4", "governance_item", state.Governance["policy"], "policy", nil, nil, nil, nil, strPtr("https://example.com/acme/ai-policy"), "Published AI policy.", "approved", true},
		{"e5", "map_assessment", state.Maps["claims-triage"], "meeting_note", nil, nil, nil, nil, strPtr("https://example.com/acme/claims-map-workshop"), "MAP workshop notes.", "pending", false},
		{"e6", "report", state.Reports["risk_register"], "report", nil, nil, nil, nil, strPtr("https://example.com/acme/risk-register-review"), "Risk register review export.", "rejected", true},
	}
	const query = `
		INSERT INTO evidences (
			id, organization_id, related_entity_type, related_entity_id, evidence_type,
			file_path, file_name, mime_type, file_size_bytes, url, description,
			review_status, uploaded_by, reviewed_by, reviewed_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)`
	for _, item := range items {
		id := uuid.New()
		var reviewedBy any
		var reviewedAt any
		if item.Reviewed {
			reviewedBy = state.Users["manager@acme.test"]
			reviewedAt = time.Now().UTC()
		}
		if _, err := tx.Exec(ctx, query,
			id,
			state.OrgID,
			item.EntityType,
			item.EntityID,
			item.EvidenceType,
			item.FilePath,
			item.FileName,
			item.MimeType,
			item.FileSize,
			item.URL,
			item.Description,
			item.Status,
			state.Users["analyst@acme.test"],
			reviewedBy,
			reviewedAt,
		); err != nil {
			return fmt.Errorf("insert evidence %s: %w", item.Key, err)
		}
		state.Evidences[item.Key] = id
	}
	return nil
}

func ensureDemoEvidenceFile(orgID uuid.UUID) (string, int64, error) {
	dir := filepath.Join("uploads", orgID.String())
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", 0, fmt.Errorf("create demo evidence dir: %w", err)
	}
	path := filepath.Join(dir, "demo-model-card.md")
	content := []byte("# Demo model card\n\nSeeded evidence file for Acme AI.\n")
	if err := os.WriteFile(path, content, 0o600); err != nil {
		return "", 0, fmt.Errorf("write demo evidence file: %w", err)
	}
	return path, int64(len(content)), nil
}

func mustJSON(value any) []byte {
	data, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return data
}

func strPtr(value string) *string {
	return &value
}
