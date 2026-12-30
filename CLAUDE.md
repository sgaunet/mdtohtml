# CLAUDE.md

This file provides guidance to Claude Code when working with this repository.

## Operating Guidelines

**Read `docs/operating-guidelines.md` at the start of every session.** It
defines how to plan, verify, and iterate in this repository: plan mode,
subagent strategy, verification gates, self-improvement loop, and the
communication contract. Treat it as load-bearing context.

## Behavioral Guidelines

Behavioral guidelines to reduce common LLM coding mistakes. Merge with project-specific instructions as needed.

**Tradeoff:** These guidelines bias toward caution over speed. For trivial tasks, use judgment.

### 1. Think Before Coding

**Don't assume. Don't hide confusion. Surface tradeoffs.**

Before implementing:
- State your assumptions explicitly. If uncertain, ask.
- If multiple interpretations exist, present them - don't pick silently.
- If a simpler approach exists, say so. Push back when warranted.
- If something is unclear, stop. Name what's confusing. Ask.

### 2. Simplicity First

**Minimum code that solves the problem. Nothing speculative.**

- No features beyond what was asked.
- No abstractions for single-use code.
- No "flexibility" or "configurability" that wasn't requested.
- No error handling for impossible scenarios.
- If you write 200 lines and it could be 50, rewrite it.

Ask yourself: "Would a senior engineer say this is overcomplicated?" If yes, simplify.

### 3. Surgical Changes

**Touch only what you must. Clean up only your own mess.**

When editing existing code:
- Don't "improve" adjacent code, comments, or formatting.
- Don't refactor things that aren't broken.
- Match existing style, even if you'd do it differently.
- If you notice unrelated dead code, mention it - don't delete it.

When your changes create orphans:
- Remove imports/variables/functions that YOUR changes made unused.
- Don't remove pre-existing dead code unless asked.

The test: Every changed line should trace directly to the user's request.

### 4. Goal-Driven Execution

**Define success criteria. Loop until verified.**

Transform tasks into verifiable goals:
- "Add validation" → "Write tests for invalid inputs, then make them pass"
- "Fix the bug" → "Write a test that reproduces it, then make it pass"
- "Refactor X" → "Ensure tests pass before and after"

For multi-step tasks, state a brief plan:
```
1. [Step] → verify: [check]
2. [Step] → verify: [check]
3. [Step] → verify: [check]
```

Strong success criteria let you loop independently. Weak criteria ("make it work") require constant clarification.

## Repository Overview

