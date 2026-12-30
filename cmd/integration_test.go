package cmd

import (
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sgaunet/mdtohtml/pkg/converter"
	"github.com/sgaunet/mdtohtml/pkg/processor"
)

// These tests run the CLI with several flags at once. Single flags and
// invalid command lines are covered in commands_test.go.

const (
	baseCSS  = "body { color: red; }"
	extraCSS = "p { margin: 0; }"
	// defaultCSS only appears in the embedded GitHub stylesheet.
	defaultCSS = ".octicon"

	// flagsMarkdown has something to convert for every flag changing the body.
	flagsMarkdown = "# Title\n\n" +
		"He said \"hi\" -- then --- a - b ... 1/2\n\n" +
		"<script>alert(1)</script>\n"
	rawScript = "<script>alert(1)</script>"

	// The paragraph of flagsMarkdown, with all the typography flags on and off.
	smartText = "<p>He said &ldquo;hi&rdquo; &ndash; then &mdash; a - b &hellip; &frac12;</p>"
	plainText = "<p>He said &quot;hi&quot; -- then --- a - b ... 1/2</p>"
)

// cssFlags holds the values for the CSS flags.
type cssFlags struct {
	file, extra, url string
}

func newCSSFlags(t *testing.T) cssFlags {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, baseCSS)
	}))
	t.Cleanup(srv.Close)

	dir := t.TempDir()
	return cssFlags{
		file:  writeFile(t, filepath.Join(dir, "base.css"), baseCSS),
		extra: writeFile(t, filepath.Join(dir, "extra.css"), extraCSS),
		url:   srv.URL + "/base.css",
	}
}

// styleBlock returns the <style> element expected for the given stylesheets.
func styleBlock(css ...string) string {
	return "<style>\n" + strings.Join(css, "\n") + "\n</style>"
}

// outputCase describes the expected content of a converted file.
type outputCase struct {
	name    string
	flags   []string
	want    []string
	notWant []string
}

func (tc outputCase) check(t *testing.T, path string) {
	t.Helper()
	got := readFile(t, path)
	for _, s := range tc.want {
		if !strings.Contains(got, s) {
			t.Errorf("%s does not contain %q", filepath.Base(path), s)
		}
	}
	for _, s := range tc.notWant {
		if strings.Contains(got, s) {
			t.Errorf("%s should not contain %q", filepath.Base(path), s)
		}
	}
}

