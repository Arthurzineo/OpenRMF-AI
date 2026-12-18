package dashboard

import (
	"context"

	"github.com/google/uuid"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/audit"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/evidences"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/organizational_profile"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/projects"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/risks"
)

const recentActivityLimit = 10

type ProjectsStatsProvider interface {
	Stats(ctx context.Context, orgID uuid.UUID) (projects.StatsResult, error)
}

type RisksStatsProvider interface {
	Stats(ctx context.Context, orgID uuid.UUID) (risks.StatsResult, error)
}

type ProfileSummaryProvider interface {
	Summary(ctx context.Context, orgID uuid.UUID) (organizational_profile.SummaryResult, error)
}

type EvidencesStatsProvider interface {
	Stats(ctx context.Context, orgID uuid.UUID) (evidences.StatsResult, error)
}

type RecentActivityProvider interface {
	RecentActivity(ctx context.Context, orgID uuid.UUID, limit int) ([]audit.RecentActivityItem, error)
}

type Service struct {
	alerts         AlertProvider
	projects       ProjectsStatsProvider
	risks          RisksStatsProvider
	profile        ProfileSummaryProvider
	evidences      EvidencesStatsProvider
	recentActivity RecentActivityProvider
}

func NewService(
	projects ProjectsStatsProvider,
	risks RisksStatsProvider,
	profile ProfileSummaryProvider,
	evidences EvidencesStatsProvider,
	recentActivity RecentActivityProvider,
	alerts AlertProvider,
) *Service {
	return &Service{
		alerts:         alerts,
		projects:       projects,
		risks:          risks,
		profile:        profile,
		evidences:      evidences,
		recentActivity: recentActivity,
	}
}

func (s *Service) Summary(ctx context.Context, orgID uuid.UUID) (SummaryResponse, error) {
	projectsStats, err := s.projects.Stats(ctx, orgID)
	if err != nil {
		return SummaryResponse{}, err
	}
	risksStats, err := s.risks.Stats(ctx, orgID)
	if err != nil {
		return SummaryResponse{}, err
	}
	profileSummary, err := s.profile.Summary(ctx, orgID)
	if err != nil {
		return SummaryResponse{}, err
	}
	evidencesStats, err := s.evidences.Stats(ctx, orgID)
	if err != nil {
		return SummaryResponse{}, err
	}
	recentActivity, err := s.recentActivity.RecentActivity(ctx, orgID, recentActivityLimit)
	if err != nil {
		return SummaryResponse{}, err
	}

	alerts, err := s.alerts.Alerts(ctx, orgID)
	if err != nil {
		return SummaryResponse{}, err
	}
	return SummaryResponse{
		Alerts: alerts,
		Projects: ProjectsStats{
			Total:           projectsStats.Total,
			InProduction:    projectsStats.InProduction,
			UnderAssessment: projectsStats.UnderAssessment,
			HighCriticality: projectsStats.HighCriticality,
		},
		Risks: RisksStats{
			Total:          risksStats.Total,
			Critical:       risksStats.Critical,
			High:           risksStats.High,
			Medium:         risksStats.Medium,
			Low:            risksStats.Low,
			WithoutOwner:   risksStats.WithoutOwner,
			OverdueActions: risksStats.OverdueActions,
		},
		Profile: ProfileSummary{
			CurrentScore:       profileSummary.CurrentScore,
			TargetScore:        profileSummary.TargetScore,
			ProgressPercentage: profileSummary.ProgressPercentage,
			ScoresByFunction:   profileSummary.ScoresByFunction,
		},
		Evidences: EvidencesStats{
			Total:   evidencesStats.Total,
			Pending: evidencesStats.Pending,
			Expired: evidencesStats.Expired,
		},
		RecentActivity: toRecentActivity(recentActivity),
	}, nil
}

func toRecentActivity(items []audit.RecentActivityItem) []RecentActivity {
	if len(items) == 0 {
		return []RecentActivity{}
	}

	out := make([]RecentActivity, 0, len(items))
	for _, item := range items {
		out = append(out, RecentActivity{
			Action:     item.Action,
			EntityType: item.EntityType,
			EntityID:   item.EntityID,
			UserName:   item.UserName,
			At:         item.At,
		})
	}
	return out
}
