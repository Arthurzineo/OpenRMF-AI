package evidences

import "errors"

var ErrInvalid = errors.New("invalid evidence request")
var ErrNotFound = errors.New("evidence not found")
var ErrUnknownRelatedEntity = errors.New("unknown related entity type")
var ErrRelatedEntityTypeUnsupported = errors.New("related entity type unsupported")
var ErrFileOrURLRequired = errors.New("file_path or url is required")
var ErrUnsupportedMediaType = errors.New("unsupported evidence media type")
var ErrFileTooLarge = errors.New("evidence file too large")
var ErrInvalidURL = errors.New("invalid evidence url")
var ErrInvalidURLScheme = errors.New("invalid evidence url scheme")
var ErrInvalidFilename = errors.New("invalid evidence filename")
var ErrInvalidReviewStatusTransition = errors.New("invalid review status transition")
var ErrForbiddenReviewDecision = errors.New("changing evidence review status requires admin or ai_governance_manager role")
var ErrForbiddenDelete = errors.New("deleting evidence requires admin or ai_governance_manager role")
