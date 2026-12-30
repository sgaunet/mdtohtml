package processor_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sgaunet/mdtohtml/pkg/converter"
	"github.com/sgaunet/mdtohtml/pkg/processor"
)

// writeInputs creates files under dir. The content of each file is its name.
func writeInputs(t *testing.T, dir string, names ...string) {
	t.Helper()
	for _, name := range names {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(name), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// listOutputs returns the sorted slash-separated paths of all files under dir.
func listOutputs(t *testing.T, dir string) []string {
	t.Helper()
	var files []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		files = append(files, filepath.ToSlash(rel))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(files)
	return files
}

func assertContains(t *testing.T, path, want string) {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(content), want) {
		t.Errorf("%s does not contain %q", path, want)
	}
}

// assertCollision checks that err is a collision naming every given path.
func assertCollision(t *testing.T, err error, paths ...string) {
	t.Helper()
	if !errors.Is(err, processor.ErrOutputCollision) {
		t.Fatalf("error = %v, want wrapping %v", err, processor.ErrOutputCollision)
	}
	for _, path := range paths {
		if !strings.Contains(err.Error(), "'"+path+"'") {
			t.Errorf("error %q does not name '%s'", err, path)
		}
	}
}

func newProcessor() *processor.FileProcessor {
	return processor.NewFileProcessor(converter.NewCompleteConverter(converter.DefaultOptions()))
}

func TestProcessDirectory_OutputNames(t *testing.T) {
	tests := []struct {
		name      string
		inputs    []string
		options   processor.ProcessOptions
		collision []string // the two inputs, then the output they share
		want      []string // expected outputs, when there is no collision
	}{
		{
			name:      "two files share a template output",
			inputs:    []string{"a.md", "b.md"},
			options:   processor.ProcessOptions{Pattern: "*.md", OutputTemplate: "index"},
			collision: []string{"a.md", "b.md", "index.html"},
		},
		{
			name:      "two extensions",
			inputs:    []string{"a.md", "foo.markdown", "foo.md"},
			options:   processor.ProcessOptions{Pattern: "*.m*"},
			collision: []string{"foo.markdown", "foo.md", "foo.html"},
		},
		{
			name:      "two extensions in a subdirectory",
			inputs:    []string{"a.md", "sub/foo.markdown", "sub/foo.md"},
			options:   processor.ProcessOptions{Pattern: "*.m*", Recursive: true},
			collision: []string{"sub/foo.markdown", "sub/foo.md", "sub/foo.html"},
		},
		{
			name:      "pdf",
			inputs:    []string{"foo.markdown", "foo.md"},
			options:   processor.ProcessOptions{Pattern: "*.m*", OutputExt: ".pdf"},
			collision: []string{"foo.markdown", "foo.md", "foo.pdf"},
		},
		{
			name:      "dotfile with and without extension",
			inputs:    []string{".gitignore", ".gitignore.md"},
			options:   processor.ProcessOptions{Pattern: "*"},
			collision: []string{".gitignore", ".gitignore.md", ".gitignore.html"},
		},
		{
			name:    "same name in different directories",
			inputs:  []string{"foo.md", "one/foo.markdown", "two/foo.md"},
			options: processor.ProcessOptions{Pattern: "*.m*", Recursive: true},
			want:    []string{"foo.html", "one/foo.html", "two/foo.html"},
		},
		{
			name:    "colliding file not matched by the pattern",
			inputs:  []string{"foo.markdown", "foo.md"},
			options: processor.ProcessOptions{Pattern: "*.md"},
			want:    []string{"foo.html"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input, output := t.TempDir(), t.TempDir()
			writeInputs(t, input, tt.inputs...)
			tt.options.OutputDir = output

			err := newProcessor().ProcessDirectory(input, tt.options)

			if tt.collision != nil {
				assertCollision(t, err,
					filepath.Join(input, filepath.FromSlash(tt.collision[0])),
					filepath.Join(input, filepath.FromSlash(tt.collision[1])),
					filepath.Join(output, filepath.FromSlash(tt.collision[2])))
			} else if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got := listOutputs(t, output); !slices.Equal(got, tt.want) {
				t.Errorf("output files = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestProcessDirectory_OverwritesOtherInput checks that a source is not replaced
// by the conversion of another one.
func TestProcessDirectory_OverwritesOtherInput(t *testing.T) {
	input := t.TempDir()
	output := filepath.Join(input, "out")
	writeInputs(t, input, "a.md", "b.md", "out/b.html")

	options := processor.ProcessOptions{OutputDir: output, Pattern: "*", Recursive: true}
	err := newProcessor().ProcessDirectory(input, options)

	assertCollision(t, err, filepath.Join(input, "b.md"), filepath.Join(output, "b.html"))
	if got, want := listOutputs(t, input), []string{"a.md", "b.md", "out/b.html"}; !slices.Equal(got, want) {
		t.Errorf("files = %v, want %v", got, want)
	}
	content, err := os.ReadFile(filepath.Join(output, "b.html"))
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != "out/b.html" {
		t.Errorf("input was modified: starts with %.20q", content)
	}
}

// TestProcessDirectory_SameOutputFile covers different output paths that lead
// to the same file.
func TestProcessDirectory_SameOutputFile(t *testing.T) {
	t.Run("linked outputs", func(t *testing.T) {
		input, output := t.TempDir(), t.TempDir()
		writeInputs(t, input, "a.md", "b.md")
		writeInputs(t, output, "b.html")
		if err := os.Symlink("b.html", filepath.Join(output, "a.html")); err != nil {
			t.Skipf("cannot create symbolic links: %v", err)
		}

		options := processor.ProcessOptions{OutputDir: output, Pattern: "*.md"}
		err := newProcessor().ProcessDirectory(input, options)

		assertCollision(t, err, filepath.Join(input, "a.md"), filepath.Join(input, "b.md"))
		assertContains(t, filepath.Join(output, "b.html"), "<p>a.md</p>")
	})

	t.Run("names differing by case", func(t *testing.T) {
		input, output := t.TempDir(), t.TempDir()
		writeInputs(t, input, "Foo.md", "foo.markdown")
		_, err := os.Stat(filepath.Join(input, "FOO.MD"))
		caseInsensitive := err == nil

		options := processor.ProcessOptions{OutputDir: output, Pattern: "*.m*"}
		err = newProcessor().ProcessDirectory(input, options)

		if caseInsensitive {
			assertCollision(t, err, filepath.Join(input, "Foo.md"), filepath.Join(input, "foo.markdown"))
		} else {
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			assertContains(t, filepath.Join(output, "foo.html"), "<p>foo.markdown</p>")
		}
		assertContains(t, filepath.Join(output, "Foo.html"), "<p>Foo.md</p>")
	})
}

// TestProcessDirectory_Rerun checks that a batch still replaces its own earlier
// results, even when they are inside the input directory.
func TestProcessDirectory_Rerun(t *testing.T) {
	input := t.TempDir()
	output := filepath.Join(input, "out")
	writeInputs(t, input, "a.md", "sub/b.md")
	options := processor.ProcessOptions{OutputDir: output, Pattern: "*.md", Recursive: true}

	for run := range 2 {
		if err := newProcessor().ProcessDirectory(input, options); err != nil {
			t.Fatalf("run %d: %v", run+1, err)
		}
	}
	if got, want := listOutputs(t, output), []string{"a.html", "sub/b.html"}; !slices.Equal(got, want) {
		t.Errorf("output files = %v, want %v", got, want)
	}
}

func TestProcessDirectory_TemplateDate(t *testing.T) {
	input, output := t.TempDir(), t.TempDir()
	writeInputs(t, input, "{date}.md", "guide.md")
	opts := processor.ProcessOptions{
		OutputDir: output, Pattern: "*.md", OutputTemplate: "{date}-{name}",
	}
	before := time.Now().Format(time.DateOnly)
	if err := newProcessor().ProcessDirectory(input, opts); err != nil {
		t.Fatal(err)
	}
	after := time.Now().Format(time.DateOnly)

	// The literal braces in the input name must survive substitution.
	got := listOutputs(t, output)
	for _, date := range []string{before, after} {
		if slices.Equal(got, []string{date + "-guide.html", date + "-{date}.html"}) {
			return
		}
	}
	t.Errorf("expected the same date on both outputs, got %v", got)
}

// TestProcessDirectory_Protected checks that a batch does not replace a protected
// file, even through a link, and finds out before converting anything.
func TestProcessDirectory_Protected(t *testing.T) {
	setup := func(t *testing.T) (string, string, processor.ProcessOptions) {
		t.Helper()
		input, output := t.TempDir(), t.TempDir()
		writeInputs(t, input, "a.md", "page.md")
		writeInputs(t, output, "page.html")
		return input, output, processor.ProcessOptions{OutputDir: output, Pattern: "*.md"}
	}
	check := func(t *testing.T, input, output string, options processor.ProcessOptions) {
		t.Helper()
		before := listOutputs(t, output)
		err := newProcessor().ProcessDirectory(input, options)
		assertCollision(t, err, filepath.Join(input, "page.md"), filepath.Join(output, "page.html"), options.Protected[0])
		if got := listOutputs(t, output); !slices.Equal(got, before) {
			t.Errorf("output files = %v, want %v", got, before)
		}
		assertContains(t, filepath.Join(output, "page.html"), "page.html")
	}

	t.Run("same path", func(t *testing.T) {
		input, output, options := setup(t)
		options.Protected = []string{filepath.Join(output, "page.html")}
		check(t, input, output, options)
	})

	t.Run("preview", func(t *testing.T) {
		input, output, options := setup(t)
		options.Protected = []string{filepath.Join(output, "page.html")}
		var preview strings.Builder
		options.Preview = &preview
		check(t, input, output, options)
		if preview.Len() > 0 {
			t.Errorf("preview = %q, want nothing", preview.String())
		}
	})

	t.Run("link to the output", func(t *testing.T) {
		input, output, options := setup(t)
		link := filepath.Join(t.TempDir(), "link.html")
		if err := os.Symlink(filepath.Join(output, "page.html"), link); err != nil {
			t.Skipf("cannot create symbolic links: %v", err)
		}
		options.Protected = []string{link}
		check(t, input, output, options)
	})

	t.Run("files that are not outputs", func(t *testing.T) {
		input, output, options := setup(t)
		options.Protected = []string{"", filepath.Join(output, "missing.html"), filepath.Join(input, "a.md")}
		if err := newProcessor().ProcessDirectory(input, options); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		assertContains(t, filepath.Join(output, "page.html"), "<p>page.md</p>")
	})
}
