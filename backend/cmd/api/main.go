package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/audit"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/auth"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/config"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/dashboard"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/database"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/evidences"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/governance"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/management"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/map_assessments"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/measurements"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/middleware"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/organizational_profile"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/organizations"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/platform"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/projects"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/reports"
	reportbuilders "github.com/openrmf-ai/openrmf-ai-backend/internal/reports/builders"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/risks"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/server"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/users"
)

var version = "dev"

type mapAssessmentRiskLookup struct {
	repo *map_assessments.Repository
}

func (l mapAssessmentRiskLookup) GetByID(ctx context.Context, orgID, id uuid.UUID) (risks.MapAssessmentReference, error) {
	item, err := l.repo.GetByID(ctx, orgID, id)
	if err != nil {
		if errors.Is(err, map_assessments.ErrNotFound) {
			return risks.MapAssessmentReference{}, risks.ErrRelatedResourceNotFound
		}
		return risks.MapAssessmentReference{}, err
	}
	return risks.MapAssessmentReference{ID: item.ID, ProjectID: item.ProjectID}, nil
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load()
	if err != nil {
		slog.Error("config error", "error", err)
		os.Exit(1)
	}

	logger := newLogger(cfg.AppEnv)
	slog.SetDefault(logger)

	pool, err := database.New(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("database connection failed", "error", err)
		os.Exit(1)
	}

	usersRepo := users.NewRepository(pool)
	usersSvc := users.NewService(usersRepo, cfg.BcryptCost)
	orgRepo := organizations.NewRepository(pool)
	membersRepo := organizations.NewMembersRepository(pool)
	orgSvc := organizations.NewService(orgRepo, membersRepo, pool)
	jwtIssuer := auth.NewIssuer([]byte(cfg.JWTSecret), cfg.JWTExpiresIn)
	auditRepo := audit.NewRepository(pool)
	auditRecorder := audit.NewRecorder(auditRepo)
	auditSvc := audit.NewService(auditRepo)
	auditHandler := audit.NewHandler(auditSvc)
	profileRepo := organizational_profile.NewRepository(pool)
	authSvc := auth.NewService(usersSvc, orgSvc, orgRepo, membersRepo, profileRepo, pool, jwtIssuer)
	if err := authSvc.ConfigureMail(os.Getenv("SMTP_ADDRESS"), os.Getenv("SMTP_FROM"), os.Getenv("SMTP_USER"), os.Getenv("SMTP_PASSWORD")); err != nil {
		logger.Error("invalid SMTP configuration")
		os.Exit(1)
	}
	authSvc.SetCookieSecure(cfg.AppEnv == "production")
	if err := authSvc.ConfigureOIDC(ctx, os.Getenv("OIDC_ISSUER"), os.Getenv("OIDC_CLIENT_ID"), os.Getenv("OIDC_CLIENT_SECRET"), os.Getenv("OIDC_CALLBACK"), os.Getenv("OIDC_REQUIRED_ACR")); err != nil {
		logger.Error("enterprise sign-in configuration rejected")
		os.Exit(1)
	}
	organizationsHandler := organizations.NewHandler(membersRepo, usersSvc, pool)
	platformHandler := platform.NewHandler(platform.NewService(pool, platform.Options{InviteKey: cfg.PlatformInviteKey, Profiles: profileRepo, Users: usersSvc, Members: membersRepo}))
	evidencesRepo := evidences.NewRepository(pool)
	profileSvc := organizational_profile.NewService(organizational_profile.Dependencies{Repo: profileRepo, Members: membersRepo, Pool: pool, Evidences: evidencesRepo, Audit: auditRecorder})
	profileHandler := organizational_profile.NewHandler(profileSvc)
	governanceRepo := governance.NewRepository(pool)
	governanceSvc := governance.NewService(governance.Dependencies{Repo: governanceRepo, Members: membersRepo, Audit: auditRecorder})
	governanceHandler := governance.NewHandler(governanceSvc)
	projectsRepo := projects.NewRepository(pool)
	projectsSvc := projects.NewService(projects.Dependencies{Repo: projectsRepo, Members: membersRepo, Pool: pool, Evidences: evidencesRepo, Audit: auditRecorder})
	projectsHandler := projects.NewHandler(projectsSvc, projects.NewSupplierService(pool, projectsRepo))
	risksRepo := risks.NewRepository(pool)
	mapRepo := map_assessments.NewRepository(pool)
	risksSvc := risks.NewService(risks.Dependencies{Repo: risksRepo, ProjectsRepo: projectsRepo, MapRepo: mapAssessmentRiskLookup{repo: mapRepo}, Members: membersRepo, Pool: pool, Evidences: evidencesRepo})
	risksHandler := risks.NewHandler(risksSvc)
	mapSvc := map_assessments.NewService(mapRepo, projectsRepo, risksSvc)
	mapHandler := map_assessments.NewHandler(mapSvc)
	measurementsRepo := measurements.NewRepository(pool)
	measurementsSvc := measurements.NewService(measurementsRepo, risksRepo, pool)
	measurementsHandler := measurements.NewHandler(measurementsSvc)
	managementRepo := management.NewRepository(pool)
	managementSvc := management.NewService(management.Dependencies{Repo: managementRepo, RisksRepo: risksRepo, ProfileRepo: profileRepo, Members: membersRepo, Pool: pool, Evidences: evidencesRepo})
	managementHandler := management.NewHandler(managementSvc)
	evidencesStorage := evidences.NewStorage(cfg.UploadDir)
	evidencesSvc := evidences.NewService(evidencesRepo, evidences.RelatedEntityLookups{
		ProfileItems: evidences.RelatedEntityLookupFunc(func(ctx context.Context, orgID, id uuid.UUID) (string, error) {
			item, err := profileRepo.GetByID(ctx, orgID, id)
			if err != nil {
				return "", translateEvidenceRelatedError(err, organizational_profile.ErrNotFound)
			}
			return item.Title, nil
		}),
		GovernanceItems: evidences.RelatedEntityLookupFunc(func(ctx context.Context, orgID, id uuid.UUID) (string, error) {
			item, err := governanceRepo.GetByID(ctx, orgID, id)
			if err != nil {
				return "", translateEvidenceRelatedError(err, governance.ErrNotFound)
			}
			return item.Title, nil
		}),
		Projects: evidences.RelatedEntityLookupFunc(func(ctx context.Context, orgID, id uuid.UUID) (string, error) {
			item, err := projectsRepo.GetByID(ctx, orgID, id)
			if err != nil {
				return "", translateEvidenceRelatedError(err, projects.ErrNotFound)
			}
			return item.Name, nil
		}),
		MapAssessments: evidences.RelatedEntityLookupFunc(func(ctx context.Context, orgID, id uuid.UUID) (string, error) {
			item, err := mapRepo.GetByID(ctx, orgID, id)
			if err != nil {
				return "", translateEvidenceRelatedError(err, map_assessments.ErrNotFound)
			}
			project, err := projectsRepo.GetByID(ctx, orgID, item.ProjectID)
			if err != nil {
				return "", translateEvidenceRelatedError(err, projects.ErrNotFound)
			}
			return project.Name, nil
		}),
		Risks: evidences.RelatedEntityLookupFunc(func(ctx context.Context, orgID, id uuid.UUID) (string, error) {
			item, err := risksRepo.GetByID(ctx, orgID, id)
			if err != nil {
				return "", translateEvidenceRelatedError(err, risks.ErrNotFound)
			}
			return item.Title, nil
		}),
		RiskMeasurements: evidences.RelatedEntityLookupFunc(func(ctx context.Context, orgID, id uuid.UUID) (string, error) {
			item, err := measurementsRepo.GetByID(ctx, orgID, id)
			if err != nil {
				return "", translateEvidenceRelatedError(err, measurements.ErrNotFound)
			}
			risk, err := risksRepo.GetByID(ctx, orgID, item.RiskID)
			if err != nil {
				return "", translateEvidenceRelatedError(err, risks.ErrNotFound)
			}
			return risk.Title, nil
		}),
		ManagementActions: evidences.RelatedEntityLookupFunc(func(ctx context.Context, orgID, id uuid.UUID) (string, error) {
			item, err := managementRepo.GetByID(ctx, orgID, id)
			if err != nil {
				return "", translateEvidenceRelatedError(err, management.ErrNotFound)
			}
			return item.Title, nil
		}),
	}, evidencesStorage)
	evidencesHandler := evidences.NewHandler(evidencesSvc, cfg.MaxUploadSizeMB)
	reportsRepo := reports.NewRepository(pool)
	reportsDispatcher := reports.NewDispatcher(map[reports.ReportType]reports.Builder{
		reports.ReportTypeOrganizationalMaturity: reportbuilders.OrganizationalMaturityBuilder{Profile: profileSvc},
		reports.ReportTypeCurrentVsTarget:        reportbuilders.CurrentVsTargetBuilder{Profiles: profileRepo},
		reports.ReportTypeGapAnalysis:            reportbuilders.GapAnalysisBuilder{Profile: profileSvc},
		reports.ReportTypeAIProject: reportbuilders.AIProjectBuilder{
			Projects:       projectsRepo,
			MapAssessments: mapRepo,
			Risks:          risksRepo,
			Management:     managementRepo,
			Evidences:      evidencesRepo,
			Snapshot:       reports.NewAIProjectSnapshotRepository(pool),
		},
		reports.ReportTypeRiskRegister: reportbuilders.RiskRegisterBuilder{
			Risks:        risksRepo,
			Measurements: measurementsRepo,
			Snapshot:     reports.NewRiskRegisterSnapshotRepository(pool),
		},
		reports.ReportTypeRiskTreatmentPlan: reportbuilders.RiskTreatmentPlanBuilder{
			Risks:      risksRepo,
			Management: managementRepo,
			Snapshot:   reports.NewRiskTreatmentSnapshotRepository(pool),
		},
		reports.ReportTypePendingEvidence: reportbuilders.PendingEvidenceBuilder{
			Profiles:  profileRepo,
			Evidences: evidencesRepo,
			Snapshot:  reports.NewPendingEvidenceSnapshotRepository(pool),
		},
	})
	reportsSvc := reports.NewService(reports.Dependencies{Repo: reportsRepo, Dispatcher: reportsDispatcher})
	reportsHandler := reports.NewHandler(reportsSvc)
	dashboardSvc := dashboard.NewService(projectsSvc, risksSvc, profileSvc, evidencesSvc, auditRepo, dashboard.AlertRepository{Pool: pool})
	dashboardHandler := dashboard.NewHandler(dashboardSvc)
	requireJWT := middleware.RequireSession(jwtIssuer, authSvc)
	clientIPKey := middleware.NewClientIPKey(cfg.TrustedProxies)
	loginLimiter := middleware.NewRateLimiter(12*time.Second, 5, clientIPKey)
	registerLimiter := middleware.NewRateLimiter(20*time.Minute, 3, clientIPKey)
	authenticatedLimiter := middleware.NewRateLimiter(time.Second, 60, middleware.AuthenticatedUserKey)
	requireRateLimitedJWT := func(next http.Handler) http.Handler {
		return requireJWT(authenticatedLimiter.Middleware(next))
	}
	requireOrg := middleware.RequireOrganization(membersRepo)
	apiMount := func(r chi.Router) {
		r.Use(middleware.RequireCSRF)
		auth.Mount(r, authSvc, requireRateLimitedJWT, auth.MountOptions{
			LoginRateLimit:      loginLimiter.Middleware,
			RegisterRateLimit:   registerLimiter.Middleware,
			DisableRegistration: cfg.AppEnv == "production",
		})
		if cfg.PlatformAdminEnabled {
			platform.Mount(r, platformHandler, requireRateLimitedJWT, registerLimiter.Middleware)
		}
		organizations.Mount(
			r,
			organizationsHandler,
			requireRateLimitedJWT,
			requireOrg,
			middleware.RequireAction(auth.ActionRiskRead), middleware.RequireAction(auth.ActionOrgMembersRead),
			middleware.RequireAction(auth.ActionOrgMembersManage),
		)
		organizational_profile.Mount(r, profileHandler, requireRateLimitedJWT, requireOrg)
		governance.Mount(r, governanceHandler, requireRateLimitedJWT, requireOrg)
		projects.Mount(r, projectsHandler, requireRateLimitedJWT, requireOrg)
		projects.MountReviews(r, pool, requireRateLimitedJWT, requireOrg)
		map_assessments.Mount(r, mapHandler, requireRateLimitedJWT, requireOrg, middleware.RequireAction)
		risks.Mount(r, risksHandler, requireRateLimitedJWT, requireOrg, middleware.RequireAction)
		risks.MountProjectScoped(r, risksHandler, requireRateLimitedJWT, requireOrg, middleware.RequireAction)
		measurements.Mount(r, measurementsHandler, requireRateLimitedJWT, requireOrg, middleware.RequireAction)
		management.Mount(r, managementHandler, requireRateLimitedJWT, requireOrg, middleware.RequireAction)
		management.MountRiskScoped(r, managementHandler, requireRateLimitedJWT, requireOrg, middleware.RequireAction)
		management.MountProfileItemScoped(r, managementHandler, requireRateLimitedJWT, requireOrg, middleware.RequireAction)
		evidences.Mount(r, evidencesHandler, requireRateLimitedJWT, requireOrg, middleware.RequireAction)
		reports.Mount(r, reportsHandler, requireRateLimitedJWT, requireOrg, middleware.RequireAction)
		audit.Mount(r, auditHandler, requireRateLimitedJWT, requireOrg, middleware.RequireAction)
		dashboard.Mount(r, dashboardHandler, requireRateLimitedJWT, requireOrg, middleware.RequireAction)
	}

	srv := server.New(cfg, pool, version, logger, apiMount)
	errCh := make(chan error, 1)

	go func() {
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errCh <- err
		}
		close(errCh)
	}()

	logger.Info("openrmf-ai listening", "port", cfg.AppPort, "env", cfg.AppEnv)
	go runEvidenceExpiryLoop(ctx, evidencesSvc, logger)
	if os.Getenv("OPERATIONAL_NOTICES") == "true" {
		go authSvc.RunNotices(ctx, logger)
	}
	go runEvidenceFileCleanupLoop(ctx, evidences.NewFileCleanup(pool, evidencesStorage), logger)

	select {
	case <-ctx.Done():
		logger.Info("shutdown signal received")
	case err := <-errCh:
		if err != nil {
			logger.Error("http server failed", "error", err)
			pool.Close()
			os.Exit(1)
		}
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("http server shutdown failed", "error", err)
		pool.Close()
		os.Exit(1)
	}

	pool.Close()
	logger.Info("graceful shutdown complete")
}

