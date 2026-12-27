package converter

import (
	"fmt"
	"os"
)

// CheckOutputPath returns an error wrapping [ErrSameFile] if writing outputPath
// would overwrite inputPath. Implementations of [Converter] should call it at
// the start of ConvertFile.
//
// It compares the files, not the paths, so it also detects links and names that
// only differ by case on a case-insensitive file system. Paths that cannot be
// accessed are not reported: reading or writing them gives a better error.
func CheckOutputPath(inputPath, outputPath string) error {
	if isSameRegularFile(inputPath, outputPath) {
		return fmt.Errorf("%w: %s", ErrSameFile, outputPath)
	}
	return nil
}

// isSameRegularFile reports whether both paths lead to the same regular file.
// Devices have no content to lose: /dev/stdin and /dev/stdout are the same file
// when both are the terminal.
func isSameRegularFile(path1, path2 string) bool {
	info1, err := os.Stat(path1)
	if err != nil || !info1.Mode().IsRegular() {
		return false
	}
	info2, err := os.Stat(path2)
	if err != nil {
		return false
	}
	return os.SameFile(info1, info2)
}
