package organizational_profile

import "errors"

var ErrInvalid = errors.New("invalid organizational profile request")
var ErrNotFound = errors.New("profile item not found")
