package auth

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/organizations"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/users"
)

type Service struct {
	enterprise   *enterpriseLogin
	reviewMailer func(context.Context, string, string, string) error
	mailer       func(context.Context, string, string) error
	usersService *users.Service
	orgService   *organizations.Service
	orgRepo      organizationRepository
	membersRepo  *organizations.MembersRepository
	profileSeed  profileSeeder
	pool         *pgxpool.Pool
	issuer       *Issuer
	cookieSecure bool
}

type organizationRepository interface {
	CreateInTx(ctx context.Context, tx pgx.Tx, name, slug *string, description *string) (*organizations.Organization, error)
	GetByUser(ctx context.Context, userID uuid.UUID) ([]organizations.OrgWithRole, error)
}

type profileSeeder interface {
	SeedDefaultsInTx(ctx context.Context, tx pgx.Tx, orgID uuid.UUID) error
}

type RegisterResult struct {
	User         *users.User
	Organization *organizations.Organization
	Token        string
	ExpiresIn    int
}

type LoginResult struct {
	Token         string
	ExpiresIn     int
	User          *users.User
	Organizations []organizations.OrgWithRole
}

type MeResult struct {
	User          *users.User
	Organizations []organizations.OrgWithRole
}

func NewService(
	usersService *users.Service,
	orgService *organizations.Service,
	orgRepo organizationRepository,
	membersRepo *organizations.MembersRepository,
	profileSeed profileSeeder,
	pool *pgxpool.Pool,
	issuer *Issuer,
) *Service {
	return &Service{
		usersService: usersService,
		orgService:   orgService,
		orgRepo:      orgRepo,
		membersRepo:  membersRepo,
		profileSeed:  profileSeed,
		pool:         pool,
		issuer:       issuer,
	}
}

func (s *Service) SetCookieSecure(secure bool) {
	s.cookieSecure = secure
}

func (s *Service) CookieSecure() bool {
	return s.cookieSecure
}

func (s *Service) TokenTTLSeconds() int {
	if s.issuer == nil {
		return 3600
	}
	return int(s.issuer.ttl.Seconds())
}

func (s *Service) Register(ctx context.Context, name, email, password, organizationName string) (*RegisterResult, error) {
	name, email, err := s.usersService.ValidateRegistrationInput(name, email, password)
	if err != nil {
		return nil, err
	}

	organizationName = strings.TrimSpace(organizationName)
	if organizationName == "" {
		return nil, ErrOrganizationNameRequired
	}

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	user, err := s.usersService.RegisterInTx(ctx, tx, name, email, password)
	if err != nil {
		if errors.Is(err, users.ErrEmailTaken) {
			// RegisterInTx hashes the supplied password before the insert, so
			// the duplicate-email path still pays comparable bcrypt cost.
			return nil, ErrEmailTaken
		}
		return nil, err
	}

	baseSlug := s.orgService.GenerateSlug(organizationName)
	slug, err := s.orgService.EnsureUniqueSlug(ctx, baseSlug)
	if err != nil {
		return nil, err
	}

	orgName := organizationName
	orgSlug := slug
	org, err := s.orgRepo.CreateInTx(ctx, tx, &orgName, &orgSlug, nil)
	if err != nil {
		return nil, err
	}

	if err := s.membersRepo.AddMemberInTx(ctx, tx, org.ID, user.ID, "admin"); err != nil {
		return nil, err
	}

	if s.profileSeed != nil {
		if err := s.profileSeed.SeedDefaultsInTx(ctx, tx, org.ID); err != nil {
			return nil, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	token, err := s.issuer.signVersion(user.ID, user.SessionVersion)
	if err != nil {
		return nil, err
	}

	return &RegisterResult{
		User:         user,
		Organization: org,
		Token:        token,
		ExpiresIn:    s.TokenTTLSeconds(),
	}, nil
}

func (s *Service) Login(ctx context.Context, email, password string) (*LoginResult, error) {
	user, err := s.usersService.Authenticate(ctx, email, password)
	if err != nil {
		return nil, err
	}

	orgs, err := s.orgRepo.GetByUser(ctx, user.ID)
	if err != nil {
		return nil, err
	}

	token, err := s.issuer.signVersion(user.ID, user.SessionVersion)
	if err != nil {
		return nil, err
	}

	return &LoginResult{
		Token:         token,
		ExpiresIn:     s.TokenTTLSeconds(),
		User:          user,
		Organizations: orgs,
	}, nil
}

func (s *Service) Me(ctx context.Context, userID uuid.UUID) (*MeResult, error) {
	user, err := s.usersService.GetByID(ctx, userID)
	if err != nil {
		return nil, err
	}

	if !user.IsActive {
		return nil, users.ErrInactive
	}

	orgs, err := s.orgRepo.GetByUser(ctx, user.ID)
	if err != nil {
		return nil, err
	}

	return &MeResult{
		User:          user,
		Organizations: orgs,
	}, nil
}

func (s *Service) SessionActive(ctx context.Context, id uuid.UUID, version int64) (bool, error) {
	var valid bool
	err := s.pool.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM users WHERE id=$1 AND is_active AND session_version=$2)", id, version).Scan(&valid)
	return valid, err
}
func (s *Service) revokeSessions(ctx context.Context, id uuid.UUID) error {
	_, err := s.pool.Exec(ctx, "UPDATE users SET session_version=session_version+1, verification_digest=NULL WHERE id=$1", id)
	return err
}
