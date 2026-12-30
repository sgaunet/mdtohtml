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

// writePNG creates a small image.
func writePNG(t *testing.T, path string) {
	t.Helper()
	var dot bytes.Buffer
	if err := png.Encode(&dot, image.NewGray(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	writeFile(t, path, dot.String())
}

// TestBatchPDFImages checks that relative images are found whatever the
// concurrency.
func TestBatchPDFImages(t *testing.T) {
	for _, n := range []string{"1", "2"} {
		t.Run("concurrency "+n, func(t *testing.T) {
			dir, out := t.TempDir(), t.TempDir()
			writePNG(t, filepath.Join(dir, "img", "dot.png"))
			writeFile(t, filepath.Join(dir, "a.md"), "![dot](img/dot.png)\n")
			writeFile(t, filepath.Join(dir, "sub", "b.md"), "![dot](../img/dot.png)\n")
			stderr, err := runCommandOutput(t, "batch", dir, "-r", "-o", out, "--format", "pdf",
				"--concurrency", n, "--quiet")
			if err != nil {
				t.Fatal(err)
			}
			if stderr != "" {
				t.Errorf("unexpected output: %q", stderr)
			}
			for _, name := range []string{"a.pdf", "sub/b.pdf"} {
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

// remoteWarning is the message for an image that is not in a PDF.
func remoteWarning(input, src string) string {
	return "warning: " + input + ": image \"" + src + "\" is not in the PDF: remote images are not downloaded\n"
}

// TestBatchPDFMissingImages checks that the images that are not in the PDFs are
// reported once per file, in order and after the other messages, and that they are
// not an error.
func TestBatchPDFMissingImages(t *testing.T) {
	const url = "https://example.invalid/x.png"
	for _, n := range []string{"1", "4"} {
		for _, flag := range []string{"--quiet", "--progress", "--recursive"} {
			t.Run("concurrency "+n+" "+flag, func(t *testing.T) {
				dir, out := t.TempDir(), t.TempDir()
				var want string
				for _, name := range []string{"a.md", "b.md", "c.md", "d.md"} {
					path := writeFile(t, filepath.Join(dir, name), "![x]("+url+") ![x]("+url+")\n")
					want += remoteWarning(path, url)
				}
				status := captureBatchOutput(t)
				stderr, err := runCommandOutput(t, "batch", dir, "-o", out, "--format", "pdf", "--concurrency", n, flag)
				if err != nil {
					t.Fatal(err)
				}
				if stderr != want {
					t.Errorf("stderr = %q, want %q", stderr, want)
				}
				if strings.Contains(status.String(), "warning") {
					t.Errorf("warnings on stdout: %q", status.String())
				}
				if _, err := os.Stat(filepath.Join(out, "d.pdf")); err != nil {
					t.Error(err)
				}
			})
		}
	}
}

// TestConvertPDFMissingImages is the same for a single file. The HTML output
// keeps the images as they are, without a warning.
func TestConvertPDFMissingImages(t *testing.T) {
	const url = "https://example.invalid/x.png"
	for _, command := range [][]string{nil, {"convert"}} {
		for _, format := range []string{"pdf", "html"} {
			t.Run(strings.Join(append(command, format), " "), func(t *testing.T) {
				dir := t.TempDir()
				in := writeFile(t, filepath.Join(dir, "in.md"), "![x]("+url+") <img src=\"data:image/png;base64,AAAA\">\n")
				out := filepath.Join(dir, "out."+format)
				stderr, err := runCommandOutput(t, append(command, in, out)...)
				if err != nil {
					t.Fatal(err)
				}
				if format == "html" {
					if stderr != "" {
						t.Errorf("unexpected output: %q", stderr)
					}
					return
				}
				if !strings.HasPrefix(stderr, remoteWarning(in, url)) {
					t.Errorf("stderr = %q, want it to start with %q", stderr, remoteWarning(in, url))
				}
				if !strings.Contains(stderr, `image "data:image/png;base64,..." is not in the PDF`) {
					t.Errorf("stderr = %q, without the shortened data URI", stderr)
				}
				if _, err := os.Stat(out); err != nil {
					t.Error(err)
				}
			})
		}
	}
}
