package htmldoc

import "errors"

// ErrInvalidTemplate is returned when a custom template cannot produce a page.
var ErrInvalidTemplate = errors.New("invalid HTML template")
