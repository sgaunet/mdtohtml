package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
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
