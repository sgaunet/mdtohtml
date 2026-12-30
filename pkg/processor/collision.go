package processor

import (
	"fmt"
	"os"
	"time"
)

// planConversions returns the output path of every file. It fails with
// [ErrOutputCollision] if two files have the same output path, or if an output
// would overwrite another file of the batch or a protected file.
//
// A file that would be written onto itself is not reported here: the converter
// does it, see [converter.CheckOutputPath].
func planConversions(files []string, inputDir string, options ProcessOptions) ([]FileInfo, error) {
	if options.OutputExt == "" {
		options.OutputExt = DefaultOutputExt
	}
	plan := make([]FileInfo, 0, len(files))
	claimed := make(map[string]string, len(files)) // output path to input path
	var inputs fileSet
	date := time.Now().Format(time.DateOnly)

	for _, file := range files {
		output, err := outputPath(file, inputDir, options, date)
		if err != nil {
			return nil, err
		}
		if err := ValidateOutputPath(output, options.OutputDir); err != nil {
			return nil, err
		}
		if other, found := claimed[output]; found {
			return nil, sharedOutputError(other, file, output)
		}
		claimed[output] = file
		inputs.add(file, file)
		plan = append(plan, FileInfo{InputPath: file, OutputPath: output})
	}

	if err := checkOverwrites(plan, inputs, options.Protected); err != nil {
		return nil, err
	}
	return plan, nil
}

// checkOverwrites returns an error if an output of the plan would overwrite
// another input, or one of the protected files.
func checkOverwrites(plan []FileInfo, inputs fileSet, protectedPaths []string) error {
	var protected fileSet
	for _, path := range protectedPaths {
		protected.add(path, path)
	}

	for _, f := range plan {
		if other, found := protected.find(f.OutputPath); found {
			return fmt.Errorf("%w: converting '%s' to '%s' would overwrite '%s'",
				ErrOutputCollision, f.InputPath, f.OutputPath, other)
		}
		if other, found := inputs.find(f.OutputPath); found && other != f.InputPath {
			return fmt.Errorf("%w: converting '%s' to '%s' would overwrite the input '%s'",
				ErrOutputCollision, f.InputPath, f.OutputPath, other)
		}
	}
	return nil
}

func sharedOutputError(input1, input2, output string) error {
	return fmt.Errorf("%w: '%s' and '%s' would both be written to '%s'",
		ErrOutputCollision, input1, input2, output)
}

// fileSet records files of a batch by identity instead of path. This detects
// links, and names that only differ by case on a case-insensitive file system.
type fileSet []fileSetEntry

type fileSetEntry struct {
	input string
	info  os.FileInfo
}

// add records the file at path as belonging to the given input. It ignores
// paths that do not lead to a regular file: they have no content to lose.
func (s *fileSet) add(path, input string) {
	if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
		*s = append(*s, fileSetEntry{input: input, info: info})
	}
}

// find returns the input for which the file at path was recorded.
func (s *fileSet) find(path string) (string, bool) {
	info, err := os.Stat(path)
	if err != nil {
		return "", false
	}
	for _, entry := range *s {
		if os.SameFile(entry.info, info) {
			return entry.input, true
		}
	}
	return "", false
}
