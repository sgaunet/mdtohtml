package cmd

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/carlos7ags/folio/reader"
)

func TestBatchConcurrency(t *testing.T) {
	for _, format := range []string{"html", "pdf"} {
		t.Run(format, func(t *testing.T) {
			dir, out := t.TempDir(), t.TempDir()
			for _, name := range []string{"a", "b", "c"} {
				writeFile(t, filepath.Join(dir, name+".md"), "# "+name+"\n")
			}
			status := captureBatchOutput(t)
			if err := runCommand(t, "batch", dir, "-o", out, "--format", format,
				"--concurrency", "2", "--progress"); err != nil {
				t.Fatal(err)
			}
			want := "Converting 0/3\nConverting 1/3\nConverting 2/3\nConverting 3/3\n" +
				"Successfully converted 3 files to '" + out + "'\n"
			if status.String() != want {
				t.Errorf("unexpected progress: %q", status.String())
			}
			for _, name := range []string{"a", "b", "c"} {
				data, err := os.ReadFile(filepath.Join(out, name+"."+format))
				if err != nil {
					t.Fatal(err)
				}
				if format == "pdf" && !strings.HasPrefix(string(data), "%PDF-") {
					t.Errorf("invalid PDF for %s", name)
				}
				if format == "html" && !strings.Contains(string(data), "<title>"+name+"</title>") {
					t.Errorf("unexpected title for %s", name)
				}
			}
		})
	}
}

func TestBatchInvalidConcurrency(t *testing.T) {
	for _, n := range []string{"0", "-1"} {
		t.Run(n, func(t *testing.T) {
			dir := t.TempDir()
			out := filepath.Join(dir, "out")
			err := runCommand(t, "batch", dir, "-o", out, "--concurrency", n)
			if err == nil || !strings.Contains(err.Error(), "--concurrency") {
				t.Fatalf("expected a concurrency error, got %v", err)
			}
			assertNotExist(t, out)
		})
	}
}

// TestBatchPDFImages checks that relative images are found whatever the
// concurrency. A missing image is not an error: the PDF has its description.
func TestBatchPDFImages(t *testing.T) {
	var dot bytes.Buffer
	if err := png.Encode(&dot, image.NewGray(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"1", "2"} {
		t.Run("concurrency "+n, func(t *testing.T) {
			dir, out := t.TempDir(), t.TempDir()
			writeFile(t, filepath.Join(dir, "img", "dot.png"), dot.String())
			for _, name := range []string{"a.md", "b.md"} {
				writeFile(t, filepath.Join(dir, name), "![dot](img/dot.png)\n")
			}
			if err := runCommand(t, "batch", dir, "-o", out, "--format", "pdf",
				"--concurrency", n, "--quiet"); err != nil {
				t.Fatal(err)
			}
			for _, name := range []string{"a.pdf", "b.pdf"} {
				doc, err := reader.Parse([]byte(readFile(t, filepath.Join(out, name))))
				if err != nil {
					t.Fatalf("reading %s: %v", name, err)
				}
				page, err := doc.Page(0)
				if err != nil {
					t.Fatalf("reading the page of %s: %v", name, err)
				}
				images, err := page.ImageRefs()
				if err != nil {
					t.Fatalf("reading the images of %s: %v", name, err)
				}
				if len(images) != 1 {
					t.Errorf("%s has %d images, want 1", name, len(images))
				}
			}
		})
	}
}
