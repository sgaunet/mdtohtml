package cmd

import (
	"cmp"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"
)

// missingImages collects the images that are not in the PDFs. A concurrent batch
// adds them in any order, and they must not be printed within the progress count:
// report prints them at the end.
type missingImages struct {
	mu     sync.Mutex
	images []missingImage
}

type missingImage struct {
	inputPath, message string
}

func (m *missingImages) add(inputPath, src string, err error) {
	if header, _, found := strings.Cut(src, ","); found && strings.HasPrefix(src, "data:") {
		src = header + ",..." // the content of the image
	}
	image := missingImage{inputPath, fmt.Sprintf("image %q is not in the PDF: %v", src, err)}

	m.mu.Lock()
	defer m.mu.Unlock()
	if !slices.Contains(m.images, image) {
		m.images = append(m.images, image)
	}
}

// report prints a warning for each image, in the order of the files.
func (m *missingImages) report(w io.Writer) {
	m.mu.Lock()
	defer m.mu.Unlock()
	slices.SortStableFunc(m.images, func(a, b missingImage) int { return cmp.Compare(a.inputPath, b.inputPath) })
	for _, image := range m.images {
		_, _ = fmt.Fprintf(w, "warning: %s: %s\n", image.inputPath, image.message)
	}
}
