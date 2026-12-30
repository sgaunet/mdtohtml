package processor

import "errors"

var (
	// ErrDirectoryNotExist is returned when a directory does not exist.
	ErrDirectoryNotExist = errors.New("directory does not exist")
	// ErrInvalidPattern is returned when a glob pattern is malformed.
	ErrInvalidPattern = errors.New("invalid file pattern")
	// ErrInvalidOutputTemplate is returned when an output template contains a
	// path separator, an unknown variable or a stray brace.
	ErrInvalidOutputTemplate = errors.New("invalid output template")
	// ErrPathTraversal is returned when an output path escapes the output directory.
	ErrPathTraversal = errors.New("path traversal detected")
	// ErrOutputCollision is returned when converting a file would overwrite
	// another input of the same batch, the result of another conversion or a
	// protected file.
	ErrOutputCollision = errors.New("output collision")
)
