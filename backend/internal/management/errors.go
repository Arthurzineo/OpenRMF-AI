package management

import "errors"

var ErrInvalid = errors.New("invalid management action request")
var ErrNotFound = errors.New("management action not found")
var ErrInvalidStatusTransition = errors.New("invalid status transition")
var ErrForbiddenCloseAction = errors.New("closing management action requires admin role or action owner")
