package processor

import (
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/sgaunet/mdtohtml/pkg/converter"
)

// FileProcessor implements BatchProcessor for file system operations.
type FileProcessor struct {
	converter converter.Converter
}

// NewFileProcessor creates a new file processor with the given converter.
func NewFileProcessor(conv converter.Converter) *FileProcessor {
	return &FileProcessor{
		converter: conv,
	}
}

// ProcessDirectory processes all matching files in a directory. If
// options.Preview is set, it only lists the planned conversions there.
func (p *FileProcessor) ProcessDirectory(dir string, options ProcessOptions) error {
	// Validate input directory
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		return fmt.Errorf("%w: %s", ErrDirectoryNotExist, dir)
	}

	patterns, err := options.validatedPatterns()
	if err != nil {
		return err
	}

	if err := validateOutputTemplate(options.OutputTemplate); err != nil {
		return err
	}

	if err := prepareOutputDir(options); err != nil {
		return err
	}

	// Find files to process
	files, err := p.findFiles(dir, patterns, options.Recursive)
	if err != nil {
		return fmt.Errorf("error finding files matching '%s' in '%s': %w", strings.Join(patterns, "', '"), dir, err)
	}

	// Check every output path before writing anything
	plan, err := planConversions(files, dir, options)
	if err != nil {
		return fmt.Errorf("batch processing '%s': %w", dir, err)
	}

	if options.Preview != nil {
		return previewFiles(options.Preview, plan)
	}
	if len(files) == 0 {
		options.logger().Printf("No files matching pattern '%s' found in '%s'", strings.Join(patterns, "', '"), dir)
		return nil
	}

	if err := p.convertFiles(plan, options); err != nil {
		return fmt.Errorf("batch processing '%s': %w", dir, err)
	}
	return nil
}

func (o ProcessOptions) logger() *log.Logger {
	if o.Status == nil {
		o.Status = os.Stdout
	}
	return log.New(o.Status, "", 0)
}

// prepareOutputDir creates the output directory, except for a preview.
func prepareOutputDir(options ProcessOptions) error {
	if options.Preview != nil {
		return nil
	}

	const defaultDirMode = 0755
	if err := os.MkdirAll(options.OutputDir, defaultDirMode); err != nil {
		if os.IsPermission(err) {
			return fmt.Errorf("permission denied creating output directory '%s': %w", options.OutputDir, err)
		}
		return fmt.Errorf("error creating output directory '%s': %w", options.OutputDir, err)
	}
	return nil
}

// previewFiles writes the planned conversions to w. It also reports a file that
// would be written onto itself: planConversions leaves that to the converter,
// which a preview does not call.
func previewFiles(w io.Writer, plan []FileInfo) error {
	if _, err := fmt.Fprintf(w, "Dry run: %d matched\n", len(plan)); err != nil {
		return fmt.Errorf("writing preview: %w", err)
	}
	for _, f := range plan {
		if err := converter.CheckOutputPath(f.InputPath, f.OutputPath); err != nil {
			return fmt.Errorf("previewing '%s': %w", f.InputPath, err)
		}
		if _, err := fmt.Fprintf(w, "%s -> %s\n", f.InputPath, f.OutputPath); err != nil {
			return fmt.Errorf("writing preview: %w", err)
		}
	}
	return nil
}

// findFiles returns each file matching any pattern once. It leaves out directories
// and links to directories, whose name can match too.
func (p *FileProcessor) findFiles(dir string, patterns []string, recursive bool) ([]string, error) {
	if recursive {
		files, err := p.findFilesRecursive(dir, patterns)
		return slices.DeleteFunc(files, isDirectory), err
	}
	var files []string
	for _, pattern := range patterns {
		files = append(files, matchEntries(dir, splitPath(filepath.Clean(pattern)))...)
	}
	if len(patterns) > 1 {
		slices.Sort(files)
		files = slices.Compact(files)
	}
	return slices.DeleteFunc(files, isDirectory), nil
}

