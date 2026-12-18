package organizations

import (
	"context"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

type slugRepository interface {
	SlugExists(ctx context.Context, slug string) (bool, error)
}

type Service struct {
	orgRepo     slugRepository
	membersRepo *MembersRepository
	pool        *pgxpool.Pool
}

func NewService(orgRepo *Repository, membersRepo *MembersRepository, pool *pgxpool.Pool) *Service {
	return &Service{orgRepo: orgRepo, membersRepo: membersRepo, pool: pool}
}

func (s *Service) GenerateSlug(name string) string {
	var b strings.Builder
	lastHyphen := false

	for _, r := range strings.ToLower(name) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			if b.Len() < 64 {
				b.WriteRune(r)
			}
			lastHyphen = false
			continue
		}

		if b.Len() > 0 && !lastHyphen && b.Len() < 64 {
			b.WriteByte('-')
			lastHyphen = true
		}
	}

	slug := strings.Trim(b.String(), "-")
	if slug == "" {
		return "org"
	}
	return slug
}

func (s *Service) EnsureUniqueSlug(ctx context.Context, base string) (string, error) {
	if base == "" {
		base = "org"
	}

	for i := 1; ; i++ {
		candidate := base
		if i > 1 {
			suffix := "-" + strconv.Itoa(i)
			prefix := base
			if len(prefix)+len(suffix) > 64 {
				prefix = strings.Trim(prefix[:64-len(suffix)], "-")
				if prefix == "" {
					prefix = "org"
				}
			}
			candidate = prefix + suffix
		}

		exists, err := s.orgRepo.SlugExists(ctx, candidate)
		if err != nil {
			return "", err
		}
		if !exists {
			return candidate, nil
		}
	}
}