func runEvidenceExpiryLoop(ctx context.Context, service *evidences.Service, logger *slog.Logger) {
	run := func() {
		count, err := service.MarkExpired(ctx)
		if err != nil {
			logger.Error("evidence expiry failed", "error", err)
			return
		}
		logger.Info("evidence expiry completed", "expired", count)
	}
	run()
	ticker := time.NewTicker(24 * time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			run()
		}
	}
}

func runEvidenceFileCleanupLoop(ctx context.Context, cleanup *evidences.FileCleanup, logger *slog.Logger) {
	run := func() {
		processed, failed, err := cleanup.ProcessPending(ctx, 100)
		if err != nil {
			if ctx.Err() == nil {
				logger.Error("evidence file cleanup failed", "error", err)
			}
			return
		}
		if processed > 0 || failed > 0 {
			logger.Info("evidence file cleanup completed", "processed", processed, "retry_scheduled", failed)
		}
	}
	run()
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			run()
		}
	}
}

func newLogger(appEnv string) *slog.Logger {
	if appEnv == "development" {
		return slog.New(slog.NewTextHandler(os.Stdout, nil))
	}

	return slog.New(slog.NewJSONHandler(os.Stdout, nil))
}

func translateEvidenceRelatedError(err error, notFound error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, notFound) {
		return evidences.ErrNotFound
	}
	return err
}
