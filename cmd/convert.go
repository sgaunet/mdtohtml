package cmd

import (
	"fmt"
	"io"

	"github.com/sgaunet/mdtohtml/pkg/converter"
	"github.com/sgaunet/mdtohtml/pkg/htmldoc"
	"github.com/sgaunet/mdtohtml/pkg/pdf"
)

// pageOptions groups what the flags about the page and its CSS lead to.
type pageOptions struct {
	cssSource     string
	additionalCSS string
	noCSS         bool
	template      *htmldoc.CustomTemplate // nil for the default page
}

// resolvePageOptions loads the template and the CSS given by the flags.
func resolvePageOptions() (pageOptions, error) {
	page := pageOptions{noCSS: noCSS}
	if templateFile != "" {
		tmpl, err := readTemplateFile(templateFile)
		if err != nil {
			return pageOptions{}, err
		}
		withCSS := cssFile != "" || cssURL != "" || additionalCSSFile != ""
		if withCSS && !noCSS && !tmpl.UsesCSS() {
			return pageOptions{}, fmt.Errorf("%w: %s", errTemplateWithoutCSS, templateFile)
		}
		page.template = tmpl
	}

	var err error
	page.cssSource, page.additionalCSS, err = resolveCSSOptions(cssFile, cssURL, additionalCSSFile, noCSS)
	if err != nil {
		return pageOptions{}, err
	}
	return page, nil
}

func runConversion(
	stderr io.Writer,
	inputFilePath, outputFilePath string,
	smartypants, latexdashes, fractions, safeMode bool,
	page pageOptions,
	format, pageSize, margin string,
) error {
	options := converter.Options{
		SmartPunctuation: smartypants,
		LaTeXDashes:      latexdashes,
		Fractions:        fractions,
		SafeMode:         safeMode,
		CSSSource:        page.cssSource,
		AdditionalCSS:    page.additionalCSS,
		NoCSS:            page.noCSS,
		Template:         page.template,
	}

	var missing missingImages
	conv, err := buildConverter(options, format, pageSize, margin, &missing)
	if err != nil {
		return err
	}
	defer missing.report(stderr)

	if err := conv.ConvertFile(inputFilePath, outputFilePath); err != nil {
		return fmt.Errorf("conversion failed: %w", err)
	}
	return nil
}

// buildConverter returns a converter.Converter implementation for the given
// output format. PDF wraps the HTML pipeline; HTML uses it directly. The images
// that cannot be in a PDF are added to missing.
func buildConverter(
	options converter.Options, format, pageSize, margin string, missing *missingImages,
) (converter.Converter, error) {
	if format == formatPDF {
		m, err := pdf.ParseMargin(margin)
		if err != nil {
			return nil, fmt.Errorf("invalid PDF options: %w", err)
		}
		pdfConv, err := pdf.New(options, pdf.Options{
			PageSize: pageSize,
			Margins:  pdf.Margins{Top: m, Right: m, Bottom: m, Left: m},

			OnMissingImage: missing.add,
		})
		if err != nil {
			return nil, fmt.Errorf("invalid PDF options: %w", err)
		}
		return pdfConv, nil
	}
	return converter.NewCompleteConverter(options), nil
}
