package converter_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/sgaunet/mdtohtml/pkg/converter"
)

// TestConvertFile_SameFile checks that a converter never overwrites its input.
func TestConvertFile_SameFile(t *testing.T) {
	const markdown = "# Precious\n"

	converters := map[string]converter.Converter{
		"complete": converter.NewCompleteConverter(converter.DefaultOptions()),
		"goldmark": converter.NewGoldmarkConverter(converter.DefaultOptions()),
	}

	for name, conv := range converters {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "self.md")
			if err := os.WriteFile(path, []byte(markdown), 0o600); err != nil {
				t.Fatal(err)
			}

			if err := conv.ConvertFile(path, path); !errors.Is(err, converter.ErrSameFile) {
				t.Errorf("ConvertFile() error = %v, want wrapping %v", err, converter.ErrSameFile)
			}

			got, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != markdown {
				t.Errorf("input was modified: starts with %.20q", got)
			}
		})
	}
}

func TestCheckOutputPath(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)

	input := filepath.Join(dir, "in.md")
	other := filepath.Join(dir, "other.md")
	for _, path := range []string{input, other} {
		if err := os.WriteFile(path, []byte("# Title\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	missing := filepath.Join(dir, "missing")

	tests := []struct {
		name          string
		input, output string
		link          func(target, link string) error // creates output from input
		wantSame      bool
	}{
		{name: "same path", input: input, output: input, wantSame: true},
		{name: "unclean path", input: "in.md", output: "./x/../in.md", wantSame: true},
		{name: "relative and absolute path", input: "in.md", output: input, wantSame: true},
		{
			name: "symbolic link", input: input, output: filepath.Join(dir, "symlink.html"),
			link: os.Symlink, wantSame: true,
		},
		{
			name: "hard link", input: input, output: filepath.Join(dir, "hardlink.html"),
			link: os.Link, wantSame: true,
		},
		{name: "missing output", input: input, output: missing},
		{name: "missing input", input: missing, output: input},
		{name: "both missing", input: missing, output: missing},
		{name: "other file with the same content", input: input, output: other},
		{name: "device", input: os.DevNull, output: os.DevNull},
	}
	if err := os.Mkdir("x", 0o755); err != nil {
		t.Fatal(err)
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.link != nil {
				if err := tt.link(tt.input, tt.output); err != nil {
					t.Skipf("cannot create links: %v", err)
				}
			}

			err := converter.CheckOutputPath(tt.input, tt.output)
			if got := errors.Is(err, converter.ErrSameFile); got != tt.wantSame {
				t.Errorf("CheckOutputPath() error = %v, want ErrSameFile: %v", err, tt.wantSame)
			}
			if !tt.wantSame && err != nil {
				t.Errorf("CheckOutputPath() unexpected error: %v", err)
			}
		})
	}
}