// listFiles returns the slash-separated paths of the files below dir, sorted.
func listFiles(t *testing.T, dir string) []string {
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

func TestConvertFlagCombinations(t *testing.T) {
	css := newCSSFlags(t)

	html := []outputCase{
		{
			name:    "css-file with additional-css",
			flags:   []string{"--css-file", css.file, "--additional-css", css.extra},
			want:    []string{styleBlock(baseCSS, extraCSS)},
			notWant: []string{defaultCSS},
		},
		{
			name:    "css-url",
			flags:   []string{"--css-url", css.url},
			want:    []string{styleBlock(baseCSS)},
			notWant: []string{defaultCSS},
		},
		{
			name:    "css-url with additional-css",
			flags:   []string{"--css-url", css.url, "--additional-css", css.extra},
			want:    []string{styleBlock(baseCSS, extraCSS)},
			notWant: []string{defaultCSS},
		},
		{
			name:    "no-css wins over additional-css",
			flags:   []string{"--no-css", "--additional-css", css.extra},
			want:    []string{smartText},
			notWant: []string{"<style>", extraCSS},
		},
		{
			name:    "safe-mode with css-file and additional-css",
			flags:   []string{"--safe-mode", "--css-file", css.file, "--additional-css", css.extra},
			want:    []string{styleBlock(baseCSS, extraCSS), "raw HTML omitted"},
			notWant: []string{rawScript, defaultCSS},
		},
		{
			name:    "safe-mode keeps typography",
			flags:   []string{"--safe-mode"},
			want:    []string{smartText},
			notWant: []string{rawScript},
		},
		{
			name:  "all typography on",
			flags: []string{"--smartypants", "--latexdashes", "--fractions"},
			want:  []string{smartText},
		},
		{
			name:  "all typography off",
			flags: []string{"--smartypants=false", "--latexdashes=false", "--fractions=false"},
			want:  []string{plainText},
		},
		{
			name:  "smartypants off keeps fractions",
			flags: []string{"--smartypants=false"},
			want:  []string{"<p>He said &quot;hi&quot; -- then --- a - b ... &frac12;</p>"},
		},
		{
			name:  "latexdashes needs smartypants",
			flags: []string{"--smartypants=false", "--latexdashes", "--fractions=false"},
			want:  []string{plainText},
		},
		{
			name:  "latexdashes off",
			flags: []string{"--latexdashes=false"},
			want:  []string{"<p>He said &ldquo;hi&rdquo; &mdash; then &mdash; a &ndash; b &hellip; &frac12;</p>"},
		},
		{
			name:  "fractions off",
			flags: []string{"--fractions=false"},
			want:  []string{"<p>He said &ldquo;hi&rdquo; &ndash; then &mdash; a - b &hellip; 1/2</p>"},
		},
		{
			name: "everything plain",
			flags: []string{
				"--no-css", "--safe-mode", "--smartypants=false", "--latexdashes=false", "--fractions=false",
			},
			want:    []string{plainText, "<title>Title</title>"},
			notWant: []string{"<style>", rawScript},
		},
		{
			name:  "PDF options do not affect html",
			flags: []string{"--format", "html", "--page-size", "Letter", "--margin", "1in"},
			want:  []string{"<!DOCTYPE html>", smartText, defaultCSS},
		},
	}

	pageCSS := writeFile(t, filepath.Join(t.TempDir(), "page.css"), "@page { size: letter; margin: 10%; }")
	pdf := []outputCase{
		{
			name:  "default page size",
			flags: []string{"--margin", "2cm"},
			want:  []string{"%PDF-", "/MediaBox [0 0 595.28 841.89]"},
		},
		{
			name:  "inferred format with page-size and margin",
			flags: []string{"--page-size", "Letter", "--margin", "1in"},
			want:  []string{"%PDF-", "/MediaBox [0 0 612.0 792.0]"},
		},
		{
			name:  "explicit format with page-size and margin",
			flags: []string{"--format", "pdf", "--page-size", "legal", "--margin", "0"},
			want:  []string{"%PDF-", "/MediaBox [0 0 612.0 1008.0]"},
		},
		{
			name:  "page rule with page-size",
			flags: []string{"--additional-css", pageCSS, "--page-size", "Legal"},
			want:  []string{"%PDF-", "/MediaBox [0 0 612.0 792.0]"},
		},
		{
			name: "CSS, safe-mode and typography",
			flags: []string{
				"--css-file", css.file, "--additional-css", css.extra, "--safe-mode",
				"--latexdashes=false", "--page-size", "Letter",
			},
			want: []string{"%PDF-", "/MediaBox [0 0 612.0 792.0]"},
		},
		{
			name:  "no-css",
			flags: []string{"--no-css", "--page-size", "Letter"},
			want:  []string{"%PDF-", "/MediaBox [0 0 612.0 792.0]"},
		},
	}

	for _, command := range convertCommands {
		for ext, tests := range map[string][]outputCase{"html": html, "pdf": pdf} {
			for _, tt := range tests {
				t.Run(command.name+"/"+ext+"/"+tt.name, func(t *testing.T) {
					dir := t.TempDir()
					input := writeFile(t, filepath.Join(dir, "in.md"), flagsMarkdown)
					output := filepath.Join(dir, "out."+ext)

					args := slices.Concat(command.prefix, tt.flags, []string{input, output})
					if err := runCommand(t, args...); err != nil {
						t.Fatalf("unexpected error: %v", err)
					}
					tt.check(t, output)
				})
			}
		}
	}
}

// TestTitleIsEscaped checks that a heading cannot add markup to the <head>. The
// body is sanitized by safe-mode, but the title takes another path.
func TestTitleIsEscaped(t *testing.T) {
	const script = "<script>alert(1)</script>"

	tests := []struct {
		outputCase

		markdown string
	}{
		{
			name:     "script in a heading",
			markdown: "# " + script + "\n",
			flags:    []string{"--safe-mode"},
			want:     []string{"<title>alert(1)</title>"},
			notWant:  []string{"<script"},
		},
		{
			name:     "script in the code of a heading",
			markdown: "# Using `" + script + "`\n",
			want:     []string{"<title>Using &lt;script&gt;alert(1)&lt;/script&gt;</title>"},
			notWant:  []string{"<script"},
		},
		{
			name:     "script written with entities",
			markdown: "# &lt;script&gt;alert(1)&lt;/script&gt;\n",
			want:     []string{"<title>&lt;script&gt;alert(1)&lt;/script&gt;</title>"},
			notWant:  []string{"<script"},
		},
		{
			name:     "script in an underlined heading",
			markdown: "a " + script + "\n===\n",
			flags:    []string{"--safe-mode"},
			want:     []string{"<title>a alert(1)</title>"},
			notWant:  []string{"<script"},
		},
		{
			name:     "heading closing the title",
			markdown: "# x`</title>" + script + "`\n",
			flags:    []string{"--safe-mode", "--no-css"},
			want:     []string{"<title>x&lt;/title&gt;&lt;script&gt;alert(1)&lt;/script&gt;</title>"},
			notWant:  []string{"<script"},
		},
		{
			name:     "heading closing the head keeps the CSS out of the title",
			markdown: "# Using `</head>`\n",
			want:     []string{"<title>Using &lt;/head&gt;</title>\n<style>\n"},
		},
	}

	for _, command := range convertCommands {
		for _, tt := range tests {
			t.Run(command.name+"/"+tt.name, func(t *testing.T) {
				dir := t.TempDir()
				input := writeFile(t, filepath.Join(dir, "in.md"), tt.markdown)
				output := filepath.Join(dir, "out.html")

				args := slices.Concat(command.prefix, tt.flags, []string{input, output})
				if err := runCommand(t, args...); err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				tt.check(t, output)
			})
		}
	}
}

// TestTitleMatchesHeading checks that the title is the text of the rendered
// heading, with the typography the flags ask for.
func TestTitleMatchesHeading(t *testing.T) {
	const markdown = "![Badge](badge.svg)\n\n# Don't **panic** -- a - b, `1/2` or 1/2 #\n"

	tests := []outputCase{
		{
			name: "default typography",
			want: []string{"<title>Don’t panic – a - b, 1/2 or ½</title>"},
		},
		{
			name:  "latexdashes off",
			flags: []string{"--latexdashes=false"},
			want:  []string{"<title>Don’t panic — a – b, 1/2 or ½</title>"},
		},
		{
			name:  "fractions off",
			flags: []string{"--fractions=false"},
			want:  []string{"<title>Don’t panic – a - b, 1/2 or 1/2</title>"},
		},
		{
			name:  "no typography",
			flags: []string{"--smartypants=false", "--fractions=false"},
			want:  []string{"<title>Don&#39;t panic -- a - b, 1/2 or 1/2</title>"},
		},
	}

	for _, command := range convertCommands {
		for _, tt := range tests {
			t.Run(command.name+"/"+tt.name, func(t *testing.T) {
				dir := t.TempDir()
				input := writeFile(t, filepath.Join(dir, "in.md"), markdown)
				output := filepath.Join(dir, "out.html")

				args := slices.Concat(command.prefix, tt.flags, []string{input, output})
				if err := runCommand(t, args...); err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				tt.check(t, output)
			})
		}
	}
}

// TestFlagPositions checks that flags work wherever the user puts them.
func TestFlagPositions(t *testing.T) {
	dir := t.TempDir()
	input := writeFile(t, filepath.Join(dir, "in.md"), flagsMarkdown)
	output := filepath.Join(dir, "out.html")

	tests := []struct {
		name string
		args []string
	}{
		{name: "root, before the arguments", args: []string{"--no-css", "--fractions=false", input, output}},
		{name: "root, between the arguments", args: []string{"--no-css", input, "--fractions=false", output}},
		{name: "root, after the arguments", args: []string{input, output, "--no-css", "--fractions=false"}},
		{name: "convert, before the subcommand", args: []string{"--no-css", "--fractions=false", "convert", input, output}},
		{name: "convert, around the subcommand", args: []string{"--no-css", "convert", "--fractions=false", input, output}},
		{name: "convert, after the arguments", args: []string{"convert", input, output, "--no-css", "--fractions=false"}},
		{name: "batch, after the arguments", args: []string{"batch", dir, "--out-dir", dir, "--no-css", "--fractions=false"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := runCommand(t, tt.args...); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			path := output
			if tt.args[0] == "batch" {
				path = filepath.Join(dir, "in.html")
			}
			outputCase{want: []string{" 1/2</p>"}, notWant: []string{"<style>"}}.check(t, path)
		})
	}
}

func TestBatchFlagCombinations(t *testing.T) {
	css := newCSSFlags(t)

	tests := []struct {
		outputCase

		files []string // the exact files expected in the output directory
	}{
		{
			name:  "overlapping patterns",
			flags: []string{"-p", "*.markdown", "--pattern", "*.md", "-p", "top.*"},
			want:  []string{smartText, defaultCSS},
			files: []string{"other.html", "top.html"},
		},
		{
			name:  "patterns differing by case",
			flags: []string{"-p", "*.md", "-p", "TOP.md"},
			want:  []string{smartText, defaultCSS},
			files: []string{"top.html"},
		},
		{
			name:  "recursive name and path patterns",
			flags: []string{"-r", "-p", "*.markdown", "-p", "sub/**/*.m*"},
			want:  []string{smartText, defaultCSS},
			files: []string{"other.html", "sub/deep/leaf.html", "sub/inner.html"},
		},
		{
			name:  "recursive with pattern",
			flags: []string{"--recursive", "--pattern", "*.markdown"},
			want:  []string{smartText, defaultCSS},
			files: []string{"other.html", "sub/deep/leaf.html"},
		},
		{
			name:  "short flags",
			flags: []string{"-r", "-p", "*.markdown"},
			want:  []string{smartText, defaultCSS},
			files: []string{"other.html", "sub/deep/leaf.html"},
		},
		{
			name:  "pattern with a directory",
			flags: []string{"--pattern", "sub/*.md"},
			want:  []string{smartText, defaultCSS},
			files: []string{"sub/inner.html"},
		},
		{
			name:  "recursive with a directory in the pattern",
			flags: []string{"--recursive", "--pattern", "sub/*.md"},
			want:  []string{smartText, defaultCSS},
			files: []string{"sub/inner.html"},
		},
		{
			name:  "recursive with a double star in the pattern",
			flags: []string{"--recursive", "--pattern", "sub/**/*.m*"},
			want:  []string{smartText, defaultCSS},
			files: []string{"sub/deep/leaf.html", "sub/inner.html"},
		},
		{
			name:  "recursive pdf with page-size and margin",
			flags: []string{"--recursive", "--format", "pdf", "--page-size", "Letter", "--margin", "1in"},
			want:  []string{"%PDF-", "/MediaBox [0 0 612.0 792.0]"},
			files: []string{"sub/inner.pdf", "top.pdf"},
		},
		{
			name:    "recursive with css-file and additional-css",
			flags:   []string{"--recursive", "--css-file", css.file, "--additional-css", css.extra},
			want:    []string{styleBlock(baseCSS, extraCSS)},
			notWant: []string{defaultCSS},
			files:   []string{"sub/inner.html", "top.html"},
		},
		{
			name:    "css-url with additional-css",
			flags:   []string{"--css-url", css.url, "--additional-css", css.extra},
			want:    []string{styleBlock(baseCSS, extraCSS)},
			notWant: []string{defaultCSS},
			files:   []string{"top.html"},
		},
		{
			name:    "recursive with safe-mode and no-css",
			flags:   []string{"--recursive", "--safe-mode", "--no-css"},
			want:    []string{"raw HTML omitted", smartText},
			notWant: []string{rawScript, "<style>"},
			files:   []string{"sub/inner.html", "top.html"},
		},
		{
			name:  "smartypants and fractions off",
			flags: []string{"--smartypants=false", "--fractions=false"},
			want:  []string{plainText},
			files: []string{"top.html"},
		},
		{
			name:  "recursive with latexdashes off",
			flags: []string{"--recursive", "--latexdashes=false"},
			want:  []string{"&mdash; then &mdash; a &ndash; b"},
			files: []string{"sub/inner.html", "top.html"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input, out := t.TempDir(), filepath.Join(t.TempDir(), "new", "out")
			for _, name := range []string{"top.md", "other.markdown", "sub/inner.md", "sub/deep/leaf.markdown"} {
				writeFile(t, filepath.Join(input, filepath.FromSlash(name)), flagsMarkdown)
			}

			args := slices.Concat([]string{"batch", "-o", out}, tt.flags, []string{input})
			if err := runCommand(t, args...); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if got := listFiles(t, out); !slices.Equal(got, tt.files) {
				t.Fatalf("output files = %v, want %v", got, tt.files)
			}
			for _, name := range tt.files {
				tt.check(t, filepath.Join(out, filepath.FromSlash(name)))
			}
		})
	}
}

// captureBatchOutput collects what the batch command writes to its output,
// which runCommand discards by default.
func captureBatchOutput(t *testing.T) *strings.Builder {
	t.Helper()
	var out strings.Builder
	batchCmd.SetOut(&out)
	t.Cleanup(func() { batchCmd.SetOut(nil) })
	return &out
}

// TestBatchDryRun checks that a dry run prints the planned conversions, and
// neither writes files nor loads the CSS.
func TestBatchDryRun(t *testing.T) {
	t.Run("multiple patterns keep literal commas and list each match once", func(t *testing.T) {
		dir := t.TempDir()
		first := writeFile(t, filepath.Join(dir, "a,b.md"), "# One\n")
		second := writeFile(t, filepath.Join(dir, "guide.markdown"), "# Two\n")
		writeFile(t, filepath.Join(dir, "skip.md"), "# Skip\n")
		out := filepath.Join(dir, "out")
		preview := captureBatchOutput(t)
		err := runCommand(t, "batch", "--dry-run", "-p", "*.markdown", "-p", "a,b.md",
			"--pattern", "guide.*", "--out-dir", out, dir)
		if err != nil {
			t.Fatal(err)
		}
		want := "Dry run: 2 matched\n" + first + " -> " + filepath.Join(out, "a,b.html") + "\n" +
			second + " -> " + filepath.Join(out, "guide.html") + "\n"
		if got := preview.String(); got != want {
			t.Errorf("preview = %q, want %q", got, want)
		}
		assertNotExist(t, out)
	})

	t.Run("recursive PDF preview", func(t *testing.T) {
		dir := t.TempDir()
		input := writeFile(t, filepath.Join(dir, "sub", "guide.markdown"), "# Guide\n")
		writeFile(t, filepath.Join(dir, "skip.md"), "# Skip\n")
		out := filepath.Join(dir, "out")
		preview := captureBatchOutput(t)

		err := runCommand(t, "batch", "--dry-run", "--recursive", "--pattern", "*.markdown",
			"--format", "pdf", "--css-url", "unused://style.css", "--out-dir", out, dir)
		if err != nil {
			t.Fatal(err)
		}
		want := "Dry run: 1 matched\n" + input + " -> " + filepath.Join(out, "sub", "guide.pdf") + "\n"
		if got := preview.String(); got != want {
			t.Errorf("preview = %q, want %q", got, want)
		}
		assertNotExist(t, out)
	})

	t.Run("template uses the input directory and stem", func(t *testing.T) {
		dir := t.TempDir()
		input := writeFile(t, filepath.Join(dir, "sub", "guide.en.md"), "# Guide")
		out := filepath.Join(dir, "out")
		preview := captureBatchOutput(t)
		err := runCommand(t, "batch", "--dry-run", "--recursive", "--output-template", "{dir}-{name}", "--out-dir", out, dir)
		if err != nil {
			t.Fatal(err)
		}
		want := "Dry run: 1 matched\n" + input + " -> " + filepath.Join(out, "sub", "sub-guide.en.html") + "\n"
		if got := preview.String(); got != want {
			t.Errorf("preview = %q, want %q", got, want)
		}
		assertNotExist(t, out)
	})

	t.Run("template with the working directory as input", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "docs")
		writeFile(t, filepath.Join(dir, "guide.md"), "# Guide")
		t.Chdir(dir)
		preview := captureBatchOutput(t)
		if err := runCommand(t, "batch", "--dry-run", "--output-template", "{dir}-{name}", "."); err != nil {
			t.Fatal(err)
		}
		want := "Dry run: 1 matched\nguide.md -> docs-guide.html\n"
		if got := preview.String(); got != want {
			t.Errorf("preview = %q, want %q", got, want)
		}
	})

	t.Run("preserves existing HTML", func(t *testing.T) {
		dir := t.TempDir()
		input := writeFile(t, filepath.Join(dir, "guide.md"), "# New\n")
		output := writeFile(t, filepath.Join(dir, "guide.html"), "old")
		preview := captureBatchOutput(t)
		if err := runCommand(t, "batch", "--dry-run", "--out-dir", dir, dir); err != nil {
			t.Fatal(err)
		}
		want := "Dry run: 1 matched\n" + input + " -> " + output + "\n"
		if got := preview.String(); got != want {
			t.Errorf("preview = %q, want %q", got, want)
		}
		if got := readFile(t, output); got != "old" {
			t.Errorf("existing output changed: %q", got)
		}
	})

	t.Run("no matches", func(t *testing.T) {
		dir := t.TempDir()
		out := filepath.Join(dir, "out")
		preview := captureBatchOutput(t)
		if err := runCommand(t, "batch", "--dry-run", "--out-dir", out, dir); err != nil {
			t.Fatal(err)
		}
		if got, want := preview.String(), "Dry run: 0 matched\n"; got != want {
			t.Errorf("preview = %q, want %q", got, want)
		}
		assertNotExist(t, out)
	})

	t.Run("root as output directory", func(t *testing.T) {
		dir := t.TempDir()
		input := writeFile(t, filepath.Join(dir, "guide.md"), "# Guide\n")
		preview := captureBatchOutput(t)
		if err := runCommand(t, "batch", "--dry-run", "--out-dir", "/", dir); err != nil {
			t.Fatal(err)
		}
		want := "Dry run: 1 matched\n" + input + " -> " + filepath.FromSlash("/guide.html") + "\n"
		if got := preview.String(); got != want {
			t.Errorf("preview = %q, want %q", got, want)
		}
	})

	t.Run("root as working directory", func(t *testing.T) {
		dir := t.TempDir()
		input := writeFile(t, filepath.Join(dir, "guide.md"), "# Guide\n")
		t.Chdir("/")
		preview := captureBatchOutput(t)
		if err := runCommand(t, "batch", "--dry-run", dir); err != nil {
			t.Fatal(err)
		}
		want := "Dry run: 1 matched\n" + input + " -> guide.html\n"
		if got := preview.String(); got != want {
			t.Errorf("preview = %q, want %q", got, want)
		}
	})

	t.Run("same input and output", func(t *testing.T) {
		dir := t.TempDir()
		input := writeFile(t, filepath.Join(dir, "page.html"), "# Page\n")
		tc := errorCase{wantErr: converter.ErrSameFile, wantMsg: input}
		tc.check(t, runCommand(t, "batch", "--dry-run", "--out-dir", dir, "--pattern", "*.html", dir))
	})
}

