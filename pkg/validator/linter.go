package validator

import (
	"bytes"
	"cmp"
	"slices"
	"unicode/utf8"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
)

// Rules checked by [Linter].
const (
	// RuleUnclosedFence reports a code fence that is never closed.
	RuleUnclosedFence = "unclosed-fence"
	// RuleUndefinedReference reports a reference link or image without a definition.
	RuleUndefinedReference = "undefined-reference"
	// RuleUndefinedFootnote reports a footnote reference without a definition.
	RuleUndefinedFootnote = "undefined-footnote"
	// RuleBrokenAnchor reports a link to an anchor that is not in the document.
	RuleBrokenAnchor = "broken-anchor"
	// RuleMissingImage reports a relative image whose file does not exist.
	RuleMissingImage = "missing-image"
	// RuleEmptyLink reports a link or an image without a destination.
	RuleEmptyLink = "empty-link"
	// RuleTableColumns reports a table row with too many cells, a table header
	// that does not match its delimiter row, and text rendered as a table row.
	RuleTableColumns = "table-columns"
	// RuleHeadingSpace reports a heading without a space after the #.
	RuleHeadingSpace = "heading-space"
)

// Problem is a part of a document that is probably not rendered as intended.
type Problem struct {
	// Line and Column locate the problem. Both start at 1, and columns are
	// counted in characters.
	Line   int `json:"line"`
	Column int `json:"column"`

	// Rule is the name of the rule, such as [RuleUnclosedFence].
	Rule string `json:"rule"`

	// Message describes the problem.
	Message string `json:"message"`
}

// Linter finds the problems of markdown documents. Any text is valid Markdown,
// so these are not syntax errors: the document can be converted, but the result
// is probably not the intended one.
type Linter struct {
	parser parser.Parser
}

// NewLinter creates a linter using the given parser. It should be the parser that
// renders the documents (see [converter.GoldmarkConverter.Parser]), as the links
// to an anchor are checked against the heading IDs it generates.
func NewLinter(p parser.Parser) *Linter {
	return &Linter{parser: p}
}

// Lint returns the problems of a document in the order of the text, or an empty
// slice. The relative images are searched in dir, the directory of the document,
// and are not checked if it is empty.
func (l *Linter) Lint(content []byte, dir string) []Problem {
	d := &document{source: content, dir: dir, ids: map[string]bool{}}
	root := l.parser.Parse(text.NewReader(content))

	// A link can precede its target: all the IDs have to be known first.
	for _, visit := range []func(ast.Node){d.collectIDs, d.check} {
		_ = ast.Walk(root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
			if entering {
				visit(n)
			}
			return ast.WalkContinue, nil
		})
	}
	return d.problems()
}

// document is a document being checked.
type document struct {
	source   []byte
	dir      string
	ids      map[string]bool
	findings []finding
}

// finding is a problem located by its offset in the source.
type finding struct {
	offset  int
	rule    string
	message string
}

func (d *document) report(offset int, rule, message string) {
	d.findings = append(d.findings, finding{offset: offset, rule: rule, message: message})
}

// problems returns the findings in the order of the text.
func (d *document) problems() []Problem {
	slices.SortStableFunc(d.findings, func(a, b finding) int {
		return cmp.Compare(a.offset, b.offset)
	})

	problems := make([]Problem, 0, len(d.findings))
	line, lineStart := 1, 0
	for _, f := range d.findings {
		skipped := d.source[lineStart:f.offset]
		line += bytes.Count(skipped, []byte{'\n'})
		lineStart += bytes.LastIndexByte(skipped, '\n') + 1
		problems = append(problems, Problem{
			Line:    line,
			Column:  utf8.RuneCount(d.source[lineStart:f.offset]) + 1,
			Rule:    f.rule,
			Message: f.message,
		})
	}
	return problems
}
