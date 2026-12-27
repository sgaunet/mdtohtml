package converter

import "errors"

// ErrSameFile is returned when a conversion would overwrite its own input.
var ErrSameFile = errors.New("input and output are the same file")