// TestBatchDotfiles checks that dotfiles without an extension keep their name,
// instead of all being written to the same output.
func TestBatchDotfiles(t *testing.T) {
	tests := []struct {
		name  string
		flags []string
		files map[string]string // input file to expected output file
	}{
		{
			name: "flat",
			files: map[string]string{
				".dockerignore": ".dockerignore.html",
				".gitignore":    ".gitignore.html",
				"a.md":          "a.html",
			},
		},
		{
			name:  "recursive",
			flags: []string{"--recursive"},
			files: map[string]string{
				".dockerignore":  ".dockerignore.html",
				".gitignore":     ".gitignore.html",
				"a.md":           "a.html",
				"sub/.gitignore": "sub/.gitignore.html",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input, out := t.TempDir(), t.TempDir()
			var want []string
			for source, output := range tt.files {
				writeFile(t, filepath.Join(input, filepath.FromSlash(source)), "content of "+source+"\n")
				want = append(want, output)
			}
			slices.Sort(want)

			args := slices.Concat([]string{"batch", "--out-dir", out, "--pattern", "*"}, tt.flags, []string{input})
			if err := runCommand(t, args...); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if got := listFiles(t, out); !slices.Equal(got, want) {
				t.Fatalf("output files = %v, want %v", got, want)
			}
			for source, output := range tt.files {
				tc := outputCase{want: []string{"<p>content of " + source + "</p>"}}
				tc.check(t, filepath.Join(out, filepath.FromSlash(output)))
			}
		})
	}
}

