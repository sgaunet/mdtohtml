package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBatchProgress(t *testing.T) {
	for _, tc := range []struct {
		name  string
		flags []string
		want  string
	}{
		{"interval", []string{"--progress=2"}, "Converted 2/3 files\nConverted 3/3 files\n"},
		{"exact multiple", []string{"--progress=3"}, "Converted 3/3 files\n"},
		{"short batch", []string{"--progress"}, "Converted 3/3 files\n"},
		{"quiet", []string{"--quiet"}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir, out := t.TempDir(), t.TempDir()
			for _, name := range []string{"a.md", "b.md", "c.md"} {
				writeFile(t, filepath.Join(dir, name), "# Title\n")
			}
			writeFile(t, filepath.Join(dir, "skip.txt"), "not Markdown")
			status := captureBatchOutput(t)
			args := append([]string{"batch", dir, "-o", out}, tc.flags...)
			if err := runCommand(t, args...); err != nil {
				t.Fatal(err)
			}
			if got := status.String(); got != tc.want {
				t.Errorf("output = %q, want %q", got, tc.want)
			}
			files, err := os.ReadDir(out)
			if err != nil || len(files) != 3 {
				t.Fatalf("output files = %v, error = %v", files, err)
			}
		})
	}
}

func TestBatchProgressFailure(t *testing.T) {
	dir, out := t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(dir, "a.md"), "# A\n")
	writeFile(t, filepath.Join(dir, "b.md"), "# B\n")
	if err := os.Mkdir(filepath.Join(out, "b.html"), 0o755); err != nil {
		t.Fatal(err)
	}
	status := captureBatchOutput(t)
	if err := runCommand(t, "batch", dir, "-o", out, "--progress=1"); err == nil {
		t.Fatal("expected an error writing b.html")
	}
	if got := status.String(); got != "Converted 1/2 files\n" {
		t.Errorf("progress includes failed conversion: %q", got)
	}
}

func TestBatchQuietPreview(t *testing.T) {
	dir := t.TempDir()
	in := writeFile(t, filepath.Join(dir, "guide.md"), "# Guide\n")
	out := filepath.Join(dir, "out")
	preview := captureBatchOutput(t)
	if err := runCommand(t, "batch", dir, "--quiet", "--dry-run", "-o", out); err != nil {
		t.Fatal(err)
	}
	want := "Dry run: 1 matched\n" + in + " -> " + filepath.Join(out, "guide.html") + "\n"
	if got := preview.String(); got != want {
		t.Errorf("preview = %q, want %q", got, want)
	}
	assertNotExist(t, out)
}

func TestBatchProgressFlags(t *testing.T) {
	for _, flags := range [][]string{{"--progress=0"}, {"--progress=-1"}, {"--progress", "--quiet"}} {
		t.Run(strings.Join(flags, " "), func(t *testing.T) {
			dir := t.TempDir()
			out := filepath.Join(dir, "out")
			args := append([]string{"batch", dir, "-o", out}, flags...)
			if err := runCommand(t, args...); err == nil {
				t.Fatal("expected invalid flags to fail")
			}
			assertNotExist(t, out)
		})
	}
}
