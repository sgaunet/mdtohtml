package pdf_test

import (
	"bytes"
	"testing"

	"github.com/carlos7ags/folio/reader"

	"github.com/sgaunet/mdtohtml/pkg/converter"
	"github.com/sgaunet/mdtohtml/pkg/pdf"
)

// firstPage converts Markdown with the default PDF options.
func firstPage(t *testing.T, markdown string, opts converter.Options) ([]byte, *reader.PageInfo) {
	t.Helper()
	c, err := pdf.New(opts, pdf.DefaultOptions())
	if err != nil {
		t.Fatalf("pdf.New: %v", err)
	}
	out, err := c.Convert([]byte(markdown))
	if err != nil {
		t.Fatalf("Convert: %v", err)
	}
	return out, readPages(t, out)[0]
}

// TestConvert_CodeBackground checks that the CSS of the user applies to code
// as it does in HTML.
func TestConvert_CodeBackground(t *testing.T) {
	const markdown = "some `code` here\n"
	green := [3]float64{0, 1, 0}

	tests := []struct {
		name string
		set  func(*converter.Options)
	}{
		{"instead of the default CSS", func(o *converter.Options) {
			o.CSSSource = "code { background-color: #00ff00; }"
		}},
		{"after the default CSS", func(o *converter.Options) {
			o.AdditionalCSS = "body code { background-color: #00ff00; }"
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			opts := converter.DefaultOptions()
			tt.set(&opts)
			_, page := firstPage(t, markdown, opts)
			paths, err := page.PathOps()
			if err != nil {
				t.Fatalf("reading the shapes: %v", err)
			}
			for _, path := range paths {
				if path.FillColor == green {
					return
				}
			}
			t.Errorf("no green background in %+v", paths)
		})
	}

	// The default background is almost transparent: opaque, it would hide the text.
	t.Run("default CSS", func(t *testing.T) {
		out, _ := firstPage(t, markdown, converter.DefaultOptions())
		if !bytes.Contains(out, []byte("/ca 0.05")) {
			t.Error("the background of the code is not translucent")
		}
	})
}

// TestConvert_CodeFont checks that code has a fixed-width font, even if the
// first font of the CSS is not available.
func TestConvert_CodeFont(t *testing.T) {
	for name, css := range map[string]string{
		"default CSS": "",
		"user CSS":    "code, pre { font-family: Menlo, monospace; }",
	} {
		t.Run(name, func(t *testing.T) {
			opts := converter.DefaultOptions()
			opts.CSSSource = css
			out, _ := firstPage(t, "`inline`\n\n```\nfenced\n```\n", opts)
			if !bytes.Contains(out, []byte("/BaseFont /Courier")) || bytes.Contains(out, []byte("/BaseFont /Helvetica")) {
				t.Error("the code is not in Courier")
			}
		})
	}
}
