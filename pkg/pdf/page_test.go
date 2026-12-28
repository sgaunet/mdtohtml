package pdf_test

import (
	"bytes"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/carlos7ags/folio/reader"

	"github.com/sgaunet/mdtohtml/pkg/converter"
	"github.com/sgaunet/mdtohtml/pkg/pdf"
)

// threePages has the word "text" on each of its pages.
const threePages = "text\n\n<div style=\"page-break-before: always\">text</div>\n\n" +
	"<div style=\"page-break-before: always\">text</div>\n"

func convert(t *testing.T, markdown, css string, pdfOpts pdf.Options) []byte {
	t.Helper()
	opts := converter.DefaultOptions()
	opts.AdditionalCSS = css
	c, err := pdf.New(opts, pdfOpts)
	if err != nil {
		t.Fatalf("pdf.New: %v", err)
	}
	out, err := c.Convert([]byte(markdown))
	if err != nil {
		t.Fatalf("Convert: %v", err)
	}
	return out
}

func readPages(t *testing.T, data []byte) []*reader.PageInfo {
	t.Helper()
	r, err := reader.Parse(data)
	if err != nil {
		t.Fatalf("reading PDF: %v", err)
	}
	var pages []*reader.PageInfo
	for i := range r.PageCount() {
		page, err := r.Page(i)
		if err != nil {
			t.Fatalf("reading page %d: %v", i+1, err)
		}
		pages = append(pages, page)
	}
	return pages
}

func pageText(t *testing.T, page *reader.PageInfo) string {
	t.Helper()
	text, err := page.ExtractText()
	if err != nil {
		t.Fatalf("reading text of page %d: %v", page.Number, err)
	}
	return text
}

// TestConvert_PageRuleMatchesOptions checks that @page rules give the same PDF
// as the equivalent options. The rules apply to an A4 page with margins of 90pt.
func TestConvert_PageRuleMatchesOptions(t *testing.T) {
	margins := func(top, right, bottom, left float64) pdf.Margins {
		return pdf.Margins{Top: top, Right: right, Bottom: bottom, Left: left}
	}
	defaults := margins(90, 90, 90, 90)

	tests := []struct {
		name string
		css  string
		want pdf.Options
	}{
		{"size", "@page { size: letter; }", pdf.Options{PageSize: pdf.PageSizeLetter, Margins: defaults}},
		{"margin", "@page { margin: 40pt; }", pdf.Options{Margins: margins(40, 40, 40, 40)}},
		{"zero margin", "@page { margin: 0; }", pdf.Options{}},
		{
			"margin in percent of the page rule size",
			"@page { size: letter; margin: 10%; }",
			pdf.Options{PageSize: pdf.PageSizeLetter, Margins: margins(79.2, 61.2, 79.2, 61.2)},
		},
		{"one side", "@page { margin-top: 200pt; }", pdf.Options{Margins: margins(200, 90, 90, 90)}},
		{"invalid margin", "@page { margin: wide; }", pdf.Options{Margins: defaults}},
		{"last rule wins", "@page { size: a3; } @page { size: a4; }", pdf.Options{Margins: defaults}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := convert(t, threePages, tt.css, pdf.Options{Margins: defaults})
			if want := convert(t, threePages, "", tt.want); !bytes.Equal(got, want) {
				t.Errorf("the PDF differs from the one with options %+v", tt.want)
			}
		})
	}
}

func TestConvert_PageRuleSize(t *testing.T) {
	tests := []struct {
		name          string
		css           string
		width, height float64
	}{
		{"orientation of the size option", "@page { size: landscape; }", 1008, 612},
		{"named size with orientation", "@page { size: letter landscape; }", 792, 612},
		{"dimensions", "@page { size: 300pt 500pt; }", 300, 500},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			opts := pdf.DefaultOptions()
			opts.PageSize = pdf.PageSizeLegal
			for _, page := range readPages(t, convert(t, threePages, tt.css, opts)) {
				if page.Width != tt.width || page.Height != tt.height {
					t.Errorf("page %d is %v x %v, want %v x %v", page.Number, page.Width, page.Height, tt.width, tt.height)
				}
			}
		})
	}
}

// TestConvert_PageRuleVariants checks where the text starts on the first page,
// on a left page and on a right page.
func TestConvert_PageRuleVariants(t *testing.T) {
	tests := []struct {
		name string
		css  string
		want []float64
	}{
		{"first", "@page :first { margin-left: 200pt; }", []float64{200, 90, 90}},
		{"left and right", "@page :left { margin-left: 200pt; } @page :right { margin-left: 40pt; }", []float64{40, 200, 40}},
		{"other side of first", "@page :first { margin-top: 200pt; }", []float64{90, 90, 90}},
		{"other side of first, with a base", "@page { margin: 50pt; } @page :first { margin-top: 200pt; }", []float64{50, 50, 50}},
		{"percent", "@page { size: letter; } @page :first { margin-left: 50%; }", []float64{306, 90, 90}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []float64
			for _, page := range readPages(t, convert(t, threePages, tt.css, pdf.DefaultOptions())) {
				spans, err := page.TextSpans()
				if err != nil {
					t.Fatal(err)
				}
				if len(spans) == 0 {
					t.Fatalf("page %d has no text", page.Number)
				}
				got = append(got, math.Round(spans[0].X))
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("text starts at %v, want %v", got, tt.want)
			}
		})
	}
}

func TestConvert_PageRuleMarginBoxes(t *testing.T) {
	const css = `
@page { @bottom-center { content: "BASE"; } }
@page :first { @bottom-center { content: "FIRST"; } }
@page :left { @bottom-center { content: "LEFT"; } }
@page :right { @top-center { content: "RIGHT"; } }`
	want := [][]string{{"FIRST"}, {"LEFT"}, {"BASE", "RIGHT"}}

	pages := readPages(t, convert(t, threePages, css, pdf.DefaultOptions()))
	if len(pages) != len(want) {
		t.Fatalf("got %d pages, want %d", len(pages), len(want))
	}
	for i, page := range pages {
		text := pageText(t, page)
		for _, s := range want[i] {
			if !strings.Contains(text, s) {
				t.Errorf("page %d does not contain %q: %q", page.Number, s, text)
			}
		}
	}
}

func TestConvert_AbsoluteElement(t *testing.T) {
	const markdown = "text\n\n<div style=\"position: absolute; top: 300pt; left: 200pt\">stamp</div>\n"
	pages := readPages(t, convert(t, markdown, "", pdf.DefaultOptions()))
	if text := pageText(t, pages[0]); !strings.Contains(text, "stamp") {
		t.Errorf("the absolutely positioned element is missing: %q", text)
	}
}
