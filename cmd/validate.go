package cmd

import (
	"errors"
	"fmt"

	"github.com/sgaunet/mdtohtml/pkg/converter"
	"github.com/sgaunet/mdtohtml/pkg/validator"
	"github.com/spf13/cobra"
)

var validateCmd = &cobra.Command{
	Use:   "validate [input.md]...",
	Short: "Validate Markdown syntax without converting",
	Long: `Validate Markdown syntax without generating output.
This checks if the files can be parsed successfully by the Goldmark processor.
All files are checked, even after a failure.`,
	Args: cobra.MinimumNArgs(1),
	RunE: validateMarkdown,
	Example: `  mdtohtml validate README.md
  mdtohtml validate README.md document.md`,
}

func init() {
	rootCmd.AddCommand(validateCmd)

	validateCmd.Flags().BoolVar(&smartypants, "smartypants", true,
		`Convert quotes to curly quotes, -- to en/em-dash, ... to ellipsis`)
	validateCmd.Flags().BoolVar(&latexdashes, "latexdashes", true,
		`LaTeX-style dashes: --- for em-dash, -- for en-dash (requires --smartypants)`)
	validateCmd.Flags().BoolVar(&fractions, "fractions", true,
		`Convert fractions: 1/2 to ½, 1/4 to ¼, 3/4 to ¾`)
}

func validateMarkdown(cmd *cobra.Command, args []string) error {
	// Create converter with options
	options := converter.Options{
		SmartPunctuation: smartypants,
		LaTeXDashes:      latexdashes,
		Fractions:        fractions,
	}

	conv := converter.NewGoldmarkConverter(options)
	val := validator.NewGoldmarkValidator(conv)

	// Check all files, to report every failure at once.
	var errs []error
	for _, path := range args {
		if err := validateMarkdownFile(val, path); err != nil {
			errs = append(errs, err)
			continue
		}
		_, _ = fmt.Fprintf(cmd.OutOrStdout(), "✓ %s is valid Markdown\n", path)
	}
	return errors.Join(errs...)
}

func validateMarkdownFile(val validator.Validator, path string) error {
	if err := validateInputFile(path); err != nil {
		return err
	}
	if err := val.ValidateFile(path); err != nil {
		return fmt.Errorf("validation failed for %s: %w", path, err)
	}
	return nil
}
