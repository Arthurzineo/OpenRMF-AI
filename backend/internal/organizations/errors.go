package organizations

import "errors"

var (
	ErrNotFound       = errors.New("organization not found")
	ErrMemberExists   = errors.New("organization member already exists")
	ErrLastAdmin      = errors.New("cannot remove or demote the last organization admin")
	ErrInvalidRole    = errors.New("invalid organization role")
	ErrInvalidRequest = errors.New("invalid organization request")
)