// TestBatchSkipsDirectories checks that directories matching the pattern are
// neither converted nor listed by a dry run.
func TestBatchSkipsDirectories(t *testing.T) {
	newInput := func(t *testing.T) string {
		t.Helper()
		dir := t.TempDir()
		for _, name := range []string{"a.md", "release.md/notes.md", "z.md"} {
			writeFile(t, filepath.Join(dir, filepath.FromSlash(name)), "# Title\n")
		}
		return dir
	}

	tests := []struct {
		name  string
		flags []string
		files []string // input files to convert, without extension
	}{
		{name: "flat", files: []string{"a", "z"}},
		{name: "recursive", flags: []string{"--recursive"}, files: []string{"a", "release.md/notes", "z"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input, out := newInput(t), filepath.Join(t.TempDir(), "out")
			args := slices.Concat([]string{"batch", "--out-dir", out}, tt.flags, []string{input})
			if err := runCommand(t, args...); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			var want []string
			for _, name := range tt.files {
				want = append(want, name+".html")
			}
			if got := listFiles(t, out); !slices.Equal(got, want) {
				t.Errorf("output files = %v, want %v", got, want)
			}
		})

		t.Run(tt.name+" (dry run)", func(t *testing.T) {
			input, out := newInput(t), filepath.Join(t.TempDir(), "out")
			preview := captureBatchOutput(t)
			args := slices.Concat([]string{"batch", "--dry-run", "--out-dir", out}, tt.flags, []string{input})
			if err := runCommand(t, args...); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			want := fmt.Sprintf("Dry run: %d matched\n", len(tt.files))
			for _, name := range tt.files {
				path := filepath.FromSlash(name)
				want += filepath.Join(input, path+".md") + " -> " + filepath.Join(out, path+".html") + "\n"
			}
			if got := preview.String(); got != want {
				t.Errorf("preview = %q, want %q", got, want)
			}
			assertNotExist(t, out)
		})
	}
}

