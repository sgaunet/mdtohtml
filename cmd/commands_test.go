package cmd

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sgaunet/mdtohtml/pkg/pdf"
	"github.com/sgaunet/mdtohtml/pkg/processor"
	"github.com/spf13/cobra"
)

// preserve restores the current value of *p when the test ends.
func preserve[T any](t *testing.T, p *T) {
	t.Helper()
	old := *p
	t.Cleanup(func() { *p = old })
}

// runCommand executes the CLI with args, as main would, and returns its error.
//
// All commands bind their flags to the same package-level variables, and those
// keep their values from one Execute to the next. They are restored when the
// test ends, so call runCommand once per (sub)test, and never in parallel.
func runCommand(t *testing.T, args ...string) error {
	t.Helper()
	_, err := runCommandOutput(t, args...)
	return err
}

// runCommandOutput is like runCommand, and also returns what Cobra printed:
// the error and the usage.
func runCommandOutput(t *testing.T, args ...string) (string, error) {
	t.Helper()

	for _, name := range []string{"progress", "quiet"} {
		preserve(t, &batchCmd.Flags().Lookup(name).Changed)
	}
	for _, p := range []*bool{&smartypants, &latexdashes, &fractions, &safeMode, &noCSS, &recursive, &dryRun, &progress, &quiet, &strict} {
		preserve(t, p)
	}
	preserve(t, &concurrency)
	preserve(t, &patterns)
	for _, p := range []*string{
		&cssFile, &cssURL, &additionalCSSFile, &outputFormat, &pageSize, &marginFlag, &outputDir, &outputTemplate, &reportFormat, &templateFile,
	} {
		preserve(t, p)
	}
	for _, c := range []*cobra.Command{rootCmd, convertCmd, batchCmd, validateCmd} {
		preserve(t, &c.SilenceUsage)
	}

	var out strings.Builder
	rootCmd.SetArgs(args)
	rootCmd.SetOut(&out)
	rootCmd.SetErr(&out)
	t.Cleanup(func() {
		rootCmd.SetArgs(nil)
		rootCmd.SetOut(nil)
		rootCmd.SetErr(nil)
	})
	err := rootCmd.Execute()
	return out.String(), err
}

// errorCase describes a command line that must fail. The error has to wrap
// wantErr when it is set, and to contain wantMsg.
type errorCase struct {
	name    string
	args    []string
	wantErr error
	wantMsg string
}

func (tc errorCase) check(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		t.Fatal("expected an error, got nil")
	}
	if tc.wantErr != nil && !errors.Is(err, tc.wantErr) {
		t.Errorf("error = %v, want wrapping %v", err, tc.wantErr)
	}
	if !strings.Contains(err.Error(), tc.wantMsg) {
		t.Errorf("error = %q, want it to contain %q", err, tc.wantMsg)
	}
}

func writeFile(t *testing.T, path, content string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func assertNotExist(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("%s should not exist (stat error: %v)", path, err)
	}
}

// skipIfRoot skips tests relying on file permissions, which root bypasses.
func skipIfRoot(t *testing.T) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("file permissions are not enforced for root")
	}
}

// convertCommands lists the two ways to convert a single file. They are
// documented as equivalent, so they must pass the same tests.
var convertCommands = []struct {
	name   string
	prefix []string
}{
	{name: "root"},
	{name: "convert", prefix: []string{"convert"}},
}

