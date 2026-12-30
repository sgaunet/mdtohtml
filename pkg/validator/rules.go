package validator

import (
	"bytes"
	"errors"
	"fmt"
	"html"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/yuin/goldmark/ast"
	extast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/util"
)

var (
	// htmlIDPattern matches the attributes that make an HTML tag a link target.
	htmlIDPattern = regexp.MustCompile("(?i)\\s(?:id|name)\\s*=\\s*(?:\"([^\"]*)\"|'([^']*)'|([^\\s\"'=<>`]+))")

	fencePattern = regexp.MustCompile("`{3,}|~{3,}")

	// referencePattern matches [text][label] and [text][], but not [text] alone,
	// which is more often plain text than a link without its definition.
	referencePattern = regexp.MustCompile(`\[([^\[\]]+)\]\[([^\[\]]*)\]`)
	footnotePattern  = regexp.MustCompile(`\[\^([^\[\]\s]+)\]`)

	// delimiterRowPattern matches the second line of a table.
	delimiterRowPattern = regexp.MustCompile(`^\|?\s*:?-+:?\s*(?:\|\s*:?-+:?\s*)*\|?$`)

	// titlePattern matches a heading of level 1 without a space. It requires a
	// letter, as #1 is more likely to be the number of an issue.
	titlePattern      = regexp.MustCompile(`^(#)\p{L}`)
	subheadingPattern = regexp.MustCompile(`^(#{2,6})[^#\s]`)
)

// collectIDs registers the link targets defined by a node.
func (d *document) collectIDs(node ast.Node) {
	switch n := node.(type) {
	case *ast.Heading:
		if id, ok := n.AttributeString("id"); ok {
			if value, ok := id.([]byte); ok {
				d.ids[string(value)] = true
			}
		}
	case *ast.HTMLBlock:
		tags := n.Lines().Value(d.source)
		if n.HasClosure() {
			tags = append(tags, n.ClosureLine.Value(d.source)...)
		}
		d.collectHTMLIDs(tags)
	case *ast.RawHTML:
		d.collectHTMLIDs(n.Segments.Value(d.source))
	}
}

func (d *document) collectHTMLIDs(tags []byte) {
	for _, match := range htmlIDPattern.FindAllSubmatch(tags, -1) {
		// Only one of the groups, one for each kind of quotes, is not empty.
		id := bytes.Join(match[1:], nil)
		d.ids[html.UnescapeString(string(id))] = true
	}
}

// check applies the rules to a node, without its children.
func (d *document) check(node ast.Node) {
	switch n := node.(type) {
	case *ast.FencedCodeBlock:
		d.checkFence(n)
	case *ast.Paragraph, *ast.TextBlock:
		d.checkHeadingSpace(n)
		d.checkDelimiterRow(n)
	case *extast.TableHeader:
		d.checkTableHeader(n)
	case *extast.TableRow:
		d.checkTableRow(n)
	case *ast.Link:
		d.checkLink(n)
	case *ast.Image:
		d.checkImage(n)
	}
	d.checkReferences(node)
}

// checkFence searches the closing fence of a code block in the line after its
// content, as the parser does not tell if there is one.
func (d *document) checkFence(n *ast.FencedCodeBlock) {
	lineStart := bytes.LastIndexByte(d.source[:n.Pos()], '\n') + 1
	fence := fencePattern.FindIndex(d.source[lineStart:])
	if fence == nil {
		return
	}
	start, stop := lineStart+fence[0], lineStart+fence[1]

	end := stop + len(d.lineAt(stop))
	if lines := n.Lines(); lines.Len() > 0 {
		end = lines.At(lines.Len() - 1).Stop
	}
	// The block can be inside a quote or a list.
	closing := bytes.TrimLeft(d.lineAt(end), " \t>")
	rest := bytes.TrimLeft(closing, string(d.source[start]))
	if len(closing)-len(rest) >= stop-start && util.IsBlank(rest) {
		return
	}
	d.report(start, RuleUnclosedFence, "code fence is not closed")
}

// lineAt returns the source from an offset to the end of the line, included.
func (d *document) lineAt(offset int) []byte {
	line := d.source[offset:]
	if i := bytes.IndexByte(line, '\n'); i >= 0 {
		line = line[:i+1]
	}
	return line
}

// textLine is a line of a block, without the spaces around it.
type textLine struct {
	offset int
	value  []byte
}

