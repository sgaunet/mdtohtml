package cmd

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/sgaunet/mdtohtml/pkg/converter"
	"github.com/sgaunet/mdtohtml/pkg/validator"
	"github.com/spf13/cobra"
)

var (
	strict bool
	// reportFormat is the --format of this command. It does not share outputFormat
	// with the other commands: its default would be an invalid value for them.
	reportFormat string
)

// errProblemsFound is returned with --strict when a file has problems.
var errProblemsFound = errors.New("problems found")

var validateCmd = &cobra.Command{
	Use:   "validate [input.md]...",
	Short: "Check Markdown files without converting",
	Long: `Check Markdown files without generating output.
This reports the parts that are probably not rendered as intended, with their
line and column: code fences that are not closed, references and footnotes
without a definition, broken anchors, missing images, empty links, table rows
with too many cells, and headings without a space after the #.

These problems are warnings, unless --strict is set. A file that cannot be read
is always an error. All files are checked, even after a failure.`,
	Args: cobra.MinimumNArgs(1),
	RunE: validateMarkdown,
	Example: `  mdtohtml validate README.md
  mdtohtml validate README.md document.md
  mdtohtml validate --strict README.md
  mdtohtml validate --format json README.md`,
}

func init() {
	rootCmd.AddCommand(validateCmd)

	validateCmd.Flags().BoolVar(&strict, "strict", false, "Fail if a file has problems")
	validateCmd.Flags().StringVar(&reportFormat, "format", formatText, `Report format: "text" or "json"`)
	validateCmd.Flags().BoolVar(&smartypants, "smartypants", true,
		`Convert quotes to curly quotes, -- to en/em-dash, ... to ellipsis`)
	validateCmd.Flags().BoolVar(&latexdashes, "latexdashes", true,
		`LaTeX-style dashes: --- for em-dash, -- for en-dash (requires --smartypants)`)
	validateCmd.Flags().BoolVar(&fractions, "fractions", true,
		`Convert fractions: 1/2 to ½, 1/4 to ¼, 3/4 to ¾`)
}

func validateMarkdown(cmd *cobra.Command, args []string) error {
	writeReport, err := resolveReportFormat(reportFormat)
	if err != nil {
		return err
	}

	// Create converter with options
	options := converter.Options{
		SmartPunctuation: smartypants,
		LaTeXDashes:      latexdashes,
		Fractions:        fractions,
	}

	conv := converter.NewGoldmarkConverter(options)
	val := validator.NewGoldmarkValidator(conv)
	linter := validator.NewLinter(conv.Parser())

	// Check all files, to report every failure at once.
	var errs []error
	withProblems := 0
	result := validationReport{Files: make([]fileReport, 0, len(args))}
	for _, path := range args {
		file := fileReport{Path: path, Problems: []validator.Problem{}}
		problems, err := validateMarkdownFile(val, linter, path)
		if err != nil {
			errs = append(errs, err)
			file.Error = err.Error()
		} else {
			file.Problems = problems
		}
		if len(problems) > 0 {
			withProblems++
		}
		result.Files = append(result.Files, file)
	}

	if err := writeReport(cmd.OutOrStdout(), result); err != nil {
		errs = append(errs, fmt.Errorf("cannot write the report: %w", err))
	}
	if strict && withProblems > 0 {
		errs = append(errs, fmt.Errorf("%w in %s", errProblemsFound, plural(withProblems, "file")))
	}
	return errors.Join(errs...)
}

// validateMarkdownFile returns the problems of a file, or an error if it cannot
// be checked.
func validateMarkdownFile(
	val validator.Validator, linter *validator.Linter, path string,
) ([]validator.Problem, error) {
	if err := validateInputFile(path); err != nil {
		return nil, err
	}
	// The file is only read once, as it can be a pipe.
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("validation failed for %s: %w", path, err)
	}
	if err := val.Validate(content); err != nil {
		return nil, fmt.Errorf("validation failed for %s: %w", path, err)
	}
	return linter.Lint(content, filepath.Dir(path)), nil
}
