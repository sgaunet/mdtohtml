[![GitHub release](https://img.shields.io/github/release/sgaunet/mdtohtml.svg)](https://github.com/sgaunet/mdtohtml/releases/latest)
![Test Coverage](https://raw.githubusercontent.com/wiki/sgaunet/mdtohtml/coverage-badge.svg)
[![coverage](https://github.com/sgaunet/mdtohtml/actions/workflows/coverage.yml/badge.svg)](https://github.com/sgaunet/mdtohtml/actions/workflows/coverage.yml)
[![Snapshot Build](https://github.com/sgaunet/mdtohtml/actions/workflows/snapshot.yml/badge.svg)](https://github.com/sgaunet/mdtohtml/actions/workflows/snapshot.yml)
[![Release Build](https://github.com/sgaunet/mdtohtml/actions/workflows/release.yml/badge.svg)](https://github.com/sgaunet/mdtohtml/actions/workflows/release.yml)
![GitHub Downloads](https://img.shields.io/github/downloads/sgaunet/mdtohtml/total)

# Markdown to HTML cmd-line tool

A powerful command-line tool to convert Markdown files to HTML with GitHub-style CSS. Built with Go and featuring batch processing, validation, and shell completion support.

## Features

- **Single file conversion** - Convert individual Markdown files to HTML
- **Batch processing** - Convert multiple files at once with pattern matching
- **Recursive processing** - Process entire directory trees
- **Validation** - Find what will not render as intended (unclosed code fences, broken references, missing images...), as text or JSON
- **Shell completion** - Auto-completion for bash and zsh
- **GitHub-style CSS** - Beautiful GitHub-inspired styling
- **Custom pages** - Use your own CSS or HTML template
- **Smart typography** - Optional smart quotes, dashes, and fractions

## Quick Start

```bash
# Convert a single file
mdtohtml README.md README.html

# Batch convert all .md files in a directory
mdtohtml batch ./docs --out-dir ./html

# Check a file without converting it
mdtohtml validate document.md
```


## Usage

### Convert Command (Default)

Convert a single Markdown file to HTML:

```bash
# Default command (can omit 'convert')
mdtohtml input.md output.html

# Explicit convert command
mdtohtml convert input.md output.html

# With options
mdtohtml input.md output.html --smartypants=false --latexdashes=false
```

An existing output file is overwritten, but never the source or the `--template`: if one of them and
the output are the same file, the command fails and leaves it unchanged.

**Typography options** (apply to all commands unless noted):

| Flag | Default | Effect |
|------|---------|--------|
| `--smartypants` | `true` | `"x"` to “x”, `'x'` to ‘x’, `...` to … |
| `--latexdashes` | `true` | `---` to em-dash (—), `--` to en-dash (–). When false: `--` also to em-dash, and a hyphen between spaces (`a - b`) to en-dash. Requires `--smartypants` |
| `--fractions` | `true` | `1/2` to ½, `1/4` to ¼, `3/4` to ¾. Works without `--smartypants` |
| `--safe-mode` | `false` | Strip raw HTML to prevent XSS (not available on `validate`, which writes no output) |

Fractions are converted only when they stand alone: `1/2/2026`, `11/2`, `docs/1/2`, code and URLs
are left as they are. To keep a single fraction as typed, escape its slash: `1\/2`.

**Document title**: the `<title>`, or the title of the PDF, is the text of the first level-1 heading
(`# Title`, or a line underlined with `=`), without its formatting. Headings inside a quote or a list
do not count. Without such a heading, the title is empty.

### CSS and Page Template

These options change the look of the page. They apply to the convert and batch commands, for HTML and PDF:

| Flag | Effect |
|------|--------|
| `--css-file` | Use a CSS file instead of the default GitHub CSS |
| `--css-url` | Same, from a URL. Cannot be combined with `--css-file` |
| `--additional-css` | Add a CSS file after the default CSS, or after the one of `--css-file` or `--css-url` |
| `--no-css` | Add no CSS. Cannot be combined with `--css-file` or `--css-url`, and ignores `--additional-css` |
| `--template` | Use an HTML template instead of the default page |

```bash
mdtohtml --template page.html input.md output.html
mdtohtml batch ./docs --out-dir ./html --template page.html --additional-css brand.css
```

The template is an HTML file with the syntax of the Go package [html/template](https://pkg.go.dev/html/template):

```html
<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8">
  <title>{{or .Title "Untitled"}}</title>
  <style>{{.CSS}}</style>
</head>
<body>
  <header>My project</header>
  <main>{{.Content}}</main>
</body>
</html>
```

- `{{.Content}}` is the converted Markdown. It is required.
- `{{.Title}}` is the document title. It is plain text, escaped for the place where you use it.
- `{{.CSS}}` is the CSS selected by the other options, and is empty with `--no-css`. A template without it gets no
  CSS, not even the default one. The command then fails if you set `--css-file`, `--css-url` or `--additional-css`.

A template with an error, such as an unknown variable, stops the command before it writes anything. The
comments of the template are not kept in the output. Relative images of the template do not start from its
directory, but from that of the output, or from that of the Markdown file for a PDF.

### PDF Output

The output is a PDF if its name ends with `.pdf`, or with `--format pdf`:

```bash
mdtohtml input.md output.pdf --page-size Letter --margin 2cm
mdtohtml batch ./docs --out-dir ./pdf --format pdf
```

- `--page-size` (default: "A4") - A4, Letter, Legal, A3, A5 or Tabloid
- `--margin` (default: "1.25in") - Margin of all sides, in `pt`, `in`, `cm` or `mm`

`@page` rules in the CSS (`--css-file`, `--css-url`, `--additional-css`, or a `<style>` in the Markdown)
take precedence over these options. Sides without a margin in the CSS keep the value of `--margin`.

```css
@page { size: letter landscape; margin: 10%; }
@page :first { margin-top: 5cm; }
@page :left { @bottom-left { content: counter(page); } }
@page :right { @bottom-right { content: counter(page); } }
```

Local images are part of the PDF. Their paths start from the directory of the Markdown file, and can lead out of
it (`../logo.png`). Remote images are not downloaded. For each image that is not in the PDF, its description is
shown instead, and a warning is printed on the standard error. The exit code is still 0.

Some CSS has no effect in a PDF. Code is always in Courier, unless your `font-family` is `!important`, and the
background of code blocks is always light gray. The checkboxes of task lists are shown as `[x]` and `[ ]`.
In lists, `list-style-position: inside` has no effect, and `:first-child` does not match the first element of an item.

With the default CSS, code blocks are smaller than in HTML, so that 80 characters fit on a line of an A4 page. In your
CSS, set a `font-size` in `px`, `pt` or `rem`: `em` and `%` apply to the size that the element already has, such as
24pt for an `h1`, and not to that of its parent.

### Batch Command

Convert multiple Markdown files at once:

```bash
# Convert all .md files in a directory
mdtohtml batch ./docs --out-dir ./html

# Use custom file pattern
mdtohtml batch ./docs --pattern "*.markdown" --out-dir ./public

# Include both extensions in one batch
mdtohtml batch ./docs -p "*.md" -p "*.markdown" --out-dir ./public

# Process directories recursively
mdtohtml batch ./docs --recursive --out-dir ./output

# Only process a part of the tree
mdtohtml batch ./docs --recursive --pattern "guides/**/*.md" --out-dir ./output

# Name each output after the parent directory and input file
mdtohtml batch ./docs --recursive --out-dir ./output --output-template "{dir}-{name}"

# Show a running count instead of file names
mdtohtml batch ./docs --out-dir ./html --progress

# Preview the PDF paths without writing anything
mdtohtml batch ./docs --recursive --out-dir ./output --format pdf --dry-run

# With typography options
mdtohtml batch ./docs --out-dir ./html --smartypants=false
```

**Options:**
- `-o, --out-dir` (default: ".") - Output directory for HTML files
- `-p, --pattern` (default: "*.md") - File pattern to match. Repeat to include more patterns.
- `-r, --recursive` - Process directories recursively
- `--concurrency` (default: 1) - Render up to this many files at once. For example,
  `mdtohtml batch ./docs -o ./html --concurrency 4` runs up to four conversions in parallel.
  Higher values keep more documents in memory. Files are still written in order, so an
  error leaves later outputs untouched even if they have finished rendering.
- `--output-template` - Set the output filename before the extension
- `--progress` - Show a count instead of individual file names. For 103 files it starts at
  `Converting 0/103` and advances after each successful conversion. The count updates in place
  in a terminal, or on a new line for each update in a pipe or log. The final summary is unchanged.
- `-q, --quiet` - Suppress conversion messages. Errors, warnings and `--dry-run` output remain visible.
  This flag is mutually exclusive with `--progress`.
- `--dry-run` - List the matching inputs and their output paths without creating directories,
  converting files, or loading the template and the local or remote CSS. It stops with an
  error in the "Same input and output" and "Name collisions" cases described below, except for
  outputs that only turn out to be the same file during the conversion. It does not check that
  the input files are readable, that the template, CSS files or URLs exist, or that the output directory
  can be created and written to.
- Plus all [typography](#convert-command-default) and [CSS and template](#css-and-page-template) options
  from convert command

**Output names** use the input filename by default. Use `{name}` for the input filename
without its last extension, `{dir}` for the name of its parent directory and `{date}` for
the local date at the start of the batch (`YYYY-MM-DD`). The template changes only the
filename. The relative directory and the extension for the selected format stay in place.
For example, the template `{dir}-{name}` maps `docs/api/intro.en.md` to
`output/api/api-intro.en.html` in the example above. Use `--dry-run` to preview the names.
`{dir}` is empty for files directly in the filesystem root, which has no name.
The batch stops with an error, before writing anything, if the template contains `/`, `\`, an
unknown variable such as `{title}`, or a stray `{` or `}`.

**Patterns:** Specify `--pattern` once per pattern. The default `*.md` applies only when you
omit the flag. Files matching more than one pattern are converted once, and name collisions
are checked across the entire batch. Commas in a pattern are literal.

A pattern without a `/`, such as `*.md`, matches the name of the files: those of the
input directory, and with `--recursive` those of all its subdirectories. A pattern with a `/`, such
as `guides/*.md`, matches the path relative to the input directory. With `--recursive`, `**` matches
any number of directories, including none: `guides/**/*.md` selects every `.md` file below `guides`.
Patterns are case-sensitive on every system, including macOS and Windows: `readme.md` does not match
`README.md`.
The batch stops with an error if the pattern is empty, malformed, absolute or outside the input
directory (`../*.md`), or if it uses `**` as a directory without `--recursive`. Quote the pattern, so
that the shell does not expand it.

**Symbolic links:** The batch command matches a link by its own filename.
For example, `alias.md` pointing to `source.txt` produces `alias.html` with
the contents of `source.txt`. The target can be outside the input directory.
A matching broken link stops the batch with a read error. A link to a directory
is skipped, and a recursive walk does not descend into it. This does not apply to
the input directory itself, which can be a link. Without `--recursive`, a pattern such as
`linked/*.md` does match the files of a linked directory.

**Directories:** A directory is never converted, even if its name matches the pattern, such as
`release.md/`. With `--recursive`, the matching files inside it are still converted.

**Dotfiles:** A dotfile without an extension keeps its whole name. For example,
`.gitignore` produces `.gitignore.html`.

**Same input and output:** The batch stops with an error if a file would be written onto itself.
For example, `--pattern "*.html"` with `--out-dir` set to the input directory.

**Name collisions:** The batch stops with an error if two files would be written to the same output,
such as `foo.md` and `foo.markdown` with `--pattern "*.m*"`, or if an output would overwrite another
file of the batch or the `--template`. This is checked before converting anything. Only outputs that
turn out to be the same file on disk (`Foo.html` and `foo.html` on a case-insensitive file system, or
linked files) are detected during the conversion: the files already converted are kept.

### Validate Command

Check Markdown files without generating output:

```bash
# Validate a single file
mdtohtml validate document.md

# Validate several files
mdtohtml validate README.md docs/*.md

# Fail if there is a problem, for example in CI or in a pre-commit hook
mdtohtml validate --strict docs/*.md

# Write the report as JSON
mdtohtml validate --format json docs/*.md

# Validate with specific parser settings
mdtohtml validate document.md --smartypants=false
```

Any text is valid Markdown, so a mistake does not stop the conversion: it shows in the output. This command
reports the parts of the files that are probably not rendered as intended:

```
docs/setup.md:12:1: code fence is not closed (unclosed-fence)
docs/setup.md:20:5: no definition for the reference "guide" (undefined-reference)
⚠ docs/setup.md has 2 problems
✓ docs/usage.md is valid Markdown
```

| Rule | Problem |
|------|---------|
| `unclosed-fence` | A code fence is never closed: the text after it is rendered as code |
| `undefined-reference` | `[text][ref]`, `[ref][]` or `![alt][ref]` without a definition of `ref`. `[ref]` alone is not reported, as it is often plain text |
| `undefined-footnote` | `[^1]` without a definition |
| `broken-anchor` | `[text](#anchor)` without a heading or an HTML `id` or `name` for the anchor |
| `missing-image` | The file of a relative image does not exist, starting from the directory of the Markdown file |
| `empty-link` | A link or an image without a destination |
| `table-columns` | A table row with more cells than the header, a header that does not match the row of dashes below it, or text without a blank line after a table, which becomes a row. A row can leave out its last cells |
| `heading-space` | `#Title` instead of `# Title` |

Anchors are those of the generated HTML, which can differ from those of GitHub: letters with an accent are
removed, so the anchor of `## Résumé` is `#rsum`. Links to other files are not checked, as they can be pages
that are not converted yet.

To keep a text that is reported by mistake, escape it (`\[^a-z]`, `\#tag`) or write it as code.

**Options:**
- `--strict` - Fail if a file has problems. By default, they are only warnings.
- `--format` (default: "text") - Format of the report: `text` or `json`
- `--smartypants`, `--latexdashes` and `--fractions`, as for the convert command

**Exit code:** 0 if all files could be checked, even with problems. Non-zero if a file cannot be read or, with
`--strict`, if a file has problems. All files are checked, even after a failure.

**JSON report:** a single document on the standard output, with all the files in the order of the command line.
Lines and columns start at 1. `error` is only there if the file could not be checked.

```json
{
  "files": [
    {
      "path": "docs/setup.md",
      "problems": [
        {
          "line": 12,
          "column": 1,
          "rule": "unclosed-fence",
          "message": "code fence is not closed"
        }
      ]
    },
    {
      "path": "docs/missing.md",
      "error": "input file not found: docs/missing.md",
      "problems": []
    }
  ]
}
```

### Shell Completion

Enable auto-completion for your shell:

```bash
# Bash
mdtohtml completion bash > /etc/bash_completion.d/mdtohtml

# Zsh
mdtohtml completion zsh > /usr/local/share/zsh/site-functions/_mdtohtml

# Fish
mdtohtml completion fish > ~/.config/fish/completions/mdtohtml.fish

# PowerShell
mdtohtml completion powershell > mdtohtml.ps1
```

## Examples

```bash
# Convert README to HTML
mdtohtml README.md README.html

# Batch convert documentation
mdtohtml batch ./docs --out-dir ./website/docs --recursive

# Validate before committing
mdtohtml validate --strict *.md

# Convert with plain typography
mdtohtml input.md output.html --smartypants=false --fractions=false
```

## Library Usage

mdtohtml can also be used as a Go library. The `converter` package exposes two constructors:

```go
package main

import (
	"fmt"
	"log"

	"github.com/sgaunet/mdtohtml/pkg/converter"
	"github.com/sgaunet/mdtohtml/pkg/heading"
	"github.com/sgaunet/mdtohtml/pkg/htmldoc"
)

func main() {
	// Use default components
	conv := converter.NewCompleteConverter(converter.DefaultOptions())
	html, err := conv.Convert([]byte("# Hello\n\nWorld"))
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(string(html))

	// Or inject custom components (title extractor, HTML template)
	gc := converter.NewGoldmarkConverter(converter.DefaultOptions())
	te := heading.NewMarkdownTitleExtractor()
	ht := htmldoc.NewGitHubTemplate()

	custom := converter.NewCompleteConverterWithComponents(gc, te, ht)
	html, err = custom.Convert([]byte("# Custom\n\nWith custom components"))
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(string(html))
}
```

Implement the `heading.TitleExtractor` or `htmldoc.HTMLTemplate` interfaces to replace the defaults with your own logic.
The title is plain text: the extractor returns it without markup, and the template escapes it.

To only change the page, set the `Template` option. It has the syntax of [`--template`](#css-and-page-template):

```go
tmpl, err := htmldoc.ParseTemplate("page.html", "<title>{{.Title}}</title><main>{{.Content}}</main>")
if err != nil {
	log.Fatal(err)
}
opts := converter.DefaultOptions()
opts.Template = tmpl
conv := converter.NewCompleteConverter(opts)
```

The `validator` package finds the problems reported by the `validate` command:

```go
gc := converter.NewGoldmarkConverter(converter.DefaultOptions())
linter := validator.NewLinter(gc.Parser())

// The second argument is the directory of the relative images. Leave it empty not to check them.
for _, p := range linter.Lint(markdown, "docs") {
	fmt.Printf("%d:%d: %s (%s)\n", p.Line, p.Column, p.Message, p.Rule)
}
```

# Docker Image

There is a docker image to integrate the binary into your own docker image for example.

For example, the Dockerfile should look like :

```dockerfile
FROM ghcr.io/sgaunet/mdtohtml:latest AS mdtohtml

FROM <BASE-IMAGE:VERSION>
...
COPY --from=mdtohtml /usr/bin/mdtohtml /usr/bin/mdtohtml
...
```

## Supported Markdown Features

mdtohtml uses the [Goldmark](https://github.com/yuin/goldmark) parser with the following extensions:

- **GitHub Flavored Markdown (GFM)** - Tables, strikethrough, autolinks, task lists
- **Definition Lists** - Support for `<dl>`, `<dt>`, `<dd>` elements
- **Footnotes** - Reference-style footnotes
- **Typographer** - Smart quotes and dashes (when enabled)
- **Fractions** - `1/2`, `1/4` and `3/4` as single characters (when enabled, built into mdtohtml)
- **Auto heading IDs** - Automatic generation of heading anchors
- **Unsafe HTML** - Raw HTML is preserved

## Installation

### Install with Homebrew

```bash
brew tap sgaunet/homebrew-tools
brew install sgaunet/tools/mdtohtml
```

### Manual Installation

Download the latest release from the [releases page](https://github.com/sgaunet/mdtohtml/releases) and copy it to `/usr/local/bin` or any directory in your PATH.

### Build from source

```bash
# Clone the repository
git clone https://github.com/sgaunet/mdtohtml.git
cd mdtohtml

# Build with task (recommended)
task build

# Or build directly with Go
go build .

# Install to your PATH
sudo cp mdtohtml /usr/local/bin/
```

### Development

```bash
# Run linter
task lint

# Run the Go tests
go test ./...

# Build, then run the integration tests on the binary (needs venom, pinned in mise.toml)
task integration

# Create snapshot build
task snapshot

# Create release
task release
```
