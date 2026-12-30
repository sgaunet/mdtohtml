package pdf_test

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"regexp"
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

// TestConvert_FontSizes checks the sizes of the text, in points. They are those of
// the HTML page (1px is 0.75pt), except for the code blocks, which are smaller.
func TestConvert_FontSizes(t *testing.T) {
	const markdown = "# h1 `inOne`\n\n## h2 `inTwo`\n\n### h3\n\n#### h4\n\n##### h5\n\n###### h6\n\n" +
		"done `inText`\n\n- `inItem`\n\n> `inQuote`\n\n| `inHeader` |\n|---|\n| `inCell` |\n\n```\nblock\n```\n"

	tests := []struct {
		name string
		set  func(*converter.Options)
		want map[string]float64
	}{
		{"default CSS", func(*converter.Options) {}, map[string]float64{
			"h1": 24, "h2": 18, "h3": 15, "h4": 12, "h5": 10.5, "h6": 10.2, "done": 12,
			"inOne": 20.4, "inTwo": 15.3,
			"inText": 10.2, "inItem": 10.2, "inQuote": 10.2, "inHeader": 10.2, "inCell": 10.2,
			"block": 7.65,
		}},
		{"smaller text", func(o *converter.Options) {
			o.AdditionalCSS = "body { font-size: 12px; }"
		}, map[string]float64{"done": 9, "inText": 7.65, "inItem": 7.65, "block": 7.65}},
		{"sizes of the user", func(o *converter.Options) {
			o.AdditionalCSS = "body h1 { font-size: 20px; } body code { font-size: 14px; } body pre { font-size: 16px; }"
		}, map[string]float64{"h1": 15, "h2": 18, "inOne": 10.5, "inText": 10.5, "block": 12}},
		{"instead of the default CSS", func(o *converter.Options) {
			o.CSSSource = "h1 { font-size: 20px; } code { font-size: 50%; } pre { font-size: 16px; }"
		}, map[string]float64{"h1": 15, "h2": 18, "inOne": 7.5, "inText": 6, "block": 12}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			opts := converter.DefaultOptions()
			tt.set(&opts)
			_, page := firstPage(t, markdown, opts)
			spans, err := page.TextSpans()
			if err != nil {
				t.Fatalf("reading the text: %v", err)
			}
			got := map[string]float64{}
			for _, span := range spans {
				got[strings.TrimSpace(span.Text)] = span.Height
			}
			for word, want := range tt.want {
				if size, ok := got[word]; !ok || math.Abs(size-want) > 0.01 {
					t.Errorf("size of %q = %.2f, want %.2f", word, size, want)
				}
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

// TestConvert_ListSpaces checks that the words of an item are as far from each
// other as in a paragraph. The extracted text has spaces even if they touch.
func TestConvert_ListSpaces(t *testing.T) {
	distances := func(t *testing.T, markdown string) [2]float64 {
		t.Helper()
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
		return [2]float64{position("bold") - position("done"), position("end") - position("bold")}
	}

	items := map[string]string{
		"bullet":  "- ",
		"ordered": "1. ",
		"nested":  "- parent\n  - ",
		"task":    "- [x] ",
		"loose":   "- first\n\n- ",
	}
	for _, inline := range []string{"**bold**", "*bold*", "`bold`", "[bold](https://example.com)", "~~bold~~"} {
		text := "done " + inline + " end\n"
		want := distances(t, text)
		for name, marker := range items {
			t.Run(name+" "+inline, func(t *testing.T) {
				got := distances(t, marker+text)
				if math.Abs(got[0]-want[0]) > 0.01 || math.Abs(got[1]-want[1]) > 0.01 {
					t.Errorf("distances between the words = %.2f points, want %.2f", got, want)
				}
			})
		}
	}
}

// TestConvert_ListAcrossPages checks that no text is lost where a page ends. Each
// list starts on a new page, below an empty block: the heights go from a list that
// ends with the page to a list that starts on the next one.
func TestConvert_ListAcrossPages(t *testing.T) {
	const pageBreak = "<div style=\"page-break-before: always; height: %dpt\"></div>\n\n"
	lists := map[string]string{
		"tight":              "- a%[1]d\n- b%[1]d\n- c%[1]d\n",
		"ordered":            "1. a%[1]d\n2. b%[1]d\n3. c%[1]d\n",
		"loose":              "- a%[1]d\n\n- b%[1]d\n\n- c%[1]d\n",
		"task":               "- [x] a%[1]d\n- [ ] b%[1]d\n- [x] c%[1]d\n",
		"nested":             "- a%[1]d\n  - b%[1]d\n    - c%[1]d\n    - d%[1]d\n  - e%[1]d\n- f%[1]d\n",
		"wrapped":            "- a%[1]d " + strings.Repeat("word ", 40) + "b%[1]d\n- c%[1]d\n",
		"longer than a page": "- a%[1]d\n" + strings.Repeat("  - word\n", 60) + "  - b%[1]d\n- c%[1]d\n",
	}
	id := regexp.MustCompile(`[a-f]\d+`)
	for name, list := range lists {
		t.Run(name, func(t *testing.T) {
			var markdown strings.Builder
			for height := 540; height <= 670; height += 3 {
				fmt.Fprintf(&markdown, pageBreak+list+"\n", height)
			}
			want := id.FindAllString(regexp.MustCompile(`<.*>`).ReplaceAllString(markdown.String(), ""), -1)

			var got []string
			for _, page := range readPages(t, convert(t, markdown.String(), "", pdf.DefaultOptions())) {
				got = append(got, id.FindAllString(pageText(t, page), -1)...)
			}
			if !slices.Equal(got, want) {
				t.Errorf("text = %v, want %v", got, want)
			}
		})
	}
}

// writeImage creates a small PNG file, and its directory.
func writeImage(t *testing.T, path string) {
	t.Helper()
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewGray(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
}

// TestConvert_Images checks that a PDF has the images that a browser finds from
// the directory of the document.
func TestConvert_Images(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "docs", "guide")
	for _, path := range []string{
		filepath.Join(root, "docs", "up.png"),
		filepath.Join(root, "top.png"),
		filepath.Join(dir, "same.png"),
		filepath.Join(dir, "img", "my pic.png"),
		filepath.Join(dir, "img", "é.png"),
		filepath.Join(dir, "img", "100%.png"),
	} {
		writeImage(t, path)
	}

	tests := []struct {
		name, markdown string
		images         int
	}{
		{"same directory", "![i](same.png)", 1},
		{"current directory", "![i](./same.png)", 1},
		{"parent directory", "![i](../up.png)", 1},
		{"parent of the parent", "![i](../../top.png)", 1},
		{"through a parent", "![i](img/../../up.png)", 1},
		{"space", "![i](<img/my pic.png>)", 1},
		{"encoded space", "![i](img/my%20pic.png)", 1},
		{"accent", "![i](img/é.png)", 1},
		{"percent sign", "![i](img/100%25.png)", 1},
		{"query", "![i](same.png?raw=1)", 1},
		{"reference", "![i][ref]\n\n[ref]: ../up.png", 1},
		{"raw HTML", `<img src="../up.png" width="20">`, 1},
		{"raw HTML with a space", `<p align="center"><IMG alt=i src='img/my pic.png'/></p>`, 1},
		{"invalid encoding", `<img alt="i" src="img/100%.png">`, 1},
		{"several", "![i](../up.png) ![i](same.png)", 2},
		{"missing", "![description](../missing.png)", 0},
		{"remote", "![description](https://example.invalid/../up.png)", 0},
		{"directory", "![description](../guide)", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := newConv(t)
			in, out := filepath.Join(dir, "in.md"), filepath.Join(t.TempDir(), "out.pdf")
			if err := os.WriteFile(in, []byte(tt.markdown), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := c.ConvertFile(in, out); err != nil {
				t.Fatalf("ConvertFile: %v", err)
			}
			file, err := os.ReadFile(out)
			if err != nil {
				t.Fatal(err)
			}
			data, err := c.ConvertInput([]byte(tt.markdown), in)
			if err != nil {
				t.Fatalf("ConvertInput: %v", err)
			}
			for method, pdf := range map[string][]byte{"ConvertFile": file, "ConvertInput": data} {
				page := readPages(t, pdf)[0]
				images, err := page.ImageRefs()
				if err != nil {
					t.Fatalf("%s: reading the images: %v", method, err)
				}
				if len(images) != tt.images {
					t.Errorf("%s: %d images, want %d", method, len(images), tt.images)
				}
				if text := pageText(t, page); tt.images == 0 && !strings.Contains(text, "description") {
					t.Errorf("%s: text = %q, without the description of the image", method, text)
				}
			}
		})
	}
}

// TestConvert_MissingImageText checks that an image without a description is
// replaced by its path, as it is in the document.
func TestConvert_MissingImageText(t *testing.T) {
	data, err := newConv(t).ConvertInput([]byte("![](../missing.png)"), filepath.Join(t.TempDir(), "in.md"))
	if err != nil {
		t.Fatal(err)
	}
	const want = "[image: ../missing.png]"
	if text := pageText(t, readPages(t, data)[0]); !strings.Contains(text, want) {
		t.Errorf("text = %q, want %q", text, want)
	}
}

// TestOptions_OnMissingImage checks that the images that are not in the PDF are
// reported as they are in the document, and that the PDF is still written.
func TestOptions_OnMissingImage(t *testing.T) {
	root := t.TempDir()
	in := filepath.Join(root, "docs", "in.md")
	writeImage(t, filepath.Join(root, "up.png"))
	writeImage(t, filepath.Join(root, "docs", "same.png"))
	if err := os.WriteFile(filepath.Join(root, "invalid.png"), []byte("not an image"), 0o600); err != nil {
		t.Fatal(err)
	}
	const markdown = "![](same.png) ![](../up.png) ![](https://example.invalid/a.png) ![](../gone.svg)\n\n" +
		"text ![](../invalid.png)\n\n- [x] ![](img/no%20file.png)\n"
	if err := os.WriteFile(in, []byte(markdown), 0o600); err != nil {
		t.Fatal(err)
	}

	type missing struct {
		inputPath, src string
		err            error
	}
	var got []missing
	pdfOpts := pdf.DefaultOptions()
	pdfOpts.OnMissingImage = func(inputPath, src string, err error) {
		got = append(got, missing{inputPath, src, err})
	}
	opts := converter.DefaultOptions()
	opts.AdditionalCSS = "@font-face { font-family: x; src: url(gone.ttf); } p { background-image: url(gone.png); }"
	c, err := pdf.New(opts, pdfOpts)
	if err != nil {
		t.Fatal(err)
	}
	check := func(t *testing.T, want []missing) {
		t.Helper()
		if len(got) != len(want) {
			t.Fatalf("missing images = %+v, want %d of them", got, len(want))
		}
		for i := range want {
			if got[i].inputPath != want[i].inputPath || got[i].src != want[i].src {
				t.Errorf("missing image = %+v, want %+v", got[i], want[i])
			}
			if got[i].err == nil || (want[i].err != nil && !errors.Is(got[i].err, want[i].err)) {
				t.Errorf("%s: error = %v, want wrapping %v", got[i].src, got[i].err, want[i].err)
			}
		}
	}
	all := []missing{
		{in, "https://example.invalid/a.png", pdf.ErrRemoteImage},
		{in, "../gone.svg", fs.ErrNotExist},
		{in, "../invalid.png", nil},
		{in, "img/no%20file.png", fs.ErrNotExist},
	}

	t.Run("ConvertFile", func(t *testing.T) {
		got = nil
		out := filepath.Join(t.TempDir(), "out.pdf")
		if err := c.ConvertFile(in, out); err != nil {
			t.Fatalf("ConvertFile: %v", err)
		}
		if data, err := os.ReadFile(out); err != nil || !bytes.HasPrefix(data, []byte("%PDF-")) {
			t.Errorf("the PDF is not written: %v", err)
		}
		check(t, all)
	})
	t.Run("ConvertInput", func(t *testing.T) {
		got = nil
		if _, err := c.ConvertInput([]byte(markdown), in); err != nil {
			t.Fatalf("ConvertInput: %v", err)
		}
		check(t, all)
	})
	t.Run("Convert", func(t *testing.T) {
		got = nil
		if _, err := c.Convert([]byte("![](same.png)")); err != nil {
			t.Fatalf("Convert: %v", err)
		}
		check(t, []missing{{"", "same.png", nil}})
	})
}
