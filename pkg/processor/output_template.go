package processor

import (
	"fmt"
	"path/filepath"
	"strings"
)

func validateOutputTemplate(tmpl string) error {
	if tmpl == "" {
		return nil
	}
	if strings.ContainsAny(tmpl, `/\`) {
		return fmt.Errorf("%w '%s': use a filename without directories", ErrInvalidOutputTemplate, tmpl)
	}
	if strings.ContainsAny(expandTemplate(tmpl, "", "", ""), "{}") {
		return fmt.Errorf("%w '%s': use {name}, {dir} or {date}", ErrInvalidOutputTemplate, tmpl)
	}
	return nil
}

// expandTemplate substitutes in one pass so braces in an input name remain literal.
func expandTemplate(tmpl, name, dir, date string) string {
	return strings.NewReplacer("{name}", name, "{dir}", dir, "{date}", date).Replace(tmpl)
}

func outputPath(file, inputDir string, options ProcessOptions, date string) (string, error) {
	output := GetOutputPathExt(file, inputDir, options.OutputDir, options.OutputExt)
	if options.OutputTemplate == "" {
		return output, nil
	}

	// Resolve the parent name even for a file matched from the current directory.
	parent, err := filepath.Abs(filepath.Dir(file))
	if err != nil {
		return "", fmt.Errorf("resolving parent directory of '%s': %w", file, err)
	}
	dir := filepath.Base(parent)
	if dir == string(filepath.Separator) {
		dir = "" // The filesystem root has no name.
	}
	stem := strings.TrimSuffix(filepath.Base(output), options.OutputExt)
	name := expandTemplate(options.OutputTemplate, stem, dir, date)
	return filepath.Join(filepath.Dir(output), name+options.OutputExt), nil
}
