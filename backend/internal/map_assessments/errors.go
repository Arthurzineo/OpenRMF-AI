package map_assessments

import "errors"

var ErrInvalid = errors.New("invalid map assessment request")
var ErrNotFound = errors.New("map assessment not found")
var ErrForbiddenOwnership = errors.New("map assessment ownership forbidden")
var ErrProjectRetired = errors.New("retired project map is read-only")
