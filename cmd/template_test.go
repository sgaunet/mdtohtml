package cmd

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sgaunet/mdtohtml/pkg/converter"
	"github.com/sgaunet/mdtohtml/pkg/htmldoc"
	"github.com/sgaunet/mdtohtml/pkg/processor"
)

const (
	pageTemplate = `<!DOCTYPE html>
<html lang="en">
<head><title>{{or .Title "Untitled"}}</title><style>{{.CSS}}</style></head>
<body><main>{{.Content}}</main></body>
</html>
`
	// plainTemplate has its own style, and no place for the CSS.
	plainTemplate = "<!DOCTYPE html>\n<head><style>p { top: 0; }</style></head>\n<article>{{.Content}}</article>\n"
)

func TestTemplate(t *testing.T) {
	css := newCSSFlags(t)
	dir := t.TempDir()
	page := writeFile(t, filepath.Join(dir, "page.html"), pageTemplate)
	plain := writeFile(t, filepath.Join(dir, "plain.html"), plainTemplate)

	const title = `<html lang="en">` + "\n<head><title>Title</title><style>"
	tests := []outputCase{
		{
			name:  "default CSS",
			flags: []string{"--template", page},
			want:  []string{title, defaultCSS, "<main><h1", smartText, rawScript, "</main></body>\n</html>\n"},
		},
		{
			name:    "css-file with additional-css",
			flags:   []string{"--template", page, "--css-file", css.file, "--additional-css", css.extra},
			want:    []string{title + baseCSS + "\n" + extraCSS + "</style>"},
			notWant: []string{defaultCSS},
		},
		{
			name:  "css-url",
			flags: []string{"--template", page, "--css-url", css.url},
			want:  []string{title + baseCSS + "</style>"},
		},
		{
			name:  "no-css",
			flags: []string{"--template", page, "--no-css"},
			want:  []string{title + "</style>"},
		},
		{
			name:    "safe-mode",
			flags:   []string{"--template", page, "--safe-mode"},
			want:    []string{title, "raw HTML omitted"},
			notWant: []string{rawScript},
		},
		{
			name:    "template without CSS",
			flags:   []string{"--template", plain},
			want:    []string{"<head><style>p { top: 0; }</style></head>", "<article><h1"},
			notWant: []string{defaultCSS, "<title>"},
		},
		{
			name:    "template without CSS, no-css with additional-css",
			flags:   []string{"--template", plain, "--no-css", "--additional-css", css.extra},
			want:    []string{"<article><h1"},
			notWant: []string{extraCSS},
		},
	}

	for _, tt := range tests {
		for _, command := range convertCommands {
			t.Run(command.name+"/"+tt.name, func(t *testing.T) {
				out := t.TempDir()
				input := writeFile(t, filepath.Join(out, "in.md"), flagsMarkdown)
				output := filepath.Join(out, "out.html")
				if err := runCommand(t, slices.Concat(command.prefix, tt.flags, []string{input, output})...); err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				tt.check(t, output)
			})
		}
		for _, n := range []string{"1", "2"} {
			t.Run("batch/concurrency "+n+"/"+tt.name, func(t *testing.T) {
				input, out := t.TempDir(), t.TempDir()
				writeFile(t, filepath.Join(input, "a.md"), flagsMarkdown)
				writeFile(t, filepath.Join(input, "b.md"), flagsMarkdown)
				args := slices.Concat([]string{"batch", "-q", "-o", out, "--concurrency", n}, tt.flags, []string{input})
				if err := runCommand(t, args...); err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				tt.check(t, filepath.Join(out, "a.html"))
				tt.check(t, filepath.Join(out, "b.html"))
			})
		}
	}
}

