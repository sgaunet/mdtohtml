# Code Patterns & Best Practices

## Error Handling

Each package declares sentinel errors, `Err*` in `pkg/` (mostly in `errors.go`) and `err*` in `cmd/`. They are wrapped with the details, and each layer adds its context:

```go
// pkg/converter/paths.go, CheckOutputPath
return fmt.Errorf("%w: %s", ErrSameFile, outputPath)

// pkg/processor/concurrency.go, writeNext
return fmt.Errorf("checking output: %w", err)
```

Callers and tests use `errors.Is`, and never compare messages to identify an error. `validate` goes on after a failure and joins the errors of all the files with `errors.Join`.

## Options

- Options are plain structs (`converter.Options`, `pdf.Options`, `processor.ProcessOptions`), not functional options.
- `converter` and `pdf` have a `DefaultOptions` function. The empty fields of `ProcessOptions` get their default when they are used.
- They are part of the public API: document each field, and keep the zero value useful.

## Testing Patterns

- Files are named `*_test.go`, next to the code. `pkg/` tests are in `package foo_test`. `processor/export_test.go` is the only bridge to unexported code.
- Tests are tables with subtests. The linter tests use `lintTest` and `runLintTests`, which run each case with and without typography.
- Fakes are small types written by hand that implement `converter.Converter`, such as `pairedConverter` in `processor/concurrency_test.go`. There is no mocking library.

## Adding a Lint Rule

1. Add the `Rule*` constant and its comment in `pkg/validator/linter.go`.
2. Add the check in `pkg/validator/rules.go`, and call it from `document.check`.
3. Report with `d.report(offset, rule, message)`. The offset is a position in the source.
4. Add a `TestLinter_*` table with valid and invalid documents.
5. Add the rule to the table of the README, and to the help of `cmd/validate.go` if needed.

Check how GitHub renders the document: it can differ from Goldmark.

## Adding a Converter

1. Implement `Convert` and `ConvertFile`. `ConvertFile` starts with `converter.CheckOutputPath`.
2. Make `Convert` safe for concurrent use. Batches with `Concurrency` above 1 never call `ConvertFile`.
3. Add `ConvertInput(input []byte, inputPath string) ([]byte, error)` if the output depends on the path of the input, as for the images of a PDF.
4. Select it in `buildConverter` (`cmd/convert.go`), and add the format to `resolveFormat` and `extForFormat` (`cmd/helpers.go`).
