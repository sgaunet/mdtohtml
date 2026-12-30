// Package processor handles batch processing of markdown files
package processor

import (
	"fmt"
	"io"
	"path/filepath"
	"strings"
)

// BatchProcessor defines the interface for processing multiple files.
type BatchProcessor interface {
	// ProcessDirectory processes all matching files in a directory
	ProcessDirectory(dir string, options ProcessOptions) error
}

// DefaultOutputExt is the default extension applied when ProcessOptions.OutputExt is empty.
const DefaultOutputExt = ".html"

// ProcessOptions configures batch processing behavior.
type ProcessOptions struct {
	// OutputDir is the directory where converted files will be written
	OutputDir string

	// OutputTemplate sets the filename before the extension. It can contain
	// {name} for the input stem, {dir} for its parent directory name and
	// {date} for the local date of the batch (YYYY-MM-DD). An empty template
	// preserves the input stem. The relative directory stays the same.
	// {dir} is empty for a file directly in the filesystem root.
	//
	// ErrInvalidOutputTemplate is returned if it contains "/", "\", an unknown
	// variable or a stray brace.
	OutputTemplate string

	// Pattern is the file pattern to match, with the syntax of [filepath.Match].
	// Without a separator ("*.md"), it matches the name of the files: those of
	// the input directory, and with Recursive those of its subdirectories.
	// With a separator ("sub/*.md"), it matches their path relative to the input
	// directory. With Recursive, a "**" element matches any number of
	// directories, including none. It is case-sensitive on every file system.
	//
	// ErrInvalidPattern is returned if it is empty, malformed, absolute or
	// outside the input directory, or if it has a "**" element without Recursive.
	Pattern string

	// Patterns, when non-empty, replaces Pattern. Each pattern follows the
	// same rules. A file matching several patterns is processed only once.
	Patterns []string

	// Recursive determines if subdirectories should be processed
	Recursive bool

	// OutputExt is the extension applied to converted files (e.g., ".html", ".pdf").
	// Empty defaults to DefaultOutputExt.
	OutputExt string

	// Concurrency limits the number of files rendered at once. Values below
	// two convert one file at a time with the ConvertFile method of the
	// converter.
	//
	// Higher values never call ConvertFile: the processor calls Convert, and
	// writes the result itself. If the converter has a method
	// ConvertInput(input []byte, inputPath string) ([]byte, error), like the PDF
	// converter, it is called instead of Convert, with the path of the input
	// file. The method called must be safe for concurrent use.
	//
	// A type that wraps or embeds the PDF converter must define ConvertInput
	// itself. Otherwise a wrapper loses the relative images, and the Convert
	// method of an embedding type is not called.
	//
	// Writes and progress stay in plan order.
	Concurrency int

	// Protected lists other files that the batch must not overwrite, such as an
	// HTML template. ErrOutputCollision is returned, before converting anything,
	// if an output is one of them. Files that do not exist are ignored.
	Protected []string

	// Preview, when non-nil, receives the planned conversions instead of
	// creating directories or converting files.
	Preview io.Writer

	// Status receives conversion messages. It defaults to stdout. Use
	// io.Discard for a quiet batch. Preview output is independent of Status.
	Status io.Writer

	// OnProgress, when set, replaces per-file messages. It is called
	// before the first conversion (done == 0) and after each success.
	// The final summary still goes to Status.
	OnProgress func(done, total int)
}

// FileInfo represents information about a file to be processed.
type FileInfo struct {
	InputPath  string
	OutputPath string
}

// GetOutputPath calculates the output path for a given input file using the
// default ".html" extension. Use GetOutputPathExt to choose an extension.
func GetOutputPath(inputFile, inputDir, outputDir string) string {
	return GetOutputPathExt(inputFile, inputDir, outputDir, DefaultOutputExt)
}

// GetOutputPathExt is like GetOutputPath but applies the supplied extension
// (which must include the leading dot, e.g. ".pdf"). A dotfile without an
// extension keeps its whole name: ".gitignore" becomes ".gitignore.html".
func GetOutputPathExt(inputFile, inputDir, outputDir, ext string) string {
	relPath, err := filepath.Rel(inputDir, inputFile)
	if err != nil {
		relPath = filepath.Base(inputFile)
	}

	inputExt := filepath.Ext(relPath)
	if inputExt == filepath.Base(relPath) {
		// filepath.Ext returns the whole name of a dotfile like ".gitignore".
		inputExt = ""
	}

	return filepath.Join(outputDir, strings.TrimSuffix(relPath, inputExt)+ext)
}

// ValidateOutputPath checks that outputPath is within the outputDir.
func ValidateOutputPath(outputPath, outputDir string) error {
	absOutput, err := filepath.Abs(outputPath)
	if err != nil {
		return fmt.Errorf("%w: cannot resolve output path '%s': %w", ErrPathTraversal, outputPath, err)
	}

	absDir, err := filepath.Abs(outputDir)
	if err != nil {
		return fmt.Errorf("%w: cannot resolve output directory '%s': %w", ErrPathTraversal, outputDir, err)
	}

	// Not a prefix check: a root directory already ends with a separator.
	rel, err := filepath.Rel(absDir, absOutput)
	if err != nil || rel == "." || !filepath.IsLocal(rel) {
		return fmt.Errorf("%w: output path '%s' escapes output directory '%s'", ErrPathTraversal, outputPath, outputDir)
	}

	return nil
}