func TestTemplateErrors(t *testing.T) {
	css := newCSSFlags(t)
	dir := t.TempDir()
	input := writeFile(t, filepath.Join(dir, "docs", "in.md"), flagsMarkdown)
	plain := writeFile(t, filepath.Join(dir, "plain.html"), plainTemplate)
	broken := writeFile(t, filepath.Join(dir, "broken.html"), "<main>\n{{.Content}\n")
	unknown := writeFile(t, filepath.Join(dir, "unknown.html"), "{{.Content}}{{.Author}}")
	empty := writeFile(t, filepath.Join(dir, "empty.html"), "<p>No content</p>")
	missing := filepath.Join(dir, "missing.html")
	out := filepath.Join(dir, "out")

	tests := []errorCase{
		{name: "missing", args: []string{"--template", missing}, wantErr: errTemplateNotFound, wantMsg: missing},
		{name: "directory", args: []string{"--template", dir}, wantMsg: "cannot read template file"},
		{name: "syntax error", args: []string{"--template", broken}, wantErr: htmldoc.ErrInvalidTemplate, wantMsg: "broken.html:2"},
		{name: "unknown variable", args: []string{"--template", unknown}, wantErr: htmldoc.ErrInvalidTemplate, wantMsg: unknown},
		{name: "no content", args: []string{"--template", empty}, wantErr: htmldoc.ErrInvalidTemplate, wantMsg: empty},
		{
			name:    "css-file without a place for it",
			args:    []string{"--template", plain, "--css-file", css.file},
			wantErr: errTemplateWithoutCSS,
			wantMsg: plain,
		},
		{
			name:    "css-url without a place for it",
			args:    []string{"--template", plain, "--css-url", css.url},
			wantErr: errTemplateWithoutCSS,
		},
		{
			name:    "additional-css without a place for it",
			args:    []string{"--template", plain, "--additional-css", css.extra},
			wantErr: errTemplateWithoutCSS,
		},
		{
			name:    "no-css with css-file",
			args:    []string{"--template", plain, "--no-css", "--css-file", css.file},
			wantErr: errConflictingCSS,
		},
	}
	commands := map[string][]string{
		"root":    {input, out},
		"convert": {"convert", input, out},
		"batch":   {"batch", "-o", out, filepath.Dir(input)},
	}
	for name, command := range commands {
		for _, tt := range tests {
			t.Run(name+"/"+tt.name, func(t *testing.T) {
				tt.check(t, runCommand(t, slices.Concat(command, tt.args)...))
				assertNotExist(t, out)
			})
		}
	}

	// A template can also fail because of the document.
	t.Run("title too short", func(t *testing.T) {
		tmpl := writeFile(t, filepath.Join(t.TempDir(), "page.html"), "{{slice .Title 0 6}}{{.Content}}")
		tc := errorCase{wantMsg: "error creating the page"}
		tc.check(t, runCommand(t, "--template", tmpl, input, out))
		assertNotExist(t, out)
	})
}

// TestTemplateIsNotOverwritten checks that no output replaces the template: both
// are usually HTML files.
func TestTemplateIsNotOverwritten(t *testing.T) {
	// setup returns a directory with page.md and page.html, the template.
	setup := func(t *testing.T) (string, string) {
		t.Helper()
		dir := t.TempDir()
		writeFile(t, filepath.Join(dir, "a.md"), "# First\n")
		writeFile(t, filepath.Join(dir, "page.md"), "# Title\n")
		return dir, writeFile(t, filepath.Join(dir, "page.html"), pageTemplate)
	}
	check := func(t *testing.T, dir, tmpl string) {
		t.Helper()
		if got := readFile(t, tmpl); got != pageTemplate {
			t.Errorf("the template was modified: starts with %.20q", got)
		}
		assertNotExist(t, filepath.Join(dir, "a.html"))
	}

	for _, command := range convertCommands {
		t.Run(command.name, func(t *testing.T) {
			dir, tmpl := setup(t)
			tc := errorCase{wantErr: converter.ErrSameFile, wantMsg: "the output would overwrite the template"}
			tc.check(t, runCommand(t, slices.Concat(command.prefix,
				[]string{"--template", tmpl, filepath.Join(dir, "page.md"), tmpl})...))
			check(t, dir, tmpl)
		})
		t.Run(command.name+"/linked", func(t *testing.T) {
			dir, tmpl := setup(t)
			link := filepath.Join(dir, "link.html")
			if err := os.Symlink("page.html", link); err != nil {
				t.Skipf("cannot create symbolic links: %v", err)
			}
			tc := errorCase{wantErr: converter.ErrSameFile}
			tc.check(t, runCommand(t, slices.Concat(command.prefix,
				[]string{"--template", tmpl, filepath.Join(dir, "page.md"), link})...))
			check(t, dir, tmpl)
		})
	}

	for _, flags := range [][]string{nil, {"--concurrency", "2"}, {"--dry-run"}} {
		t.Run(strings.Join(append([]string{"batch"}, flags...), " "), func(t *testing.T) {
			dir, tmpl := setup(t)
			tc := errorCase{wantErr: processor.ErrOutputCollision, wantMsg: "would overwrite '" + tmpl + "'"}
			tc.check(t, runCommand(t, slices.Concat([]string{"batch", "-o", dir, "--template", tmpl}, flags, []string{dir})...))
			check(t, dir, tmpl)
		})
	}
}

// TestTemplateDryRun checks that a dry run does not load the template, like the CSS.
func TestTemplateDryRun(t *testing.T) {
	dir := t.TempDir()
	input := writeFile(t, filepath.Join(dir, "a.md"), "# Title\n")
	out := filepath.Join(dir, "out")
	preview := captureBatchOutput(t)
	err := runCommand(t, "batch", "--dry-run", "--template", filepath.Join(dir, "missing.html"), "-o", out, dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "Dry run: 1 matched\n" + input + " -> " + filepath.Join(out, "a.html") + "\n"
	if got := preview.String(); got != want {
		t.Errorf("preview = %q, want %q", got, want)
	}
	assertNotExist(t, out)
}