func TestConvertCommandErrors(t *testing.T) {
	dir := t.TempDir()
	input := writeFile(t, filepath.Join(dir, "in.md"), "# Title\n")
	css := writeFile(t, filepath.Join(dir, "style.css"), "body { color: red; }")
	missing := filepath.Join(dir, "missing")
	output := filepath.Join(dir, "out.html")

	tests := []errorCase{
		{name: "no arguments", args: []string{}, wantMsg: "accepts 2 arg(s), received 0"},
		{name: "one argument", args: []string{input}, wantMsg: "accepts 2 arg(s), received 1"},
		{name: "three arguments", args: []string{input, output, "extra"}, wantMsg: "accepts 2 arg(s), received 3"},
		{name: "unknown flag", args: []string{"--nope", input, output}, wantMsg: "unknown flag: --nope"},
		{name: "missing input", args: []string{missing, output}, wantErr: errFileNotFound, wantMsg: missing},
		{name: "directory as input", args: []string{dir, output}, wantErr: errNotAFile, wantMsg: dir},
		{
			name:    "no-css with css-file",
			args:    []string{"--no-css", "--css-file", css, input, output},
			wantErr: errConflictingCSS,
		},
		{
			name:    "css-file with css-url",
			args:    []string{"--css-file", css, "--css-url", "http://127.0.0.1:1/x.css", input, output},
			wantErr: errBothCSSSourcesProvided,
		},
		{
			name:    "missing css-file",
			args:    []string{"--css-file", missing, input, output},
			wantErr: errCSSFileNotFound,
			wantMsg: missing,
		},
		{
			name:    "missing additional-css",
			args:    []string{"--additional-css", missing, input, output},
			wantErr: errCSSFileNotFound,
			wantMsg: missing,
		},
		{
			name:    "unknown format",
			args:    []string{"--format", "docx", input, output},
			wantErr: errUnknownFormat,
			wantMsg: "docx",
		},
		{
			name:    "invalid PDF margin",
			args:    []string{"--format", "pdf", "--margin", "wide", input, output},
			wantErr: pdf.ErrInvalidMargin,
			wantMsg: "invalid PDF options",
		},
		{
			name:    "unknown PDF page size",
			args:    []string{"--format", "pdf", "--page-size", "B52", input, output},
			wantErr: pdf.ErrUnknownPageSize,
			wantMsg: "invalid PDF options",
		},
		{
			name:    "output in a missing directory",
			args:    []string{input, filepath.Join(missing, "out.html")},
			wantErr: os.ErrNotExist,
			wantMsg: "conversion failed",
		},
	}

	for _, command := range convertCommands {
		for _, tt := range tests {
			t.Run(command.name+"/"+tt.name, func(t *testing.T) {
				args := append([]string{}, command.prefix...)
				tt.check(t, runCommand(t, append(args, tt.args...)...))
				assertNotExist(t, output)
			})
		}
	}
}

func TestConvertCommand(t *testing.T) {
	const markdown = "# Title\n\n<script>alert(1)</script>\n"

	tests := []struct {
		name       string
		flags      []string
		output     string
		wantPrefix string
		want       []string
		notWant    []string
	}{
		{
			name:       "html by default",
			output:     "out.html",
			wantPrefix: "<!DOCTYPE html>",
			want:       []string{"<title>Title</title>", "<style>", "<script>alert(1)</script>"},
		},
		{
			name:       "safe-mode drops raw HTML",
			flags:      []string{"--safe-mode"},
			output:     "out.html",
			wantPrefix: "<!DOCTYPE html>",
			want:       []string{"raw HTML omitted"},
			notWant:    []string{"<script>"},
		},
		{
			name:       "no-css",
			flags:      []string{"--no-css"},
			output:     "out.html",
			wantPrefix: "<!DOCTYPE html>",
			notWant:    []string{"<style>"},
		},
		{
			name:       "pdf inferred from the output extension",
			output:     "out.pdf",
			wantPrefix: "%PDF-",
		},
		{
			name:       "explicit format wins over the extension",
			flags:      []string{"--format", "html"},
			output:     "out.pdf",
			wantPrefix: "<!DOCTYPE html>",
		},
	}

	for _, command := range convertCommands {
		for _, tt := range tests {
			t.Run(command.name+"/"+tt.name, func(t *testing.T) {
				dir := t.TempDir()
				input := writeFile(t, filepath.Join(dir, "in.md"), markdown)
				output := filepath.Join(dir, tt.output)

				args := append([]string{}, command.prefix...)
				args = append(args, tt.flags...)
				if err := runCommand(t, append(args, input, output)...); err != nil {
					t.Fatalf("unexpected error: %v", err)
				}

				got := readFile(t, output)
				if !strings.HasPrefix(got, tt.wantPrefix) {
					t.Errorf("output starts with %.20q, want %q", got, tt.wantPrefix)
				}
				for _, s := range tt.want {
					if !strings.Contains(got, s) {
						t.Errorf("output does not contain %q", s)
					}
				}
				for _, s := range tt.notWant {
					if strings.Contains(got, s) {
						t.Errorf("output should not contain %q", s)
					}
				}
			})
		}
	}
}

