package processor_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sgaunet/mdtohtml/pkg/processor"
)

// TestProcessDirectory_Patterns checks which files a pattern selects. A pattern
// with a separator must select the same files with and without Recursive.
func TestProcessDirectory_Patterns(t *testing.T) {
	inputs := []string{"a.md", "notes.txt", "sub/b.md", "sub/deep/c.md", "sub/deep/er/d.md", "other/deep/e.md"}
	all := []string{"a.html", "other/deep/e.html", "sub/b.html", "sub/deep/c.html", "sub/deep/er/d.html"}

	tests := []struct {
		pattern   string
		flat      []string
		recursive []string
		onlyRec   bool // the pattern is invalid without Recursive
	}{
		{pattern: "*.md", flat: []string{"a.html"}, recursive: all},
		{pattern: "./*.md", flat: []string{"a.html"}, recursive: all},
		{pattern: "sub/../*.md", flat: []string{"a.html"}, recursive: all},
		{pattern: "b.md", recursive: []string{"sub/b.html"}},
		{pattern: "sub/*.md", flat: []string{"sub/b.html"}, recursive: []string{"sub/b.html"}},
		{pattern: "./sub/*.md", flat: []string{"sub/b.html"}, recursive: []string{"sub/b.html"}},
		{pattern: "sub/b.md", flat: []string{"sub/b.html"}, recursive: []string{"sub/b.html"}},
		{pattern: "deep/*.md"},
		{
			pattern:   "*/deep/*.md",
			flat:      []string{"other/deep/e.html", "sub/deep/c.html"},
			recursive: []string{"other/deep/e.html", "sub/deep/c.html"},
		},
		{pattern: "**/*.md", recursive: all, onlyRec: true},
		{
			pattern:   "sub/**/*.md",
			recursive: []string{"sub/b.html", "sub/deep/c.html", "sub/deep/er/d.html"},
			onlyRec:   true,
		},
		{
			pattern:   "**/deep/*.md",
			recursive: []string{"other/deep/e.html", "sub/deep/c.html"},
			onlyRec:   true,
		},
		{
			pattern:   "**/deep/**/*.md",
			recursive: []string{"other/deep/e.html", "sub/deep/c.html", "sub/deep/er/d.html"},
			onlyRec:   true,
		},
		{
			pattern:   "sub/deep/**",
			recursive: []string{"sub/deep/c.html", "sub/deep/er/d.html"},
			onlyRec:   true,
		},
	}

	for _, tt := range tests {
		t.Run("flat "+tt.pattern, func(t *testing.T) {
			if tt.onlyRec {
				assertInvalidPattern(t, processor.ProcessOptions{Pattern: tt.pattern}, "'**'")
				return
			}
			assertSelects(t, inputs, processor.ProcessOptions{Pattern: tt.pattern}, tt.flat)
		})
		t.Run("recursive "+tt.pattern, func(t *testing.T) {
			assertSelects(t, inputs, processor.ProcessOptions{Pattern: tt.pattern, Recursive: true}, tt.recursive)
		})
	}
}

// TestProcessDirectory_PatternCase checks that patterns are case-sensitive, even
// if the file system is not: a file must not be selected under two names.
func TestProcessDirectory_PatternCase(t *testing.T) {
	inputs := []string{"README.md", "sub/c.md"}

	tests := []struct {
		name      string
		patterns  []string
		flat      []string
		recursive []string
	}{
		{
			name:      "wildcard and other case",
			patterns:  []string{"*.md", "readme.md"},
			flat:      []string{"README.html"},
			recursive: []string{"README.html", "sub/c.html"},
		},
		{name: "other case", patterns: []string{"readme.md"}},
		{
			name:      "exact case",
			patterns:  []string{"README.md"},
			flat:      []string{"README.html"},
			recursive: []string{"README.html"},
		},
		{
			name:      "directory in both cases",
			patterns:  []string{"sub/*.md", "SUB/*.md"},
			flat:      []string{"sub/c.html"},
			recursive: []string{"sub/c.html"},
		},
	}

	for _, tt := range tests {
		t.Run("flat "+tt.name, func(t *testing.T) {
			assertSelects(t, inputs, processor.ProcessOptions{Patterns: tt.patterns}, tt.flat)
		})
		t.Run("recursive "+tt.name, func(t *testing.T) {
			assertSelects(t, inputs, processor.ProcessOptions{Patterns: tt.patterns, Recursive: true}, tt.recursive)
		})
	}
}

