// Package pdf converts Markdown to PDF by piping the existing Markdown→HTML
// pipeline straight into the folio HTML→PDF engine. No temporary HTML files
// are written: the rendered HTML lives only in memory between the two stages.
package pdf

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	folio "github.com/carlos7ags/folio/document"
	folioHTML "github.com/carlos7ags/folio/html"
	"github.com/carlos7ags/folio/layout"

	"github.com/sgaunet/mdtohtml/pkg/converter"
)

// pdfFontOverrideCSS gives code a fixed-width font. folio only reads the first
// font of a CSS font-family list, and replaces the fonts it does not know with
// Helvetica: "SFMono-Regular,Consolas,...,monospace" in the GitHub stylesheet, or
// "Menlo, monospace" in the CSS of a user, would not be fixed-width. With the
// generic "monospace" alone, folio uses Courier.
const pdfFontOverrideCSS = `
body code,
body kbd,
body samp,
body tt {
  font-family: monospace;
}
body pre,
body pre code,
body pre > code {
  font-family: monospace;
}
`

// pdfFontSizeCSS sets the sizes that the "em" and "%" of the default CSS start from.
// folio applies them to the size that the element already has, not to that of its
// parent, and gives its own sizes to the headings. The rules of the default CSS, such
// as "body h1", have a higher specificity: they apply after these.
//
// The code blocks are smaller than in HTML: 80 characters fit on a line of an A4 page.
const pdfFontSizeCSS = `
h1, h2, h3, h4, h5, h6 {
  font-size: 1rem;
}
pre {
  font-size: 9pt;
}
`

// Converter renders Markdown directly to PDF. It satisfies converter.Converter
// so it can be plugged into the existing batch processor without any changes
// to the file-walking or path logic.
type Converter struct {
	htmlConv *converter.CompleteConverter
	pageSize folio.PageSize
	margins  layout.Margins

	onMissingImage func(inputPath, src string, err error)
}

// New builds a PDF converter from the same options the HTML pipeline uses,
// plus PDF-specific options (page size, margins).
func New(opts converter.Options, pdfOpts Options) (*Converter, error) {
	ps, err := resolvePageSize(pdfOpts.PageSize)
	if err != nil {
		return nil, err
	}
	if opts.AdditionalCSS == "" {
		opts.AdditionalCSS = pdfFontOverrideCSS
	} else {
		opts.AdditionalCSS = opts.AdditionalCSS + "\n" + pdfFontOverrideCSS
	}
	if opts.CSSSource == "" { // it would replace the sizes of another CSS
		opts.AdditionalCSS += pdfFontSizeCSS
	}
	return &Converter{
		htmlConv: converter.NewCompleteConverter(opts),
		pageSize: ps,
		margins: layout.Margins{
			Top:    pdfOpts.Margins.Top,
			Right:  pdfOpts.Margins.Right,
			Bottom: pdfOpts.Margins.Bottom,
			Left:   pdfOpts.Margins.Left,
		},
		onMissingImage: pdfOpts.OnMissingImage,
	}, nil
}

// Convert renders Markdown to PDF bytes. Relative image references will not
// resolve from this entry point because no input file is known; use
// ConvertFile or ConvertInput when assets need to load from disk.
func (c *Converter) Convert(input []byte) ([]byte, error) {
	return c.ConvertInput(input, "")
}

// ConvertInput renders PDF bytes from input, the content of the file inputPath.
// It does not read this file: relative images start from its directory.
//
// As in HTML, the path of an image can lead out of this directory ("../logo.png").
// The PDF of a Markdown file that you do not trust can have any image that you can
// read.
func (c *Converter) ConvertInput(input []byte, inputPath string) ([]byte, error) {
	htmlBytes, err := c.htmlConv.Convert(input)
	if err != nil {
		return nil, fmt.Errorf("markdown to HTML: %w", err)
	}

	doc, err := c.renderPDF(string(htmlBytes), inputPath)
	if err != nil {
		return nil, err
	}

	var buf bytes.Buffer
	if _, err := doc.WriteTo(&buf); err != nil {
		return nil, fmt.Errorf("writing PDF: %w", err)
	}
	return buf.Bytes(), nil
}