func TestBatchCommandErrors(t *testing.T) {
	dir := t.TempDir()
	docs := filepath.Join(dir, "docs")
	file := writeFile(t, filepath.Join(docs, "a.md"), "# A\n")
	css := writeFile(t, filepath.Join(dir, "style.css"), "body { color: red; }")
	missing := filepath.Join(dir, "missing")
	out := filepath.Join(dir, "out")

	tests := []errorCase{
		{name: "no arguments", args: []string{}, wantMsg: "accepts 1 arg(s), received 0"},
		{name: "two arguments", args: []string{docs, docs}, wantMsg: "accepts 1 arg(s), received 2"},
		{name: "missing directory", args: []string{missing}, wantErr: errDirNotFound, wantMsg: missing},
		{name: "file as input", args: []string{file}, wantErr: errNotADir, wantMsg: file},
		{
			name:    "no-css with css-file",
			args:    []string{"--no-css", "--css-file", css, docs},
			wantErr: errConflictingCSS,
		},
		{name: "unknown format", args: []string{"--format", "docx", docs}, wantErr: errUnknownFormat, wantMsg: "docx"},
		{
			name:    "invalid PDF margin",
			args:    []string{"--format", "pdf", "--margin", "wide", docs},
			wantErr: pdf.ErrInvalidMargin,
			wantMsg: "invalid PDF options",
		},
		{
			name:    "unknown output variable",
			args:    []string{"--output-template", "{title}", docs},
			wantErr: processor.ErrInvalidOutputTemplate,
		},
		{
			name:    "template with a directory",
			args:    []string{"--dry-run", "--output-template", "sub/{name}", docs},
			wantErr: processor.ErrInvalidOutputTemplate,
		},
		{
			name:    "template with a backslash",
			args:    []string{"--output-template", `sub\{name}`, docs},
			wantErr: processor.ErrInvalidOutputTemplate,
		},
		{
			name:    "template with a stray brace",
			args:    []string{"--output-template", "{name}}", docs},
			wantErr: processor.ErrInvalidOutputTemplate,
		},
		{
			name:    "invalid pattern before a valid one",
			args:    []string{"-p", "[", "--pattern", "*.md", docs},
			wantErr: processor.ErrInvalidPattern,
			wantMsg: "[",
		},
		{
			name:    "malformed pattern",
			args:    []string{"--pattern", "[", docs},
			wantErr: processor.ErrInvalidPattern,
			wantMsg: "batch processing failed",
		},
		{
			name:    "empty pattern",
			args:    []string{"--pattern", "", docs},
			wantErr: processor.ErrInvalidPattern,
			wantMsg: "the pattern is empty",
		},
		{
			name:    "pattern outside the input directory",
			args:    []string{"--pattern", "../*.md", docs},
			wantErr: processor.ErrInvalidPattern,
			wantMsg: "'../*.md'",
		},
		{
			name:    "recursive with a pattern outside the input directory",
			args:    []string{"--recursive", "--pattern", "../*.md", docs},
			wantErr: processor.ErrInvalidPattern,
			wantMsg: "'../*.md'",
		},
		{
			name:    "double star without recursive",
			args:    []string{"--pattern", "**/*.md", docs},
			wantErr: processor.ErrInvalidPattern,
			wantMsg: "'**'",
		},
		{
			name:    "dry run rejects conflicting CSS flags",
			args:    []string{"--dry-run", "--no-css", "--css-file", css, docs},
			wantErr: errConflictingCSS,
		},
		{
			name:    "dry run rejects malformed pattern",
			args:    []string{"--dry-run", "--pattern", "[", docs},
			wantErr: processor.ErrInvalidPattern,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Always set --out-dir: it defaults to the working directory.
			tt.check(t, runCommand(t, append([]string{"batch", "--out-dir", out}, tt.args...)...))
			assertNotExist(t, out)
		})
	}

	t.Run("out-dir below a regular file", func(t *testing.T) {
		tc := errorCase{wantMsg: "error creating output directory"}
		tc.check(t, runCommand(t, "batch", "--out-dir", filepath.Join(file, "out"), docs))
	})

	t.Run("dangling symlink as input file", func(t *testing.T) {
		input := t.TempDir()
		if err := os.Symlink("gone.txt", filepath.Join(input, "dangling.md")); err != nil {
			t.Skipf("cannot create symbolic links: %v", err)
		}
		tc := errorCase{wantErr: os.ErrNotExist, wantMsg: "dangling.md"}
		tc.check(t, runCommand(t, "batch", "--out-dir", t.TempDir(), input))
	})
}