`mdtohtml` converts Markdown to standalone HTML (GitHub CSS embedded) or PDF. It is both a Cobra CLI (`cmd/`) and a public Go library (`pkg/`, documented in the README's "Library Usage"), so exported names in `pkg/` are API.

## Architecture

### Conversion pipeline

`converter.Converter` (`Convert` / `ConvertFile`) is the central interface. `processor.FileProcessor` (batch) and `validator.GoldmarkValidator` only depend on it, and both output formats implement it:

- **HTML**: `converter.CompleteConverter` runs `GoldmarkConverter` (Markdown to an HTML fragment), then `heading.TitleExtractor`, then `htmldoc.HTMLTemplate` (`Wrap`, then `InjectCSS` before `</head>`). With `Options.Template` (`--template`), `htmldoc.CustomTemplate.Render` replaces that last step, and the template decides where the CSS goes.
- **PDF**: `pdf.Converter` wraps a `CompleteConverter` and passes its HTML, in memory, to the `folio` HTML-to-PDF engine.

`cmd/convert.go:buildConverter` selects the implementation. A new output format also needs `resolveFormat` and `extForFormat` in `cmd/helpers.go`.

### Things that span several files

- **Overwrite protection**: every `ConvertFile` implementation must start with `converter.CheckOutputPath`. Files are compared with `os.SameFile`, not by path, to catch links and case-insensitive file systems. The `--template` is protected too: by `checkTemplateOutput` for a single file, and by `ProcessOptions.Protected` for a batch.
- **Batch is plan-then-write**: `planConversions` computes and checks all output paths before anything is converted; `--dry-run` prints that plan. `convertFiles` checks again while writing, because some outputs are only known to be the same file once they exist.
- **`--concurrency` above 1 bypasses `ConvertFile`**: `processor/concurrency.go` renders with `Convert`, or `ConvertInput` if the converter has it, and writes the files itself, in plan order. A change to a `ConvertFile` usually applies there too, and converters must be safe for concurrent use.
- **Titles match the rendered heading**: `CompleteConverter` gives its own Goldmark parser to the title extractor, so typography applies to both. `heading.plainText` relies on typography nodes being `ast.String` with `SetCode(true)` (see `newEntity` in `converter/typography.go`). Titles are plain text; the template escapes them.
- **Fractions are an AST transformer**, not an inline parser: Goldmark never triggers inline parsers on digits.
- **CSS and templates are resolved in `cmd/`** (`resolvePageOptions`): files and URLs are read there, and `converter.Options` only carries CSS text and a parsed template. A dry run validates the CSS flags but loads nothing.
- **PDF CSS workarounds**: `pdfFontOverrideCSS` is appended after the user's CSS because folio only uses the first font of a `font-family`. It must not set colors, or the CSS of the user is lost. folio applies a `font-size` in `em` or `%` to the size that the earlier rules gave to the element, not to that of its parent: the default CSS must set only one per element, and `pdfFontSizeCSS`, only added to the default CSS, sets the sizes that they start from. What CSS cannot fix is done by `prepareHTML` (`pkg/pdf/html.go`), which rewrites tags of the page before folio reads it, such as checkboxes and images whose path has a `..`, that folio rejects. It also starts each `<li>` with an empty block (`itemStart`): without it, folio removes the spaces around bold text, code and links, and loses the text of lists at the end of a page, without an error. `display: none` or a block without a height is not enough. `assetFS`, in the same file, opens the images as a browser would (`my%20pic.png`). `@page` rules override `--page-size` and `--margin`. Relative images only resolve when the input path is known: through `ConvertFile`, or `ConvertInput` in a concurrent batch.
- **Images missing from a PDF** are warnings: `pdf.Options.OnMissingImage` adds them to a `missingImages` (`cmd/missing_images.go`), from several goroutines in a concurrent batch, and `convert` and `batch` print them on stderr at the end.
- **`validate`** warns about what probably does not render as intended, as Goldmark accepts nearly any input. `validator.Linter` applies the rules (`pkg/validator/rules.go`) to the AST of the converter's own parser, so that heading IDs match the output. The cells of a table are counted as GitHub does, as Goldmark hides the differences. Only `--strict` turns problems into a failure. The linter only checks images when it knows the directory of the file.

### CLI flags

There are no persistent flags. The root command (an alias of `convert`), `convert`, `batch` and `validate` each register their own flags, bound to the **same package-level variables**. To add one:

- Register it in `root.go` and `convert_cmd.go` (which must stay equivalent), and in `batch.go` / `validate.go` if it applies.
- Use equivalent defaults everywhere: each registration resets the shared variable, so the last one wins. This is why the `--format` of `validate` (`text`, `json`) has its own variable, `reportFormat`. For example, `batch` declares `--format` as `html`, but the variable is actually `""`.
- Set the option in both places that build `converter.Options` for output: `runConversion` (`convert.go`) and `batchConvert` (`batch.go`).
- Add the variable to the `preserve` list of `runCommandOutput` in `cmd/commands_test.go`, or its value leaks between tests.

The root `PersistentPreRun` silences the usage text for errors that are not usage errors. A subcommand defining its own would replace it.

### CSS file

The default CSS is `pkg/htmldoc/github-markdown.css`, embedded in the binary.

## Development Commands

The toolchain (Go, task, golangci-lint, goreleaser, venom, govulncheck) is pinned in `mise.toml`.

```bash
task build                                     # go mod tidy + download + CGO_ENABLED=0 go build .
task lint                                      # golangci-lint run (skips test files)
task vulncheck

go test ./...                                  # all Go tests; the CLI tests are in ./cmd
go test ./pkg/processor -run TestName          # single test
go test ./cmd -run 'TestBatchCommand/pdf' -v   # single subtest
go test ./pkg/... -run '^$' -bench=.           # benchmarks only

task integration                               # build, then all venom suites against the binary

# Single venom suite (needs ./mdtohtml; use absolute paths for the vars)
venom run tst/integration/testsuite-batch.yml \
  --var=bin=$PWD/mdtohtml --var=fix=$PWD/tst/integration/fixtures --output-dir=results
```

CI runs the Go tests and the venom suites on every branch and pull request (tests workflow). Pushing any tag triggers a release.

## Code Quality Standards

- golangci-lint: see `.golangci.yml`. All linters are enabled, except those disabled there.
- govulncheck: no configuration, runs in CI and with `task vulncheck`.

## File Locations

- **Source**: `main.go` (only calls `cmd.Execute`), `cmd/`, `pkg/`
- **Tests**: next to the code, and `tst/integration/` (venom suites and `fixtures/`)
- **Config**: `Taskfile.yml`, `mise.toml`, `.golangci.yml`, `.goreleaser.yml`, `.github/workflows/`

## Documentation

- `docs/architecture.md`: packages, design decisions, data flow
- `docs/workflows.md`: development, CI and releases
- `docs/patterns.md`: error handling, options, tests, how to add a lint rule or a converter

## Tests

- `pkg/` tests are black box (`package foo_test`). `cmd/` tests are in `package cmd`, and run the CLI through `runCommand`: once per (sub)test and never in parallel, because of the shared flag variables.
- `TestHelpExamples` executes every line of the commands' `Example` text. Examples can only use the files it creates (`README.md`, `input.md`, `document.md`, `docs/a.md`, and the template `page.html`).
- CLI behavior is covered twice: in `cmd/*_test.go` and in the venom suites (`tst/integration/testsuite-*.yml`). Behavior fixes usually update both.
- The README specifies the exact behavior of batch patterns, symbolic links, dotfiles, collisions, typography and PDF options. Keep it in sync when changing any of these.
