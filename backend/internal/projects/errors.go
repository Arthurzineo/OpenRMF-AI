package projects

import "errors"

var ErrInvalid = errors.New("invalid project request")
var ErrNotFound = errors.New("project not found")
var ErrForbiddenOwnership = errors.New("project ownership forbidden")
var ErrRetirementNotReady = errors.New("project retirement is not ready for this transition")
var ErrActiveSuppliers = errors.New("active supplier relationships block retirement")
var ErrProjectDeletionBlocked = errors.New("active or retired project deletion is blocked")