func assertSelects(t *testing.T, inputs []string, opts processor.ProcessOptions, want []string) {
	t.Helper()
	input := t.TempDir()
	opts.OutputDir = t.TempDir()
	writeInputs(t, input, inputs...)

	if err := newProcessor().ProcessDirectory(input, opts); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := listOutputs(t, opts.OutputDir); !slices.Equal(got, want) {
		t.Errorf("outputs = %v, want %v", got, want)
	}
}

// assertInvalidPattern checks that the pattern is rejected, by a preview too,
// before the output directory is created.
func assertInvalidPattern(t *testing.T, opts processor.ProcessOptions, wantMsg string) {
	t.Helper()
	input := t.TempDir()
	writeInputs(t, input, "docs/a.md", "up.md")
	opts.OutputDir = filepath.Join(t.TempDir(), "out")

	var preview strings.Builder
	for _, preview := range []*strings.Builder{nil, &preview} {
		if preview != nil {
			opts.Preview = preview
		}
		err := newProcessor().ProcessDirectory(filepath.Join(input, "docs"), opts)
		if !errors.Is(err, processor.ErrInvalidPattern) {
			t.Fatalf("error = %v, want wrapping %v", err, processor.ErrInvalidPattern)
		}
		if !strings.Contains(err.Error(), wantMsg) {
			t.Errorf("error = %q, want it to contain %q", err, wantMsg)
		}
		if _, err := os.Stat(opts.OutputDir); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("output directory was created (stat error: %v)", err)
		}
	}
	if preview.Len() > 0 {
		t.Errorf("unexpected preview: %q", preview.String())
	}
}

func TestProcessDirectory_InvalidPatterns(t *testing.T) {
	tests := []struct {
		name    string
		pattern string
		wantMsg string
	}{
		{name: "empty", pattern: "", wantMsg: "empty"},
		{name: "parent directory", pattern: "../*.md", wantMsg: "'../*.md'"},
		{name: "parent directory, not at the start", pattern: "sub/../../*.md", wantMsg: "'sub/../../*.md'"},
		{name: "absolute", pattern: "/*.md", wantMsg: "'/*.md'"},
		{name: "malformed", pattern: "[", wantMsg: "syntax error in pattern"},
		{name: "malformed directory", pattern: "[/*.md", wantMsg: "syntax error in pattern"},
		{name: "separator in a character class", pattern: "[a/b].md", wantMsg: "syntax error in pattern"},
	}

	for _, tt := range tests {
		t.Run("flat "+tt.name, func(t *testing.T) {
			assertInvalidPattern(t, processor.ProcessOptions{Pattern: tt.pattern}, tt.wantMsg)
		})
		t.Run("recursive "+tt.name, func(t *testing.T) {
			assertInvalidPattern(t, processor.ProcessOptions{Pattern: tt.pattern, Recursive: true}, tt.wantMsg)
		})
	}
}

// TestProcessDirectory_SpecialCharacters checks that the name of the input
// directory is not read as a part of the pattern.
func TestProcessDirectory_SpecialCharacters(t *testing.T) {
	for _, name := range []string{"docs[1]", "docs[", "docs]", "[a-z]", "docs*", "docs?", `docs\d`} {
		for _, recursive := range []bool{false, true} {
			mode := "flat "
			if recursive {
				mode = "recursive "
			}
			t.Run(mode+name, func(t *testing.T) {
				if filepath.Separator == '\\' && strings.ContainsAny(name, `*?\`) {
					t.Skip("not a valid file name on Windows")
				}
				dir, output := t.TempDir(), t.TempDir()
				// The other directories match the name of the input directory.
				writeInputs(t, dir, "docs1/no.md", "docsd/no.md", "docs/no.md", "x/no.md")
				input := filepath.Join(dir, name)
				if err := os.Mkdir(input, 0o755); err != nil {
					t.Fatal(err)
				}
				writeInputs(t, input, "a.md")

				opts := processor.ProcessOptions{OutputDir: output, Pattern: "*.md", Recursive: recursive}
				if err := newProcessor().ProcessDirectory(input, opts); err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if got, want := listOutputs(t, output), []string{"a.html"}; !slices.Equal(got, want) {
					t.Errorf("outputs = %v, want %v", got, want)
				}
			})
		}
	}
}