// TestSameInputAndOutput checks that a source is never replaced by its own
// conversion, however the output is spelled.
func TestSameInputAndOutput(t *testing.T) {
	const markdown = "# Precious\n"

	symlink := func(t *testing.T, target, link string) {
		t.Helper()
		if err := os.Symlink(target, link); err != nil {
			t.Skipf("cannot create symbolic links: %v", err)
		}
	}
	check := func(t *testing.T, input string, args ...string) {
		t.Helper()
		tc := errorCase{wantErr: converter.ErrSameFile, wantMsg: "input and output are the same file: "}
		tc.check(t, runCommand(t, args...))
		if got := readFile(t, input); got != markdown {
			t.Errorf("input was modified: starts with %.20q", got)
		}
	}

	for _, command := range convertCommands {
		t.Run(command.name+"/same path", func(t *testing.T) {
			input := writeFile(t, filepath.Join(t.TempDir(), "self.md"), markdown)
			check(t, input, slices.Concat(command.prefix, []string{input, input})...)
		})
		t.Run(command.name+"/pdf", func(t *testing.T) {
			input := writeFile(t, filepath.Join(t.TempDir(), "self.md"), markdown)
			check(t, input, slices.Concat(command.prefix, []string{"--format", "pdf", input, input})...)
		})
		t.Run(command.name+"/output linked to the input", func(t *testing.T) {
			dir := t.TempDir()
			input := writeFile(t, filepath.Join(dir, "self.md"), markdown)
			output := filepath.Join(dir, "self.html")
			symlink(t, "self.md", output)
			check(t, input, slices.Concat(command.prefix, []string{input, output})...)
		})
	}

	// Parallel rendering writes the files itself, instead of the converter.
	for _, n := range []string{"1", "2"} {
		t.Run("batch/pattern matching the output extension/concurrency "+n, func(t *testing.T) {
			dir := t.TempDir()
			input := writeFile(t, filepath.Join(dir, "page.html"), markdown)
			check(t, input, "batch", "--out-dir", dir, "--pattern", "*.html", "--concurrency", n, dir)
		})
		t.Run("batch/output linked to the input/concurrency "+n, func(t *testing.T) {
			dir := t.TempDir()
			input := writeFile(t, filepath.Join(dir, "self.md"), markdown)
			symlink(t, "self.md", filepath.Join(dir, "self.html"))
			check(t, input, "batch", "--out-dir", dir, "--concurrency", n, dir)
		})
	}
}

