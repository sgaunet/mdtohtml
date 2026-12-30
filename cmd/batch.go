package cmd

import (
	"errors"
	"fmt"
	"io"

	"github.com/sgaunet/mdtohtml/pkg/converter"
	"github.com/sgaunet/mdtohtml/pkg/processor"
	"github.com/spf13/cobra"
)

var (
	outputDir      string
	outputTemplate string
	concurrency    int
	patterns       []string
	recursive      bool
	dryRun         bool
	progress       bool
	quiet          bool
)

var errInvalidConcurrency = errors.New("--concurrency must be at least 1")

var batchCmd = &cobra.Command{
	Use:   "batch [input-dir]",
	Short: "Convert multiple Markdown files to HTML",
	Long: `Convert multiple Markdown files to HTML with GitHub-style CSS.
By default, processes all *.md files in the specified directory.`,
	Args: cobra.MatchAll(cobra.ExactArgs(1), func(_ *cobra.Command, _ []string) error {
		if concurrency < 1 {
			return errInvalidConcurrency
		}
		return nil
	}),
	RunE: batchConvert,
	Example: `  mdtohtml batch ./docs --out-dir ./html
  mdtohtml batch ./docs --pattern "*.markdown" --out-dir ./public
  mdtohtml batch ./docs -p "*.md" -p "*.markdown" --out-dir ./public
  mdtohtml batch ./docs --recursive --out-dir ./output
  mdtohtml batch ./docs --recursive --pattern "guides/**/*.md" --out-dir ./output
  mdtohtml batch ./docs --recursive --out-dir ./output --output-template "{dir}-{name}"`,
}

func init() {
	rootCmd.AddCommand(batchCmd)

	batchCmd.Flags().StringVarP(&outputDir, "out-dir", "o", ".", "Output directory for HTML files")
	batchCmd.Flags().IntVar(&concurrency, "concurrency", 1, "Maximum number of files to render at once")
	batchCmd.Flags().StringVar(&outputTemplate, "output-template", "",
		"Output filename before the extension, with {name}, {dir} and {date}")
	batchCmd.Flags().StringArrayVarP(&patterns, "pattern", "p", nil,
		`File pattern to match (default "*.md"); repeat to match any pattern. A "/" selects relative paths`)
	batchCmd.Flags().BoolVarP(&recursive, "recursive", "r", false, "Process directories recursively")
	batchCmd.Flags().BoolVar(&dryRun, "dry-run", false, "Preview input and output paths without writing files")
	batchCmd.Flags().BoolVar(&progress, "progress", false, "Update a done/total count after each successful conversion")
	batchCmd.Flags().BoolVarP(&quiet, "quiet", "q", false, "Suppress conversion status messages")
	batchCmd.MarkFlagsMutuallyExclusive("progress", "quiet")
	batchCmd.Flags().BoolVar(&smartypants, "smartypants", true,
		`Convert quotes to curly quotes, -- to en/em-dash, ... to ellipsis`)
	batchCmd.Flags().BoolVar(&latexdashes, "latexdashes", true,
		`LaTeX-style dashes: --- for em-dash, -- for en-dash (requires --smartypants)`)
	batchCmd.Flags().BoolVar(&fractions, "fractions", true,
		`Convert fractions: 1/2 to ½, 1/4 to ¼, 3/4 to ¾`)
	batchCmd.Flags().BoolVar(&safeMode, "safe-mode", false, "Disable raw HTML pass-through to prevent XSS")
	batchCmd.Flags().StringVar(&cssFile, "css-file", "", "Path to a CSS file to use instead of the default GitHub CSS")
	batchCmd.Flags().StringVar(&cssURL, "css-url", "", "URL to fetch CSS from instead of the default GitHub CSS")
	batchCmd.Flags().StringVar(&additionalCSSFile, "additional-css", "", "Path to a CSS file to append to the default CSS")
	batchCmd.Flags().BoolVar(&noCSS, "no-css", false, "Disable CSS injection entirely")
	batchCmd.Flags().StringVar(&templateFile, "template", "",
		"Path to an HTML template to use instead of the default page, with {{.Title}}, {{.Content}} and {{.CSS}}")
	batchCmd.Flags().StringVar(&outputFormat, "format", formatHTML,
		`Output format: "html" or "pdf"`)
	batchCmd.Flags().StringVar(&pageSize, "page-size", "A4",
		`PDF page size when --format=pdf: A4, Letter, Legal, A3, A5, Tabloid`)
	batchCmd.Flags().StringVar(&marginFlag, "margin", defaultMarginFlag,
		`PDF page margin (units: pt, in, cm, mm; bare numbers = pt)`)
}

func batchPageOptions() (pageOptions, error) {
	if dryRun {
		// Check flag conflicts without opening files or fetching remote CSS.
		return pageOptions{}, validateCSSFlags(cssFile, cssURL, noCSS)
	}
	return resolvePageOptions()
}

func batchConvert(cmd *cobra.Command, args []string) error {
	inputDir := args[0]

	if err := validateInputDir(inputDir); err != nil {
		return err
	}

	page, err := batchPageOptions()
	if err != nil {
		return err
	}

	// Create converter with options
	options := converter.Options{
		SmartPunctuation: smartypants,
		LaTeXDashes:      latexdashes,
		Fractions:        fractions,
		SafeMode:         safeMode,
		CSSSource:        page.cssSource,
		AdditionalCSS:    page.additionalCSS,
		NoCSS:            page.noCSS,
		Template:         page.template,
	}

	format, err := resolveFormat(outputFormat, "")
	if err != nil {
		return err
	}

	var missing missingImages
	conv, err := buildConverter(options, format, pageSize, marginFlag, &missing)
	if err != nil {
		return err
	}
	defer missing.report(cmd.ErrOrStderr()) // after the progress count
	proc := processor.NewFileProcessor(conv)

	processOptions := processor.ProcessOptions{
		OutputDir:      outputDir,
		OutputTemplate: outputTemplate,
		Concurrency:    concurrency,
		Pattern:        "*.md",
		Patterns:       patterns,
		Recursive:      recursive,
		OutputExt:      extForFormat(format),
		Status:         cmd.OutOrStdout(),
		Protected:      []string{templateFile}, // ignored if empty
	}
	if progress {
		counter := newBatchProgress(processOptions.Status)
		processOptions.OnProgress = counter.update
		defer counter.finish()
	}
	if quiet {
		processOptions.Status = io.Discard
	}
	if dryRun {
		processOptions.Preview = cmd.OutOrStdout()
	}

	if err := proc.ProcessDirectory(inputDir, processOptions); err != nil {
		return fmt.Errorf("batch processing failed for directory '%s': %w", inputDir, err)
	}
	return nil
}
