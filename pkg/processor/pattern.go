package processor

import (
	"fmt"
	"path/filepath"
	"strings"
)

// anyDirs is the pattern element that matches any number of directories.
const anyDirs = "**"

// validatedPatterns resolves the single-pattern fallback and checks the whole
// batch before any output directory is created.
func (o ProcessOptions) validatedPatterns() ([]string, error) {
	patterns := o.Patterns
	if len(patterns) == 0 {
		patterns = []string{o.Pattern}
	}
	for _, pattern := range patterns {
		if err := validatePattern(pattern, o.Recursive); err != nil {
			return nil, err
		}
	}
	return patterns, nil
}

// validatePattern checks a pattern before it is used. It returns
// [ErrInvalidPattern] for a pattern that cannot match any file of the input
// directory, instead of letting the batch find nothing.
func validatePattern(pattern string, recursive bool) error {
	if pattern == "" {
		return fmt.Errorf("%w: the pattern is empty", ErrInvalidPattern)
	}
	if !filepath.IsLocal(pattern) {
		return fmt.Errorf("%w '%s': it must stay inside the input directory", ErrInvalidPattern, pattern)
	}
	for _, element := range splitPath(filepath.Clean(pattern)) {
		if _, err := filepath.Match(element, ""); err != nil {
			return fmt.Errorf("%w '%s': %w", ErrInvalidPattern, pattern, err)
		}
		if element == anyDirs && !recursive {
			return fmt.Errorf("%w '%s': '%s' requires the recursive mode", ErrInvalidPattern, pattern, anyDirs)
		}
	}
	return nil
}

// splitPath returns the elements of a path or of a pattern.
func splitPath(path string) []string {
	return strings.Split(filepath.ToSlash(path), "/")
}

// matchPath reports whether the elements of a path match those of a pattern
// accepted by validatePattern.
func matchPath(pattern, path []string) bool {
	if len(pattern) == 0 {
		return len(path) == 0
	}
	if pattern[0] == anyDirs {
		for skipped := range len(path) + 1 {
			if matchPath(pattern[1:], path[skipped:]) {
				return true
			}
		}
		return false
	}
	if len(path) == 0 {
		return false
	}
	// The only possible error is a malformed pattern.
	matched, err := filepath.Match(pattern[0], path[0])
	return err == nil && matched && matchPath(pattern[1:], path[1:])
}

// escapeGlob returns a pattern for [filepath.Glob] that only matches path
// itself. It uses character classes because Windows has no escape character:
// the backslash is a separator there.
func escapeGlob(path string) string {
	if filepath.Separator != '\\' {
		path = strings.ReplaceAll(path, `\`, `\\`)
	}
	return strings.NewReplacer("*", "[*]", "?", "[?]", "[", "[[]").Replace(path)
}