func (d *document) linesOf(node ast.Node) []textLine {
	segments := node.Lines()
	lines := make([]textLine, 0, segments.Len())
	for i := range segments.Len() {
		segment := segments.At(i)
		segment = segment.TrimLeftSpace(d.source)
		lines = append(lines, textLine{
			offset: segment.Start,
			value:  bytes.TrimSpace(d.source[segment.Start:segment.Stop]),
		})
	}
	return lines
}

func (d *document) checkHeadingSpace(node ast.Node) {
	for i, line := range d.linesOf(node) {
		match := subheadingPattern.FindSubmatch(line.value)
		// After the first line, a word such as #tag is only the next word of the text.
		if match == nil && i == 0 {
			match = titlePattern.FindSubmatch(line.value)
		}
		if match != nil {
			d.report(line.offset, RuleHeadingSpace,
				fmt.Sprintf("no space after %q: the heading is rendered as text", match[1]))
		}
	}
}

// checkDelimiterRow searches a table in a paragraph. There is one if the parser
// rejected it, because its delimiter row has fewer cells than its header.
func (d *document) checkDelimiterRow(node ast.Node) {
	lines := d.linesOf(node)
	for i := 1; i < len(lines); i++ {
		line := lines[i]
		if !bytes.ContainsRune(line.value, '|') || !delimiterRowPattern.Match(line.value) {
			continue
		}
		header, cells := countCells(lines[i-1].value), countCells(line.value)
		if cells < header {
			d.report(line.offset, RuleTableColumns, fmt.Sprintf(
				"delimiter row has %s but the header has %d: the table is rendered as text",
				plural(cells, "cell"), header))
			return
		}
	}
}

// checkTableHeader checks that the header has a cell for each column. The parser
// adds the missing ones, but GitHub does not render such a table.
func (d *document) checkTableHeader(n *extast.TableHeader) {
	table, ok := n.Parent().(*extast.Table)
	if !ok {
		return
	}
	// The alignments are those of the delimiter row.
	line, columns := d.lineAt(n.Pos()), len(table.Alignments)
	if cells := countCells(line); cells != columns {
		d.report(n.Pos()+util.TrimLeftSpaceLength(line), RuleTableColumns, fmt.Sprintf(
			"header has %s but the table has %s", plural(cells, "cell"), plural(columns, "column")))
	}
}

// checkTableRow checks that the content of a row is rendered, and that it is
// really one. A row can leave out its last cells: they are rendered empty.
func (d *document) checkTableRow(n *extast.TableRow) {
	line, columns := d.lineAt(n.Pos()), len(n.Alignments)
	offset := n.Pos() + util.TrimLeftSpaceLength(line)

	switch cells := countCells(line); {
	case cells > columns:
		d.report(offset, RuleTableColumns, fmt.Sprintf(
			"row has %s but the table has %s: the extra cells are not rendered",
			plural(cells, "cell"), plural(columns, "column")))
	case cells < columns && !bytes.ContainsRune(line, '|'):
		d.report(offset, RuleTableColumns,
			"text is rendered as a table row: add a blank line after the table")
	}
}

// countCells returns the number of cells of a table row, as GitHub counts them:
// a pipe ends a cell even in code, unless it is escaped. The parser differs for
// an empty last cell without a space, as in "| a ||": it leaves it out.
func countCells(row []byte) int {
	row = bytes.TrimPrefix(bytes.TrimSpace(row), []byte{'|'})
	if len(row) == 0 {
		return 0
	}
	cells := 1
	// The last character is in the last cell, or is the pipe that ends it.
	for i, c := range row[:len(row)-1] {
		if c == '|' && (i == 0 || row[i-1] != '\\') {
			cells++
		}
	}
	return cells
}

func plural(count int, noun string) string {
	if count == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", count, noun)
}

func (d *document) checkLink(n *ast.Link) {
	destination := renderedURL(n.Destination)
	if destination == "" {
		d.report(n.Pos(), RuleEmptyLink, "link has no destination")
		return
	}

	anchor, ok := strings.CutPrefix(destination, "#")
	if !ok {
		return
	}
	if id, err := url.PathUnescape(anchor); err == nil {
		anchor = id
	}
	if !d.ids[anchor] && !isBuiltinAnchor(anchor) {
		d.report(n.Pos(), RuleBrokenAnchor,
			fmt.Sprintf("no heading or HTML id for the anchor %q", "#"+anchor))
	}
}

