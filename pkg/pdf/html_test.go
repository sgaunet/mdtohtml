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

// TestConvert_TaskList checks that the state of a task is readable, on the line
// of its text.
func TestConvert_TaskList(t *testing.T) {
	tests := map[string]string{
		"tight list": "- [x] done\n- [ ] todo\n  - [x] nested\n",
		"loose list": "- [x] done\n\n- [ ] todo\n\n  - [x] nested\n",
		"raw HTML": `<ul><li><INPUT type="CheckBox" checked> done</li><li><input type=checkbox /> todo</li>` +
			`<li><input checked type='checkbox'> nested</li></ul>`,
	}
	for name, markdown := range tests {
		t.Run(name, func(t *testing.T) {
			_, page := firstPage(t, markdown, converter.DefaultOptions())
			text := pageText(t, page)
			for _, want := range []string{"[x] done", "[ ] todo", "[x] nested"} {
				if !strings.Contains(text, want) {
					t.Errorf("text = %q, want it to contain %q", text, want)
				}
			}
			if strings.Contains(text, "?") {
				t.Errorf("text = %q, with a character missing from the font", text)
			}
		})
	}
}

// TestConvert_OtherHTML checks that the rest of the page is left as it is.
func TestConvert_OtherHTML(t *testing.T) {
	const markdown = "`<input type=\"checkbox\">` &amp; &lt;b&gt; <!-- <input type=\"checkbox\"> --> 1 < 2 <u>é</u>\n"
	_, page := firstPage(t, markdown, converter.DefaultOptions())
	const want = `<input type="checkbox"> & <b> 1 < 2 é`
	if text := strings.Join(strings.Fields(pageText(t, page)), " "); text != want {
		t.Errorf("text = %q, want %q", text, want)
	}
}

// TestConvert_TaskListSpaces checks that the words of a task are as far from each
// other as in a paragraph. The extracted text has spaces even if they touch.
func TestConvert_TaskListSpaces(t *testing.T) {
	distance := func(markdown string) float64 {
		_, page := firstPage(t, markdown, converter.DefaultOptions())
		spans, err := page.TextSpans()
		if err != nil {
			t.Fatalf("reading the text: %v", err)
		}
		position := func(word string) float64 {
			i := slices.IndexFunc(spans, func(s reader.TextSpan) bool { return strings.TrimSpace(s.Text) == word })
			if i < 0 {
				t.Fatalf("no word %q in %+v", word, spans)
			}
			return spans[i].X
		}
		return position("bold") - position("done")
	}
	got, want := distance("- [x] done **bold**\n"), distance("done **bold**\n")
	if math.Abs(got-want) > 0.01 {
		t.Errorf("distance between the words = %.2f points, want %.2f", got, want)
	}
}
