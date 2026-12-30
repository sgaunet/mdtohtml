package processor_test

import (
	"path/filepath"
	"testing"

	"github.com/sgaunet/mdtohtml/pkg/processor"
)

// TestOutputPath_RootDirectory checks that {dir} does not add a separator to the
// name of a file in the filesystem root.
func TestOutputPath_RootDirectory(t *testing.T) {
	root := filepath.FromSlash("/")
	tests := []struct{ template, want string }{
		{template: "{dir}-{name}", want: "-guide.html"},
		{template: "{name}-{dir}", want: "guide-.html"},
		{template: "{dir}", want: ".html"},
	}

	for _, tt := range tests {
		t.Run(tt.template, func(t *testing.T) {
			options := processor.ProcessOptions{OutputDir: "out", OutputTemplate: tt.template, OutputExt: ".html"}
			got, err := processor.OutputPath(filepath.Join(root, "guide.md"), root, options, "")
			if err != nil {
				t.Fatal(err)
			}
			if want := filepath.Join("out", tt.want); got != want {
				t.Errorf("output = %q, want %q", got, want)
			}
		})
	}
}