// TestBatchCollision checks that a batch fails without converting anything when
// a result would replace another one, or another source.
func TestBatchCollision(t *testing.T) {
	tests := []struct {
		name    string
		files   []string
		out     string
		flags   []string
		wantMsg string
	}{
		{
			name:    "different patterns target one file",
			files:   []string{"foo.markdown", "foo.md"},
			out:     "out",
			flags:   []string{"-p", "*.md", "-p", "*.markdown"},
			wantMsg: "would both be written to",
		},
		{
			name:    "two sources for one html file",
			files:   []string{"foo.markdown", "foo.md"},
			out:     "out",
			flags:   []string{"--pattern", "*.m*"},
			wantMsg: "would both be written to",
		},
		{
			name:    "two sources for one pdf file",
			files:   []string{"foo.markdown", "foo.md"},
			out:     "out",
			flags:   []string{"--pattern", "*.m*", "--format", "pdf"},
			wantMsg: "would both be written to",
		},
		{
			name:    "another source as output",
			files:   []string{"docs/a.html", "a.md"},
			out:     "docs",
			flags:   []string{"--pattern", "*", "--recursive"},
			wantMsg: "would overwrite the input",
		},
		{
			name:    "another source as templated output",
			files:   []string{"a.md", "new-a.html"},
			out:     ".",
			flags:   []string{"--pattern", "*", "--output-template", "new-{name}"},
			wantMsg: "would overwrite the input",
		},
	}

	// A dry run has to report the same errors.
	for _, tt := range tests {
		tt.name += " (dry run)"
		tt.flags = slices.Concat(tt.flags, []string{"--dry-run"})
		tests = append(tests, tt)
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			for _, file := range tt.files {
				writeFile(t, filepath.Join(dir, filepath.FromSlash(file)), file)
			}

			args := slices.Concat([]string{"batch", "--out-dir", filepath.Join(dir, tt.out)}, tt.flags, []string{dir})
			tc := errorCase{wantErr: processor.ErrOutputCollision, wantMsg: tt.wantMsg}
			tc.check(t, runCommand(t, args...))

			want := slices.Sorted(slices.Values(tt.files))
			if got := listFiles(t, dir); !slices.Equal(got, want) {
				t.Errorf("files = %v, want %v", got, want)
			}
			for _, file := range tt.files {
				if got := readFile(t, filepath.Join(dir, filepath.FromSlash(file))); got != file {
					t.Errorf("%s was modified: starts with %.20q", file, got)
				}
			}
		})
	}
}

