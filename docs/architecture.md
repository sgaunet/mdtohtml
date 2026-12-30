# Architecture

## System Overview

`mdtohtml` is a thin Cobra CLI over a public Go library. `main.go` only calls `cmd.Execute`, `cmd/` parses the flags and connects the packages, and `pkg/` does the work. No package in `pkg/` imports `cmd/`.

```
cmd ──> pdf, processor, validator ──> converter ──> heading, htmldoc
```

`cmd` also imports `converter` and `htmldoc` directly. `heading` and `htmldoc` import no other package of the module.

## Components

- `pkg/converter`: the `Converter` interface, the Goldmark implementation, typography, and `CheckOutputPath`
- `pkg/heading`: extracts the title of a document from its headings
- `pkg/htmldoc`: the HTML page, with the embedded GitHub CSS or a custom template
- `pkg/pdf`: renders the HTML to PDF with `folio`
- `pkg/processor`: batches: patterns, output names, collisions, concurrency
- `pkg/validator`: `GoldmarkValidator` (can the file be converted?) and `Linter` (does it render as intended?)

## Design Decisions

1. **One interface for all formats**: `converter.Converter` has two methods, `Convert` and `ConvertFile`. Batches and validation receive it in their constructor, so they do not know the output format.
2. **PDF goes through HTML**: `pdf.Converter` wraps `CompleteConverter`. Both formats share the parsing, the titles and the CSS options.
3. **The library does no option loading**: `cmd/` reads the CSS and template files and downloads `--css-url`. The library receives text and a parsed template.
4. **Plan, then write**: a batch computes and checks all its output paths first, so that a collision is reported before any file is written.
5. **Files are compared by identity**: `os.SameFile` detects links, and names that only differ by case on some file systems.
6. **The linter follows GitHub where Goldmark is lenient**: Goldmark pads the header of a table to the width of its delimiter row, while GitHub does not render such a table.

## Integration Points

- File system: inputs, outputs, CSS files, templates, images of PDFs
- Network: only `--css-url`, with a timeout for the whole download (`cssFetchTimeout` in `cmd/helpers.go`)
- No database, message queue or other external service

## Data Flow

1. **Single file**: flags → `resolvePageOptions` → `buildConverter` → `ConvertFile` → output file
2. **Batch**: flags → `ProcessDirectory` → `findFiles` → `planConversions` → preview, or `convertFiles`
3. **Concurrent batch**: `convertFiles` uses a `renderPool`. The workers render at most `Concurrency` files ahead, while the caller writes the results and reports the progress in the order of the plan
4. **Validation**: files → `GoldmarkValidator`, then `Linter` → text or JSON report (`cmd/validate_report.go`)
