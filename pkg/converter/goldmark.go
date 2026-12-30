package converter

import (
	"bytes"
	"fmt"
	"os"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer/html"
)

// GoldmarkConverter implements the Converter interface using the Goldmark library.
type GoldmarkConverter struct {
	md      goldmark.Markdown
	options Options
}

// NewGoldmarkConverter creates a new converter with the given options.
func NewGoldmarkConverter(opts Options) *GoldmarkConverter {
	extensions := append([]goldmark.Extender{
		extension.GFM,
		extension.DefinitionList,
		extension.Footnote,
	}, typographyExtensions(opts)...)

	var md goldmark.Markdown
	if opts.SafeMode {
		md = goldmark.New(
			goldmark.WithExtensions(extensions...),
			goldmark.WithParserOptions(
				parser.WithAutoHeadingID(),
			),
			goldmark.WithRendererOptions(
				html.WithXHTML(),
			),
		)
	} else {
		md = goldmark.New(
			goldmark.WithExtensions(extensions...),
			goldmark.WithParserOptions(
				parser.WithAutoHeadingID(),
			),
			goldmark.WithRendererOptions(
				html.WithXHTML(),
				html.WithUnsafe(),
			),
		)
	}

	return &GoldmarkConverter{
		md:      md,
		options: opts,
	}
}

// Parser returns the parser of the converter. Documents parsed with it have the
// same structure, typography and heading IDs as the converted ones.
func (c *GoldmarkConverter) Parser() parser.Parser {
	return c.md.Parser()
}

// Convert transforms markdown content to HTML.
func (c *GoldmarkConverter) Convert(input []byte) ([]byte, error) {
	var buf bytes.Buffer
	if err := c.md.Convert(input, &buf); err != nil {
		return nil, fmt.Errorf("error converting markdown: %w", err)
	}
	return buf.Bytes(), nil
}

// ConvertFile reads a markdown file and writes the HTML output.
func (c *GoldmarkConverter) ConvertFile(inputPath, outputPath string) error {
	if err := CheckOutputPath(inputPath, outputPath); err != nil {
		return err
	}

	input, err := os.ReadFile(inputPath)
	if err != nil {
		if os.IsPermission(err) {
			return fmt.Errorf("permission denied reading file '%s': %w", inputPath, err)
		}
		return fmt.Errorf("error reading file '%s': %w", inputPath, err)
	}

	output, err := c.Convert(input)
	if err != nil {
		return err
	}

	const defaultFileMode = 0644
	if err := os.WriteFile(outputPath, output, defaultFileMode); err != nil {
		if os.IsPermission(err) {
			return fmt.Errorf("permission denied writing file '%s': %w", outputPath, err)
		}
		return fmt.Errorf("error writing file '%s': %w", outputPath, err)
	}

	return nil
}