// TestFlagConflicts covers the CSS conflicts missing from the error tests of
// each command.
func TestFlagConflicts(t *testing.T) {
	css := newCSSFlags(t)
	dir := t.TempDir()
	input := writeFile(t, filepath.Join(dir, "docs", "in.md"), flagsMarkdown)
	out := filepath.Join(dir, "out")
	batch := []string{"batch", "--out-dir", out, filepath.Dir(input)}

	tests := []errorCase{
		{
			name:    "root/no-css with css-url",
			args:    []string{input, out, "--no-css", "--css-url", css.url},
			wantErr: errConflictingCSS,
		},
		{
			name:    "convert/no-css with css-url",
			args:    []string{"convert", input, out, "--no-css", "--css-url", css.url},
			wantErr: errConflictingCSS,
		},
		{
			name:    "batch/no-css with css-url",
			args:    slices.Concat(batch, []string{"--no-css", "--css-url", css.url}),
			wantErr: errConflictingCSS,
		},
		{
			name:    "batch/css-file with css-url",
			args:    slices.Concat(batch, []string{"--css-file", css.file, "--css-url", css.url}),
			wantErr: errBothCSSSourcesProvided,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.check(t, runCommand(t, tt.args...))
			assertNotExist(t, out)
		})
	}
}

func TestValidateFlagCombinations(t *testing.T) {
	input := writeFile(t, filepath.Join(t.TempDir(), "in.md"), flagsMarkdown)

	t.Run("typography flags", func(t *testing.T) {
		err := runCommand(t, "validate", input, "--smartypants=false", "--latexdashes=false", "--fractions=false")
		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	})

	// validate writes no output, so it has no output flags.
	t.Run("safe-mode is rejected", func(t *testing.T) {
		tc := errorCase{wantMsg: "unknown flag: --safe-mode"}
		tc.check(t, runCommand(t, "validate", "--safe-mode", input))
	})
}
