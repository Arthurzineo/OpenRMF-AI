package reports

import "errors"

var ErrInvalid = errors.New("invalid report request")
var ErrNotFound = errors.New("report not found")
var ErrIncompleteReport = errors.New("report source changed or exceeds the supported page size")
