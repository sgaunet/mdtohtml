package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBatchProgress(t *testing.T) {
	for _, flag := range []string{"--progress", "--quiet", "-q"} {
		t.Run(flag, func(t *testing.T) {
			dir, out := t.TempDir(), t.TempDir()
			for _, name := range []string{"a.md", "b.md", "c.md"} {
				writeFile(t, filepath.Join(dir, name), "# Title\n")
			}
			writeFile(t, filepath.Join(dir, "skip.txt"), "not Markdown")
			status := captureBatchOutput(t)
			if err := runCommand(t, "batch", dir, "-o", out, flag); err != nil {
				t.Fatal(err)
			}
			want := ""
			if flag == "--progress" {
				want = "Converting 0/3\nConverting 1/3\nConverting 2/3\nConverting 3/3\n" +
					"Successfully converted 3 files to '" + out + "'\n"
			}
			if got := status.String(); got != want {
				t.Errorf("output = %q, want %q", got, want)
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
	writeFile(t, filepath.Join(dir, "c.md"), "# C\n")
	if err := os.Mkdir(filepath.Join(out, "b.html"), 0o755); err != nil {
		t.Fatal(err)
	}
	status := captureBatchOutput(t)
	if err := runCommand(t, "batch", dir, "-o", out, "--progress"); err == nil || !strings.Contains(err.Error(), "b.md") {
		t.Fatalf("expected an error converting b.md, got %v", err)
	}
	if got := status.String(); got != "Converting 0/3\nConverting 1/3\n" {
		t.Errorf("unexpected progress before failure: %q", got)
	}
	if _, err := os.Stat(filepath.Join(out, "a.html")); err != nil {
		t.Fatal(err)
	}
	assertNotExist(t, filepath.Join(out, "c.html"))
}

func TestBatchProgressTerminal(t *testing.T) {
	for _, tc := range []struct {
		name string
		done int
		want string
	}{
		{"complete", 2, "Converting 0/2\rConverting 1/2\rConverting 2/2\n"},
		{"interrupted", 1, "Converting 0/2\rConverting 1/2\n"},
		{"not started", -1, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out strings.Builder
			counter := batchProgress{out: &out, terminal: true}
			for i := 0; i <= tc.done; i++ {
				counter.update(i, 2)
			}
			if tc.done == 2 && out.String() != tc.want {
				t.Errorf("counter line still open before summary: %q", out.String())
			}
			counter.finish()
			if got := out.String(); got != tc.want {
				t.Errorf("output = %q, want %q", got, tc.want)
			}
		})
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
	for _, flags := range [][]string{{"--progress=50"}, {"--progress", "--quiet"}} {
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
