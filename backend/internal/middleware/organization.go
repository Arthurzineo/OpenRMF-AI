package middleware

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/auth"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/organizations"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/server"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/validate"
)

const organizationHeader = "X-Organization-ID"

type MembershipLookup interface {
	LookupRole(ctx context.Context, orgID, userID uuid.UUID) (string, error)
}

func RequireOrganization(lookup MembershipLookup) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			userID, ok := auth.UserIDFrom(r.Context())
			if !ok || lookup == nil {
				server.WriteInternal(w)
				return
			}

			header := strings.TrimSpace(r.Header.Get(organizationHeader))
			if header == "" {
				writeOrganizationValidationError(w, "organization id is required")
				return
			}

			if err := validate.UUID(header); err != nil {
				writeOrganizationValidationError(w, "organization id must be a valid UUID")
				return
			}
			orgID, _ := uuid.Parse(header)

			role, err := lookup.LookupRole(r.Context(), orgID, userID)
			if err != nil {
				if errors.Is(err, organizations.ErrNotFound) {
					server.WriteForbidden(w, "organization access denied")
					return
				}
				server.WriteInternal(w)
				return
			}

			ctx := auth.WithOrganizationID(r.Context(), orgID)
			ctx = organizations.WithOrganizationID(ctx, orgID)
			ctx = organizations.WithRole(ctx, role)
			ctx = organizations.WithActorID(ctx, userID)
			ctx = auth.WithRole(ctx, role)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func writeOrganizationValidationError(w http.ResponseWriter, message string) {
	server.WriteError(w, http.StatusBadRequest, server.CodeValidation, message, nil)
}
