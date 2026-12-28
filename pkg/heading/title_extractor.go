package heading

import (
	"bufio"
	"bytes"
	"html"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	goldmarkhtml "github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/text"
)

// MarkdownTitleExtractor implements TitleExtractor for markdown content.
type MarkdownTitleExtractor struct {
	parser parser.Parser
}

// NewMarkdownTitleExtractor creates a new markdown title extractor. It keeps the
// typography of the source: see [NewMarkdownTitleExtractorWithParser].
func NewMarkdownTitleExtractor() *MarkdownTitleExtractor {
	md := goldmark.New(goldmark.WithExtensions(
		extension.GFM,
		extension.DefinitionList,
		extension.Footnote,
	))
	return NewMarkdownTitleExtractorWithParser(md.Parser())
}

// NewMarkdownTitleExtractorWithParser creates a markdown title extractor using
// the given parser. With the parser that renders the document, the title is the
// same text as the rendered heading, typography included.
func NewMarkdownTitleExtractorWithParser(p parser.Parser) *MarkdownTitleExtractor {
	return &MarkdownTitleExtractor{parser: p}
}

// ExtractTitle returns the text of the first level-1 heading that has some, or
// an empty string. Headings inside another block, such as a quote, are ignored.
func (e *MarkdownTitleExtractor) ExtractTitle(content []byte) string {
	doc := e.parser.Parse(text.NewReader(content))
	for node := doc.FirstChild(); node != nil; node = node.NextSibling() {
		h, ok := node.(*ast.Heading)
		if !ok || h.Level != 1 {
			continue
		}
		if title := plainText(h, content); title != "" {
			return title
		}
	}
	return ""
}

// plainText returns the text of a node as a reader sees it, on a single line.
//
// It writes the text as the Goldmark renderer does, without the tags, then
// decodes the result: escapes and entities thus mean the same in both. Raw HTML
// tags are left out, and images are replaced with their description.
func plainText(node ast.Node, source []byte) string {
	var buf bytes.Buffer
	w := bufio.NewWriter(&buf)
	_ = ast.Walk(node, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch n := n.(type) {
		case *ast.Text:
			writeText(w, n.Segment.Value(source), n.IsRaw())
			if n.SoftLineBreak() || n.HardLineBreak() {
				_ = w.WriteByte(' ')
			}
		case *ast.String:
			if n.IsCode() {
				// The value is already HTML, such as the entity of a curly quote.
				_, _ = w.Write(n.Value)
			} else {
				writeText(w, n.Value, n.IsRaw())
			}
		case *ast.AutoLink:
			writeText(w, n.Label(source), true)
		}
		return ast.WalkContinue, nil
	})
	_ = w.Flush()

	return strings.Join(strings.Fields(html.UnescapeString(buf.String())), " ")
}

// writeText writes text as HTML. Backslash escapes and entities have no special
// meaning in raw text, such as the content of a code span.
func writeText(w *bufio.Writer, value []byte, raw bool) {
	if raw {
		goldmarkhtml.DefaultWriter.RawWrite(w, value)
	} else {
		goldmarkhtml.DefaultWriter.Write(w, value)
	}
}
