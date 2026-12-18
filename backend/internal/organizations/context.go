package organizations

import (
	"context"

	"github.com/google/uuid"
)

type ctxKey struct {
	name string
}

var organizationIDKey = ctxKey{"organization_id"}
var organizationRoleKey = ctxKey{"organization_role"}
var actorIDKey = ctxKey{"actor_user_id"}

func OrgIDFrom(ctx context.Context) (uuid.UUID, bool) {
	orgID, ok := ctx.Value(organizationIDKey).(uuid.UUID)
	return orgID, ok
}

func WithOrganizationID(ctx context.Context, id uuid.UUID) context.Context {
	return context.WithValue(ctx, organizationIDKey, id)
}

func RoleFrom(ctx context.Context) (string, bool) {
	role, ok := ctx.Value(organizationRoleKey).(string)
	return role, ok
}

func WithRole(ctx context.Context, role string) context.Context {
	return context.WithValue(ctx, organizationRoleKey, role)
}

// ActorIDFrom is set only after the JWT and membership checks have succeeded.
func ActorIDFrom(ctx context.Context) (uuid.UUID, bool) {
	id, ok := ctx.Value(actorIDKey).(uuid.UUID)
	return id, ok
}

func WithActorID(ctx context.Context, id uuid.UUID) context.Context {
	return context.WithValue(ctx, actorIDKey, id)
}
