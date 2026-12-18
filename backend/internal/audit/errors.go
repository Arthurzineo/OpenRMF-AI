package audit

import "errors"

var ErrMissingOrganizationID = errors.New("audit organization_id missing from context")
var ErrRecorderNotConfigured = errors.New("audit recorder is not configured")