func TestBatchCommand(t *testing.T) {
	tests := []struct {
		name       string
		flags      []string
		wantPrefix string
		want       []string
		notWant    []string
	}{
		{
			name:       "flat",
			wantPrefix: "<!DOCTYPE html>",
			want:       []string{"top.html"},
			notWant:    []string{"sub/inner.html", "notes.html"},
		},
		{
			name:       "custom PDF names",
			flags:      []string{"--recursive", "--output-template", "draft-{name}", "--format", "pdf"},
			wantPrefix: "%PDF-",
			want:       []string{"draft-top.pdf", "sub/draft-inner.pdf"},
			notWant:    []string{"top.pdf", "sub/inner.pdf"},
		},
		{
			name:       "recursive",
			flags:      []string{"--recursive"},
			wantPrefix: "<!DOCTYPE html>",
			want:       []string{"top.html", "sub/inner.html"},
			notWant:    []string{"notes.html"},
		},
		{
			name:       "pattern",
			flags:      []string{"--pattern", "*.txt"},
			wantPrefix: "<!DOCTYPE html>",
			want:       []string{"notes.html"},
			notWant:    []string{"top.html"},
		},
		{
			name:       "pdf",
			flags:      []string{"--format", "pdf"},
			wantPrefix: "%PDF-",
			want:       []string{"top.pdf"},
			notWant:    []string{"top.html"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input, out := t.TempDir(), t.TempDir()
			writeFile(t, filepath.Join(input, "top.md"), "# Top\n")
			writeFile(t, filepath.Join(input, "notes.txt"), "# Notes\n")
			writeFile(t, filepath.Join(input, "sub", "inner.md"), "# Inner\n")

			args := append([]string{"batch", "--out-dir", out}, tt.flags...)
			if err := runCommand(t, append(args, input)...); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			for _, name := range tt.want {
				if got := readFile(t, filepath.Join(out, name)); !strings.HasPrefix(got, tt.wantPrefix) {
					t.Errorf("%s starts with %.20q, want %q", name, got, tt.wantPrefix)
				}
			}
			for _, name := range tt.notWant {
				assertNotExist(t, filepath.Join(out, name))
			}
		})
	}
}

func TestValidateCommand(t *testing.T) {
	dir := t.TempDir()
	valid := writeFile(t, filepath.Join(dir, "valid.md"), "# Title\n")
	missing := filepath.Join(dir, "missing.md")

	t.Run("valid file", func(t *testing.T) {
		if err := runCommand(t, "validate", valid); err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	})

	other := writeFile(t, filepath.Join(dir, "other.md"), "# Other\n")
	reports := fmt.Sprintf("✓ %s is valid Markdown\n✓ %s is valid Markdown\n", valid, other)

	t.Run("several files", func(t *testing.T) {
		got, err := runCommandOutput(t, "validate", valid, other)
		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}
		if got != reports {
			t.Errorf("output = %q, want %q", got, reports)
		}
	})

	// The failures do not stop the validation, and are all reported.
	t.Run("several files with failures", func(t *testing.T) {
		got, err := runCommandOutput(t, "validate", valid, missing, dir, other)
		errorCase{wantErr: errFileNotFound, wantMsg: missing}.check(t, err)
		errorCase{wantErr: errNotAFile, wantMsg: dir}.check(t, err)
		if !strings.HasPrefix(got, reports) {
			t.Errorf("output = %q, want it to start with %q", got, reports)
		}
	})

	tests := []errorCase{
		{name: "no arguments", args: []string{}, wantMsg: "requires at least 1 arg(s), only received 0"},
		{name: "missing file", args: []string{missing}, wantErr: errFileNotFound, wantMsg: missing},
		{name: "directory as input", args: []string{dir}, wantErr: errNotAFile, wantMsg: dir},
		{name: "unknown format", args: []string{"--format", "html", missing}, wantErr: errUnknownReportFormat, wantMsg: "html"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.check(t, runCommand(t, append([]string{"validate"}, tt.args...)...))
		})
	}

	t.Run("unreadable file", func(t *testing.T) {
		skipIfRoot(t)
		unreadable := writeFile(t, filepath.Join(t.TempDir(), "unreadable.md"), "# Title\n")
		if err := os.Chmod(unreadable, 0); err != nil {
			t.Fatal(err)
		}
		tc := errorCase{wantErr: os.ErrPermission, wantMsg: "validation failed for " + unreadable}
		tc.check(t, runCommand(t, "validate", unreadable))
	})
}