// ConvertFile reads a Markdown file and writes the PDF to outputPath. The
// input file's directory is wired into folio's BaseFS so relative image
// references (e.g. ./img/foo.png) resolve correctly, see [Converter.ConvertInput].
func (c *Converter) ConvertFile(inputPath, outputPath string) error {
	if err := converter.CheckOutputPath(inputPath, outputPath); err != nil {
		return fmt.Errorf("writing PDF: %w", err)
	}

	input, err := os.ReadFile(inputPath)
	if err != nil {
		if os.IsPermission(err) {
			return fmt.Errorf("permission denied reading file '%s': %w", inputPath, err)
		}
		return fmt.Errorf("error reading file '%s': %w", inputPath, err)
	}

	htmlBytes, err := c.htmlConv.Convert(input)
	if err != nil {
		return fmt.Errorf("markdown to HTML: %w", err)
	}

	doc, err := c.renderPDF(string(htmlBytes), inputPath)
	if err != nil {
		return err
	}

	if err := doc.Save(outputPath); err != nil {
		if os.IsPermission(err) {
			return fmt.Errorf("permission denied writing file '%s': %w", outputPath, err)
		}
		return fmt.Errorf("error writing file '%s': %w", outputPath, err)
	}
	return nil
}

// renderPDF runs folio's HTML→PDF stage. The @page rules found in the source
// HTML take precedence over the page size and margins of the converter. Relative
// images start from the directory of inputPath. If it is empty, they are not found,
// and the document must inline its images.
func (c *Converter) renderPDF(htmlStr, inputPath string) (*folio.Document, error) {
	// With StrictAssets, folio returns the result along with the missing assets.
	opts := &folioHTML.Options{StrictAssets: c.onMissingImage != nil}
	if inputPath != "" {
		opts.BaseFS = assetFS(filepath.Dir(inputPath))
	}
	result, err := folioHTML.ConvertFull(prepareHTML(htmlStr), opts)
	if result == nil {
		return nil, fmt.Errorf("HTML to PDF: %w", err)
	}
	c.reportMissingImages(inputPath, err)

	doc := folio.NewDocument(c.pageSize)
	doc.SetMargins(c.margins)
	if result.PageConfig != nil {
		setDefaultMargins(result.PageConfig, c.margins)
	}
	if err := doc.AddConvertResult(result); err != nil {
		return nil, fmt.Errorf("HTML to PDF: %w", err)
	}
	doc.SetAutoBookmarks(true)
	return doc, nil
}

// reportMissingImages calls onMissingImage for the images among the assets that
// folio could not load, joined in err. The others are the fonts and backgrounds
// of the CSS.
func (c *Converter) reportMissingImages(inputPath string, err error) {
	var failures interface{ Unwrap() []error }
	if !errors.As(err, &failures) {
		return
	}
	for _, failure := range failures.Unwrap() {
		var asset *folioHTML.AssetError
		if !errors.As(failure, &asset) || (asset.Category != "image" && asset.Category != "SVG image") {
			continue
		}
		cause := asset.Err
		if errors.Is(cause, folioHTML.ErrRemoteFetchDisabled) {
			cause = ErrRemoteImage
		}
		c.onMissingImage(inputPath, strings.ReplaceAll(asset.Ref, encodedParent, ".."), cause)
	}
}

// setDefaultMargins gives the margins m to the sides that no @page rule sets,
// which folio leaves at 0. The other sides are not lost: folio computes them
// from the CSS when the result is added to a document.
func setDefaultMargins(pc *folioHTML.PageConfig, m layout.Margins) {
	pc.MarginTop, pc.MarginRight, pc.MarginBottom, pc.MarginLeft = m.Top, m.Right, m.Bottom, m.Left
	for _, variant := range []*folioHTML.PageMargins{pc.First, pc.Left, pc.Right} {
		if variant != nil {
			variant.Top, variant.Right, variant.Bottom, variant.Left = m.Top, m.Right, m.Bottom, m.Left
		}
	}
}
