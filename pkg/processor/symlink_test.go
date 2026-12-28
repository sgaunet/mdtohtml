package processor_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sgaunet/mdtohtml/pkg/converter"
	"github.com/sgaunet/mdtohtml/pkg/processor"
)

func TestProcessDirectorySymlinks(t *testing.T) {
	symlink := func(t *testing.T, target, link string) {
		t.Helper()
		if err := os.Symlink(target, link); err != nil {
			if errors.Is(err, os.ErrPermission) {
				t.Skipf("cannot create symbolic links: %v", err)
			}
			t.Fatal(err)
		}
	}

	for _, mode := range []string{"flat", "recursive"} {
		t.Run(mode, func(t *testing.T) {
			input, output := t.TempDir(), t.TempDir()
			target := filepath.Join(input, "source.txt")
			if err := os.WriteFile(target, []byte("# Linked content"), 0600); err != nil {
				t.Fatal(err)
			}
			symlink(t, "source.txt", filepath.Join(input, "alias.md"))

			proc := processor.NewFileProcessor(converter.NewCompleteConverter(converter.DefaultOptions()))
			opts := processor.ProcessOptions{OutputDir: output, Pattern: "*.md", Recursive: mode == "recursive"}
			if err := proc.ProcessDirectory(input, opts); err != nil {
				t.Fatal(err)
			}
			body, err := os.ReadFile(filepath.Join(output, "alias.html"))
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(body), "Linked content") {
				t.Error("expected the output to contain the symlink target's content")
			}

			if err := os.Remove(target); err != nil {
				t.Fatal(err)
			}
			if err := proc.ProcessDirectory(input, opts); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("dangling link: expected a missing file error, got %v", err)
			}
		})
	}

	for _, mode := range []string{"flat", "recursive"} {
		t.Run(mode+" skips linked directory matching the pattern", func(t *testing.T) {
			input, output, other := t.TempDir(), t.TempDir(), t.TempDir()
			writeInputs(t, input, "a.md", "z.md")
			writeInputs(t, other, "outside.md")
			symlink(t, other, filepath.Join(input, "linked.md"))

			opts := processor.ProcessOptions{OutputDir: output, Pattern: "*.md", Recursive: mode == "recursive"}
			if err := newProcessor().ProcessDirectory(input, opts); err != nil {
				t.Fatal(err)
			}
			if got, want := listOutputs(t, output), []string{"a.html", "z.html"}; !slices.Equal(got, want) {
				t.Errorf("outputs = %v, want %v", got, want)
			}
		})
	}

	t.Run("recursive walk skips linked directories", func(t *testing.T) {
		input, output, other := t.TempDir(), t.TempDir(), t.TempDir()
		if err := os.WriteFile(filepath.Join(other, "outside.md"), []byte("# Outside"), 0600); err != nil {
			t.Fatal(err)
		}
		symlink(t, other, filepath.Join(input, "linked"))
		proc := processor.NewFileProcessor(converter.NewCompleteConverter(converter.DefaultOptions()))
		opts := processor.ProcessOptions{OutputDir: output, Pattern: "*.md", Recursive: true}
		if err := proc.ProcessDirectory(input, opts); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(output, "linked", "outside.html")); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("unexpected result for file under linked directory: %v", err)
		}
	})
}