// TestValidateReport checks how the problems are reported. The rules are tested in
// pkg/validator.
func TestValidateReport(t *testing.T) {
	t.Chdir(t.TempDir())
	writeFile(t, "valid.md", "# Title\n\n![logo](img/logo.png)\n")
	writeFile(t, "img/logo.png", "")
	writeFile(t, "docs/one.md", "```\ncode\n")
	// The image is next to the other file, not to this one.
	writeFile(t, "docs/two.md", "Text <b>\n[a][b]\n\n![logo](img/logo.png)\n")

	const (
		textReport = `✓ valid.md is valid Markdown
docs/one.md:1:1: code fence is not closed (unclosed-fence)
⚠ docs/one.md has 1 problem
docs/two.md:2:1: no definition for the reference "b" (undefined-reference)
docs/two.md:4:1: image file "img/logo.png" not found (missing-image)
⚠ docs/two.md has 2 problems
`
		jsonReport = `{
  "files": [
    {
      "path": "valid.md",
      "problems": []
    },
    {
      "path": "docs/one.md",
      "problems": [
        {
          "line": 1,
          "column": 1,
          "rule": "unclosed-fence",
          "message": "code fence is not closed"
        }
      ]
    }
  ]
}
`
		jsonError = `{
  "files": [
    {
      "path": "<missing>.md",
      "error": "input file not found: <missing>.md",
      "problems": []
    }
  ]
}
`
	)
	files := []string{"valid.md", "docs/one.md", "docs/two.md"}

	tests := []struct {
		name string
		args []string
		// want is the report, which the error follows.
		want     string
		wantErrs []error
		wantMsg  string
	}{
		{name: "text", args: files, want: textReport},
		{name: "strict", args: append([]string{"--strict"}, files...), want: textReport,
			wantErrs: []error{errProblemsFound}, wantMsg: "problems found in 2 files"},
		{name: "strict, one file", args: []string{"--strict", "docs/one.md"},
			want:     "docs/one.md:1:1: code fence is not closed (unclosed-fence)\n⚠ docs/one.md has 1 problem\n",
			wantErrs: []error{errProblemsFound}, wantMsg: "problems found in 1 file"},
		{name: "strict, no problem", args: []string{"--strict", "valid.md"}, want: "✓ valid.md is valid Markdown\n"},
		{name: "strict, missing file", args: []string{"--strict", "missing.md", "docs/two.md", "valid.md"},
			want:     textReport[strings.Index(textReport, "docs/two.md"):] + "✓ valid.md is valid Markdown\n",
			wantErrs: []error{errFileNotFound, errProblemsFound}, wantMsg: "missing.md\nproblems found in 1 file"},
		{name: "json", args: []string{"--format", "json", "valid.md", "docs/one.md"}, want: jsonReport},
		{name: "json, strict", args: []string{"--format=JSON", "--strict", "valid.md", "docs/one.md"}, want: jsonReport,
			wantErrs: []error{errProblemsFound}, wantMsg: "problems found in 1 file"},
		{name: "json, missing file", args: []string{"--format", "json", "<missing>.md"}, want: jsonError,
			wantErrs: []error{errFileNotFound}, wantMsg: "<missing>.md"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := runCommandOutput(t, append([]string{"validate"}, tt.args...)...)
			want := tt.want
			if tt.wantErrs == nil {
				if err != nil {
					t.Errorf("unexpected error: %v", err)
				}
			} else {
				for _, wantErr := range tt.wantErrs {
					errorCase{wantErr: wantErr, wantMsg: tt.wantMsg}.check(t, err)
				}
				want += "Error: " + err.Error() + "\n"
			}
			if got != want {
				t.Errorf("output = %q, want %q", got, want)
			}
		})
	}
}