// matchEntries returns the paths below dir matching the elements of a pattern
// accepted by validatePattern. Unlike [filepath.Glob], it compares every element
// with the names in the directory, even without wildcards: a case-insensitive
// file system would otherwise find "README.md" as "readme.md" too.
// It ignores directories that cannot be read, like Glob.
func matchEntries(dir string, pattern []string) []string {
	entries, _ := os.ReadDir(dir)
	var paths []string
	for _, entry := range entries {
		if matched, err := filepath.Match(pattern[0], entry.Name()); err != nil || !matched {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		if len(pattern) == 1 {
			paths = append(paths, path)
		} else {
			paths = append(paths, matchEntries(path, pattern[1:])...)
		}
	}
	return paths
}

// isDirectory reports whether path is a directory or a link to one. It is false
// for a path that cannot be read, such as a broken link: the converter reports
// the error.
func isDirectory(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// walkRoot returns the path to walk to find the files of dir. If dir is a link,
// [filepath.WalkDir] only enters it with a trailing separator. The paths it
// finds still start with dir, not with the target of the link.
func walkRoot(dir string) string {
	if info, err := os.Lstat(dir); err == nil && !info.IsDir() {
		return dir + string(filepath.Separator)
	}
	return dir
}

// findFilesRecursive matches all patterns in a single walk. A pattern without
// a separator matches at any depth.
func (p *FileProcessor) findFilesRecursive(dir string, patterns []string) ([]string, error) {
	globs := make([][]string, 0, len(patterns))
	for _, pattern := range patterns {
		elements := splitPath(filepath.Clean(pattern))
		if len(elements) == 1 {
			elements = []string{anyDirs, elements[0]}
		}
		globs = append(globs, elements)
	}

	var files []string
	err := filepath.WalkDir(walkRoot(dir), func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		relPath, relErr := filepath.Rel(dir, path)
		if relErr != nil {
			return fmt.Errorf("error locating '%s': %w", path, relErr)
		}
		elements := splitPath(relPath)
		for _, glob := range globs {
			if matchPath(glob, elements) {
				files = append(files, path)
				break
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("error walking directory '%s': %w", dir, err)
	}
	return files, nil
}

// convertFiles converts the planned files in order. Two different output paths
// can still lead to the same file, which is only known once it is written: this
// stops before the second conversion replaces the result of the first.
func (p *FileProcessor) convertFiles(plan []FileInfo, options ProcessOptions) error {
	status := options.logger()
	detail := status
	if options.OnProgress != nil {
		detail = log.New(io.Discard, "", 0)
		options.OnProgress(0, len(plan))
	} else {
		status.Printf("Converting %d files...", len(plan))
	}

	convert := p.converter.ConvertFile
	if options.Concurrency > 1 {
		pool := p.startRenderPool(plan, options.Concurrency)
		defer pool.close()
		convert = pool.writeNext
	}

	var written fileSet
	for i, f := range plan {
		if other, found := written.find(f.OutputPath); found {
			return sharedOutputError(other, f.InputPath, f.OutputPath)
		}
		if err := processFile(f.InputPath, f.OutputPath, detail, convert); err != nil {
			return err
		}
		written.add(f.OutputPath, f.InputPath)
		if options.OnProgress != nil {
			options.OnProgress(i+1, len(plan))
		}
	}
	status.Printf("Successfully converted %d files to '%s'", len(plan), options.OutputDir)
	return nil
}

func processFile(file, outputPath string, detail *log.Logger, convert func(string, string) error) error {
	// Create subdirectories if needed
	const defaultDirMode = 0755
	if err := os.MkdirAll(filepath.Dir(outputPath), defaultDirMode); err != nil {
		if os.IsPermission(err) {
			return fmt.Errorf("permission denied creating directory for '%s': %w", outputPath, err)
		}
		return fmt.Errorf("error creating directory for '%s': %w", outputPath, err)
	}

	detail.Printf("Converting %s -> %s", file, outputPath)
	if err := convert(file, outputPath); err != nil {
		return fmt.Errorf("error converting '%s': %w", file, err)
	}

	return nil
}