// isBuiltinAnchor tells if an anchor exists without being in the source: the top
// of the page, or the generated IDs of the footnotes.
func isBuiltinAnchor(anchor string) bool {
	return anchor == "" || strings.EqualFold(anchor, "top") ||
		strings.HasPrefix(anchor, "fn:") || strings.HasPrefix(anchor, "fnref")
}

func (d *document) checkImage(n *ast.Image) {
	destination := renderedURL(n.Destination)
	if destination == "" {
		d.report(n.Pos(), RuleEmptyLink, "image has no source")
		return
	}
	if d.dir == "" {
		return
	}

	u, err := url.Parse(destination)
	if err != nil || u.Scheme != "" || u.Host != "" || u.Path == "" || u.Path[0] == '/' {
		return
	}
	_, err = os.Stat(filepath.Join(d.dir, filepath.FromSlash(u.Path)))
	if errors.Is(err, fs.ErrNotExist) {
		d.report(n.Pos(), RuleMissingImage, fmt.Sprintf("image file %q not found", u.Path))
	}
}

// renderedURL returns a destination as it is in the HTML, with its backslash
// escapes and its entities resolved.
func renderedURL(destination []byte) string {
	return string(util.URLEscape(bytes.TrimSpace(destination), true))
}

// checkReferences searches the references that the parser left as text, because
// they have no definition.
func (d *document) checkReferences(node ast.Node) {
	child := node.FirstChild()
	if node.Type() != ast.TypeBlock || child == nil || child.Type() != ast.TypeInline {
		return // not a block of text
	}
	lines := node.Lines()
	if lines.Len() == 0 {
		return
	}
	start := lines.At(0).Start
	plain := d.plainText(node, start, lines.At(lines.Len()-1).Stop)

	for _, match := range footnotePattern.FindAllSubmatchIndex(plain, -1) {
		d.report(start+match[0], RuleUndefinedFootnote,
			fmt.Sprintf("no definition for the footnote %q", plain[match[2]:match[3]]))
	}
	for _, match := range referencePattern.FindAllSubmatchIndex(plain, -1) {
		d.checkReference(plain, start, match)
	}
}

// checkReference reports a match of referencePattern in the plain text of a
// block, unless it is something else than a reference. The block starts at the
// given offset of the source.
func (d *document) checkReference(plain []byte, start int, match []int) {
	opening, content, label := match[0], match[2:4], match[4:6]
	if plain[content[0]] == '^' || plain[label[0]] == '^' {
		return // a footnote
	}
	if before, _ := utf8.DecodeLastRune(plain[:opening]); isOperand(before) {
		return // an index expression, such as a[i][j]
	}
	// The source has the punctuation and the code that are not in the plain text.
	name := d.source[start+label[0] : start+label[1]]
	if util.IsBlank(name) {
		name = d.source[start+content[0] : start+content[1]]
	}
	if opening > 0 && plain[opening-1] == '!' {
		opening-- // an image
	}
	d.report(start+opening, RuleUndefinedReference,
		fmt.Sprintf("no definition for the reference %q", bytes.Join(bytes.Fields(name), []byte{' '})))
}

// isOperand tells if a character can end the operand of an index expression.
func isOperand(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune("_)]", r)
}

// plainText returns a part of the source where everything but the plain text of
// the block is replaced with spaces: links, code, HTML tags, and escapes. The
// offsets are those of the source.
func (d *document) plainText(block ast.Node, start, stop int) []byte {
	plain := bytes.Repeat([]byte{' '}, stop-start)
	_ = ast.Walk(block, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		if n.Kind() == ast.KindCodeSpan {
			return ast.WalkSkipChildren, nil
		}
		if t, ok := n.(*ast.Text); ok {
			copyUnescaped(plain[t.Segment.Start-start:], d.source[t.Segment.Start:t.Segment.Stop])
		}
		return ast.WalkContinue, nil
	})
	return plain
}

// copyUnescaped copies src to dst, except for the backslash escapes.
func copyUnescaped(dst, src []byte) {
	for i := 0; i < len(src); i++ {
		if src[i] == '\\' && i+1 < len(src) && util.IsPunct(src[i+1]) {
			i++
			continue
		}
		dst[i] = src[i]
	}
}
