package converter

import (
	"fmt"
	"os"

	"github.com/sgaunet/mdtohtml/pkg/heading"
	"github.com/sgaunet/mdtohtml/pkg/htmldoc"
)

// CompleteConverter combines markdown conversion with title extraction and HTML templating.
type CompleteConverter struct {
	goldmarkConverter *GoldmarkConverter
	titleExtractor    heading.TitleExtractor
	htmlTemplate      htmldoc.HTMLTemplate
	noCSS             bool

	// customTemplate, if set, replaces htmlTemplate. It gets the stylesheet in css.
	customTemplate *htmldoc.CustomTemplate
	css            string
}

// NewCompleteConverter creates a new complete converter with all components.
func NewCompleteConverter(opts Options) *CompleteConverter {
	var tmpl *htmldoc.GitHubTemplate
	switch {
	case opts.CSSSource != "" && opts.AdditionalCSS != "":
		tmpl = htmldoc.NewGitHubTemplateWithCSS(opts.CSSSource + "\n" + opts.AdditionalCSS)
	case opts.CSSSource != "":
		tmpl = htmldoc.NewGitHubTemplateWithCSS(opts.CSSSource)
	case opts.AdditionalCSS != "":
		tmpl = htmldoc.NewGitHubTemplateWithAdditionalCSS(opts.AdditionalCSS)
	default:
		tmpl = htmldoc.NewGitHubTemplate()
	}

	css := tmpl.CSS()
	if opts.NoCSS {
		css = ""
	}

	goldmarkConverter := NewGoldmarkConverter(opts)
	return &CompleteConverter{
		goldmarkConverter: goldmarkConverter,
		// The same parser gives the title the typography of the rendered heading.
		titleExtractor: heading.NewMarkdownTitleExtractorWithParser(goldmarkConverter.Parser()),
		htmlTemplate:   tmpl,
		noCSS:          opts.NoCSS,
		customTemplate: opts.Template,
		css:            css,
	}
}

// NewCompleteConverterWithComponents creates a complete converter with custom components,
// allowing callers to replace the default title extractor or HTML template.
// This is useful for customizing the output format without modifying the core
// markdown conversion logic.
//
// Parameters:
//   - goldmarkConverter: the Goldmark-based markdown converter (use [NewGoldmarkConverter])
//   - titleExtractor: extracts a document title from markdown (implements [heading.TitleExtractor])
//   - htmlTemplate: wraps converted HTML with document structure and CSS (implements [htmldoc.HTMLTemplate])
func NewCompleteConverterWithComponents(
	goldmarkConverter *GoldmarkConverter,
	titleExtractor heading.TitleExtractor,
	htmlTemplate htmldoc.HTMLTemplate,
) *CompleteConverter {
	return &CompleteConverter{
		goldmarkConverter: goldmarkConverter,
		titleExtractor:    titleExtractor,
		htmlTemplate:      htmlTemplate,
	}
}

// Convert transforms markdown content to complete HTML with title and CSS.
func (c *CompleteConverter) Convert(input []byte) ([]byte, error) {
	// Convert markdown to HTML
	htmlContent, err := c.goldmarkConverter.Convert(input)
	if err != nil {
		return nil, err
	}

	// Extract title
	title := c.titleExtractor.ExtractTitle(input)

	if c.customTemplate != nil {
		page, err := c.customTemplate.Render(string(htmlContent), title, c.css)
		if err != nil {
			return nil, fmt.Errorf("error creating the page: %w", err)
		}
		return []byte(page), nil
	}

	// Wrap in HTML document
	html := c.htmlTemplate.Wrap(string(htmlContent), title)

	// Inject CSS unless disabled
	if !c.noCSS {
		html = c.htmlTemplate.InjectCSS(html, "")
	}

	return []byte(html), nil
}

// ConvertFile reads a markdown file and writes the complete HTML output.
func (c *CompleteConverter) ConvertFile(inputPath, outputPath string) error {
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