package converter

import (
	"unicode"
	"unicode/utf8"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

const (
	enDash = "&ndash;"
	emDash = "&mdash;"

	// spacedHyphenPriority runs the parser before the Goldmark typographer (9999).
	spacedHyphenPriority = 9998
	fractionPriority     = 999

	// fractionLen is the length of every key of fractionEntities.
	fractionLen = len("1/2")
)

var fractionEntities = map[string]string{
	"1/2": "&frac12;",
	"1/4": "&frac14;",
	"3/4": "&frac34;",
}

// typographyExtensions returns the Goldmark extensions implementing the
// typography options.
func typographyExtensions(opts Options) []goldmark.Extender {
	var extensions []goldmark.Extender
	if opts.SmartPunctuation {
		if opts.LaTeXDashes {
			extensions = append(extensions, extension.Typographer)
		} else {
			extensions = append(extensions,
				extension.NewTypographer(extension.WithTypographicSubstitutions(
					map[extension.TypographicPunctuation]string{extension.EnDash: emDash},
				)),
				spacedHyphens{},
			)
		}
	}
	if opts.Fractions {
		extensions = append(extensions, fractions{})
	}
	return extensions
}

// newEntity returns a node rendering an HTML entity as is.
func newEntity(entity string) ast.Node {
	node := ast.NewString([]byte(entity))
	node.SetCode(true)
	return node
}

// spacedHyphens is a Goldmark extension replacing a hyphen between spaces with
// an en-dash.
type spacedHyphens struct{}

// Extend implements goldmark.Extender.
func (s spacedHyphens) Extend(m goldmark.Markdown) {
	m.Parser().AddOptions(parser.WithInlineParsers(util.Prioritized(s, spacedHyphenPriority)))
}

// Trigger implements parser.InlineParser.
func (spacedHyphens) Trigger() []byte {
	return []byte{'-'}
}

// Parse implements parser.InlineParser.
func (spacedHyphens) Parse(_ ast.Node, block text.Reader, _ parser.Context) ast.Node {
	line, _ := block.PeekLine()
	before := block.PrecendingCharacter()
	if (before != ' ' && before != '\t') || len(line) < 2 || !util.IsSpace(line[1]) {
		return nil
	}
	block.Advance(1)
	return newEntity(enDash)
}

// fractions is a Goldmark extension replacing 1/2, 1/4 and 3/4 with the
// matching character.
//
// It works on the parsed document because Goldmark only calls inline parsers on
// punctuation and spaces, never on digits.
type fractions struct{}

// Extend implements goldmark.Extender.
func (f fractions) Extend(m goldmark.Markdown) {
	m.Parser().AddOptions(parser.WithASTTransformers(util.Prioritized(f, fractionPriority)))
}

// Transform implements parser.ASTTransformer.
func (fractions) Transform(doc *ast.Document, reader text.Reader, _ parser.Context) {
	// Collect the nodes first: replacing them changes the tree being walked.
	var nodes []*ast.Text
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		// Raw text is the content of a code span.
		if t, ok := n.(*ast.Text); ok && entering && !t.IsRaw() {
			nodes = append(nodes, t)
		}
		return ast.WalkContinue, nil
	})

	for _, t := range nodes {
		replaceFractions(t, reader.Source())
	}
}

// replaceFractions moves the fractions of t, and the text before each of them,
// to new nodes inserted before t. As t keeps the end of the text, its line break
// remains valid.
func replaceFractions(t *ast.Text, source []byte) {
	parent := t.Parent()
	for i := t.Segment.Start; i+fractionLen <= t.Segment.Stop; {
		entity, ok := fractionAt(source, i)
		if !ok {
			i++
			continue
		}
		if i > t.Segment.Start {
			parent.InsertBefore(parent, t, ast.NewTextSegment(t.Segment.WithStop(i)))
		}
		parent.InsertBefore(parent, t, newEntity(entity))
		i += fractionLen
		t.Segment = text.NewSegment(i, t.Segment.Stop)
	}
}

// fractionAt returns the entity for the fraction at source[i:]. It ignores
// fractions belonging to something longer, such as a date, a path or a decimal
// number.
func fractionAt(source []byte, i int) (string, bool) {
	end := i + fractionLen
	entity, ok := fractionEntities[string(source[i:end])]
	if !ok {
		return "", false
	}

	before, _ := utf8.DecodeLastRune(source[:i])
	after, size := utf8.DecodeRune(source[end:])
	if before == '.' || isWordOrSlash(before) || isWordOrSlash(after) {
		return "", false
	}
	if after == '.' {
		// A period ends a sentence, unless a digit follows.
		next, _ := utf8.DecodeRune(source[end+size:])
		return entity, !unicode.IsDigit(next)
	}
	return entity, true
}

func isWordOrSlash(r rune) bool {
	return r == '/' || unicode.IsLetter(r) || unicode.IsDigit(r)
}