// TestUsageOnErrors checks that the usage is printed when the command line is
// wrong, and does not hide the message of the other errors.
func TestUsageOnErrors(t *testing.T) {
	dir := t.TempDir()
	input := writeFile(t, filepath.Join(dir, "in.md"), "# Title\n")
	missing := filepath.Join(dir, "missing")
	output := filepath.Join(dir, "out.html")

	tests := []struct {
		name      string
		args      []string
		wantUsage bool
	}{
		{name: "root/no arguments", args: []string{}, wantUsage: true},
		{name: "root/unknown flag", args: []string{"--nope", input, output}, wantUsage: true},
		{name: "root/invalid flag value", args: []string{"--no-css=maybe", input, output}, wantUsage: true},
		{name: "convert/one argument", args: []string{"convert", input}, wantUsage: true},
		{name: "batch/no arguments", args: []string{"batch"}, wantUsage: true},
		{name: "validate/unknown flag", args: []string{"validate", "--nope", input}, wantUsage: true},

		{name: "root/missing input", args: []string{missing, output}},
		{name: "root/missing css-file", args: []string{"--css-file", missing, input, output}},
		{name: "convert/unknown format", args: []string{"convert", "--format", "docx", input, output}},
		{name: "convert/conversion error", args: []string{"convert", input, filepath.Join(missing, "out.html")}},
		{name: "batch/missing directory", args: []string{"batch", "--out-dir", missing, missing}},
		{name: "batch/empty pattern", args: []string{"batch", "--out-dir", missing, "--pattern", "", dir}},
		{name: "validate/missing file", args: []string{"validate", missing}},
		{name: "validate/unknown format", args: []string{"validate", "--format", "pdf", input}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := runCommandOutput(t, tt.args...)
			if err == nil {
				t.Fatal("expected an error, got nil")
			}
			message := "Error: " + err.Error() + "\n"
			if !tt.wantUsage {
				if got != message {
					t.Errorf("output = %q, want only %q", got, message)
				}
				return
			}
			if !strings.HasPrefix(got, message) || !strings.Contains(got, "Usage:") {
				t.Errorf("output = %q, want %q and the usage", got, message)
			}
		})
	}
}

// TestHelpExamples runs the examples of the help texts.
func TestHelpExamples(t *testing.T) {
	for _, c := range []*cobra.Command{rootCmd, convertCmd, batchCmd, validateCmd} {
		if c.Example == "" {
			t.Errorf("%s has no example", c.Name())
			continue
		}
		for line := range strings.Lines(c.Example) {
			example := strings.TrimSpace(line)
			t.Run(example, func(t *testing.T) {
				dir := t.TempDir()
				for _, name := range []string{"README.md", "input.md", "document.md", "docs/a.md"} {
					writeFile(t, filepath.Join(dir, filepath.FromSlash(name)), "# Title\n")
				}
				writeFile(t, filepath.Join(dir, "page.html"), pageTemplate)
				t.Chdir(dir)

				// The quotes only protect the patterns from the shell.
				args := strings.Fields(strings.ReplaceAll(example, `"`, ""))
				if args[0] != rootCmd.Name() {
					t.Fatalf("the example does not start with %q", rootCmd.Name())
				}
				if err := runCommand(t, args[1:]...); err != nil {
					t.Errorf("the example fails: %v", err)
				}
			})
		}
	}
}
