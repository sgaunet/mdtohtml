package validator_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sgaunet/mdtohtml/pkg/converter"
	"github.com/sgaunet/mdtohtml/pkg/validator"
)

func newLinter(opts converter.Options) *validator.Linter {
	return validator.NewLinter(converter.NewGoldmarkConverter(opts).Parser())
}

// lintTest describes a document and the problems it has. The messages are only
// compared when they are set.
type lintTest struct {
	name  string
	input string
	want  []validator.Problem
}

// at returns a problem to be found at the given position.
func at(line, column int, rule string) validator.Problem {
	return validator.Problem{Line: line, Column: column, Rule: rule}
}

func checkProblems(t *testing.T, got, want []validator.Problem) {
	t.Helper()
	if !slices.EqualFunc(got, want, func(g, w validator.Problem) bool {
		if g.Message == "" {
			return false
		}
		if w.Message == "" {
			w.Message = g.Message
		}
		return g == w
	}) {
		t.Errorf("problems = %+v, want %+v", got, want)
	}
}

// runLintTests runs the tests with and without the typography, which changes the
// parsed document but not its problems.
func runLintTests(t *testing.T, dir string, tests []lintTest) {
	t.Helper()
	for _, options := range []struct {
		name string
		opts converter.Options
	}{
		{"typography", converter.DefaultOptions()},
		{"plain", converter.Options{}},
	} {
		linter := newLinter(options.opts)
		for _, tt := range tests {
			t.Run(options.name+"/"+tt.name, func(t *testing.T) {
				checkProblems(t, linter.Lint([]byte(tt.input), dir), tt.want)
			})
		}
	}
}

func TestLinter_UnclosedFence(t *testing.T) {
	unclosed := func(line, column int) []validator.Problem {
		return []validator.Problem{{
			Line: line, Column: column, Rule: validator.RuleUnclosedFence, Message: "code fence is not closed",
		}}
	}
	runLintTests(t, "", []lintTest{
		{name: "closed", input: "```go\ncode\n```\n\ntext\n"},
		{name: "closed without final newline", input: "```\ncode\n```"},
		{name: "closed by a longer fence", input: "```\ncode\n`````  \n"},
		{name: "closed, empty", input: "~~~\n~~~\n"},
		{name: "closed, blank lines", input: "```\n\ncode\n\n\n```\n"},
		{name: "closed, CRLF", input: "```\r\ncode\r\n```\r\n"},
		{name: "closed in a quote", input: "> ```\n> code\n> ```\n"},
		{name: "closed in a list", input: "- item\n\n  ```\n  code\n  ```\n- other\n"},
		{name: "closed after a tab", input: "-\t```\n\tcode\n\t```\n"},
		{name: "closed in a nested quote", input: "> - > ~~~\n>   > code\n>   > ~~~\n"},
		{name: "indented code", input: "    ```\n    code\n"},

		{name: "unclosed", input: "text\n\n```go\ncode\n\n# Not a heading\n", want: unclosed(3, 1)},
		{name: "unclosed, no content", input: "```", want: unclosed(1, 1)},
		{name: "unclosed, only a newline", input: "```\n", want: unclosed(1, 1)},
		{name: "shorter closing fence", input: "````\ncode\n```\n", want: unclosed(1, 1)},
		{name: "other closing fence", input: "```\ncode\n~~~\n", want: unclosed(1, 1)},
		{name: "text after the closing fence", input: "```\ncode\n``` end\n", want: unclosed(1, 1)},
		{name: "unclosed in a quote", input: "> ```\n> code\n\ntext\n", want: unclosed(1, 3)},
		{name: "unclosed in a list", input: "- item\n  ```\n  code\n\ntext\n", want: unclosed(2, 3)},
		{name: "unclosed after a tab", input: "-\t```\n\tcode\n", want: unclosed(1, 3)},
		{name: "second fence unclosed", input: "```\na\n```\n\n```\nb\n", want: unclosed(5, 1)},
	})
}

func TestLinter_UndefinedReference(t *testing.T) {
	const rule = validator.RuleUndefinedReference
	runLintTests(t, "", []lintTest{
		{name: "defined", input: "[text][ref] and [ref][] and [ref]\n\n[ref]: https://example.com\n"},
		{name: "defined, other case", input: "[text][REF]\n\n[ref]: https://example.com\n"},
		{name: "defined image", input: "![alt][ref]\n\n[ref]: https://example.com/a.png\n"},
		{name: "shortcut", input: "an [optional] word, and a [ ] box\n"},
		{name: "code span", input: "`[text][ref]`\n"},
		{name: "code block", input: "```\n[text][ref]\n```\n"},
		{name: "escaped", input: "\\[text][ref] and \\[text\\]\\[ref\\]\n"},
		{name: "raw HTML", input: "<b title=\"[text][ref]\">bold</b>\n"},
		{name: "index expression", input: "a[i][j], f()[0][1] and m[i][j][k][l]\n"},
		{name: "text before a link", input: "[text] [link](https://example.com)\n"},
		{name: "link in a link", input: "[a [b](https://example.com) c][ref]\n\n[ref]: https://example.com\n"},

		{
			name:  "full",
			input: "# Title\n\nSee [the text][the  ref].\n",
			want:  []validator.Problem{{Line: 3, Column: 5, Rule: rule, Message: `no definition for the reference "the ref"`}},
		},
		{
			name:  "collapsed",
			input: "[text][]\n",
			want:  []validator.Problem{{Line: 1, Column: 1, Rule: rule, Message: `no definition for the reference "text"`}},
		},
		{
			name:  "code as label",
			input: "[text][`code`]\n",
			want:  []validator.Problem{{Line: 1, Column: 1, Rule: rule, Message: "no definition for the reference \"`code`\""}},
		},
		{name: "image", input: "An ![alt][ref]\n", want: []validator.Problem{at(1, 4, rule)}},
		{name: "image in a link", input: "[![alt][ref]](https://example.com)\n", want: []validator.Problem{at(1, 2, rule)}},
		{name: "formatted text", input: "[**bold** `code`][ref]\n", want: []validator.Problem{at(1, 1, rule)}},
		{name: "punctuation", input: "[it's -- \"1/2\"][ref]\n", want: []validator.Problem{at(1, 1, rule)}},
		{name: "two lines in a quote", input: "> one [two\n> three][ref]\n", want: []validator.Problem{at(1, 7, rule)}},
		{name: "heading", input: "Title [a][b]\n===\n", want: []validator.Problem{at(1, 7, rule)}},
		{name: "table", input: "| a | b |\n|---|---|\n| 1 | [x][y] |\n", want: []validator.Problem{at(3, 7, rule)}},
		{name: "list", input: "- one\n- [a][b]\n", want: []validator.Problem{at(2, 3, rule)}},
		{name: "after wide characters", input: "é世🌍 [x][y]\n", want: []validator.Problem{at(1, 5, rule)}},
		{name: "several", input: "[a][b] [c][d]\n[e][f]\n", want: []validator.Problem{at(1, 1, rule), at(1, 8, rule), at(2, 1, rule)}},
	})
}

func TestLinter_UndefinedFootnote(t *testing.T) {
	const rule = validator.RuleUndefinedFootnote
	runLintTests(t, "", []lintTest{
		{name: "defined", input: "Text[^1] and[^note].\n\n[^1]: One.\n[^note]: Two.\n"},
		{name: "code span", input: "`[^a-z]`\n"},
		{name: "escaped", input: "\\[^1]\n"},
		{
			name:  "undefined",
			input: "Text[^1] and[^2].\n\n[^1]: One.\n",
			want:  []validator.Problem{{Line: 1, Column: 13, Rule: rule, Message: `no definition for the footnote "2"`}},
		},
		{name: "no footnote at all", input: "Text[^1].\n", want: []validator.Problem{at(1, 5, rule)}},
		{name: "after a reference", input: "[text][^1]\n", want: []validator.Problem{at(1, 7, rule)}},
	})
}

func TestLinter_BrokenAnchor(t *testing.T) {
	const rule = validator.RuleBrokenAnchor
	runLintTests(t, "", []lintTest{
		{name: "heading", input: "[a](#my-title)\n\n# My *Title*\n"},
		{name: "duplicate headings", input: "[a](#title) [b](#title-1)\n\n# Title\n\n# Title\n"},
		{name: "heading in a quote", input: "[a](#title)\n\n> Title\n> ---\n"},
		{name: "inline HTML", input: "[a](#here) [b](#there)\n\n<a name=\"here\"></a>text <span class=x id=there>\n"},
		{name: "HTML block", input: "[a](#x) [b](#y)\n\n<div\n  ID = 'x'>\n<p id=\"y\"></p>\n</div>\n"},
		{name: "encoded", input: "[a](#caf%C3%A9) [b](#café) [c](#a&amp;b)\n\n<a id=\"café\"></a><a id=\"a&amp;b\"></a>\n"},
		{name: "top of the page", input: "[a](#) [b](#top)\n"},
		{name: "footnote", input: "Text[^1] [a](#fn:1) [b](#fnref:1)\n\n[^1]: Note.\n"},
		{name: "other document", input: "[a](other.html#section) [b](https://example.com/#section)\n"},
		{
			name:  "unknown",
			input: "# Title\n\nSee [a](#titel).\n",
			want:  []validator.Problem{{Line: 3, Column: 5, Rule: rule, Message: `no heading or HTML id for the anchor "#titel"`}},
		},
		{name: "other case", input: "# Title\n\n[a](#Title)\n", want: []validator.Problem{at(3, 1, rule)}},
		{name: "by reference", input: "# Title\n\n[a][ref]\n\n[ref]: #nope\n", want: []validator.Problem{at(3, 1, rule)}},
		{name: "other HTML attribute", input: "[a](#x)\n\n<b data-id=\"x\">b</b>\n", want: []validator.Problem{at(1, 1, rule)}},
	})
}

func TestLinter_MissingImage(t *testing.T) {
	const rule = validator.RuleMissingImage
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "img"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"logo.png", "my logo.png"} {
		if err := os.WriteFile(filepath.Join(dir, "img", name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	runLintTests(t, dir, []lintTest{
		{name: "existing", input: "![a](img/logo.png) ![b](./img/logo.png \"title\") ![c](img/logo.png?v=1#x)\n"},
		{name: "with a space", input: "![a](img/my%20logo.png) ![b](<img/my logo.png>)\n"},
		{name: "remote", input: "![a](https://example.com/a.png) ![b](//example.com/a.png)\n"},
		{name: "data", input: "![a](data:image/png;base64,AAAA)\n"},
		{name: "absolute", input: "![a](/img/nope.png)\n"},
		{name: "link to a missing page", input: "[a](nope.html)\n"},
		{
			name:  "missing",
			input: "Text ![a](img/nope%201.png)\n",
			want:  []validator.Problem{{Line: 1, Column: 6, Rule: rule, Message: `image file "img/nope 1.png" not found`}},
		},
		{name: "in a link", input: "[![a](nope.png)](https://example.com)\n", want: []validator.Problem{at(1, 2, rule)}},
	})

	// Without a directory, there is nothing to resolve the paths against.
	runLintTests(t, "", []lintTest{{name: "no directory", input: "![a](nope.png)\n"}})
}

func TestLinter_EmptyLink(t *testing.T) {
	const rule = validator.RuleEmptyLink
	runLintTests(t, t.TempDir(), []lintTest{
		{name: "autolink", input: "<https://example.com> https://example.com\n"},
		{name: "link", input: "A [text]()\n", want: []validator.Problem{{Line: 1, Column: 3, Rule: rule, Message: "link has no destination"}}},
		{name: "image", input: "![alt](<>)\n", want: []validator.Problem{{Line: 1, Column: 1, Rule: rule, Message: "image has no source"}}},
	})
}

func TestLinter_TableColumns(t *testing.T) {
	const rule = validator.RuleTableColumns
	runLintTests(t, "", []lintTest{
		{name: "regular", input: "| a | b |\n|:--|--:|\n| 1 | 2 |\n| 3 |   |\n"},
		{name: "without outer pipes", input: "a | b\n--|--\n1 | 2\n"},
		{name: "one column", input: "| a |\n|---|\n| 1 |\n"},
		{name: "escaped pipe", input: "| a | b |\n|---|---|\n| 1 \\| 2 | `x \\| y` |\n"},
		{name: "in a quote", input: "> | a | b |\n> |---|---|\n> | 1 | 2 |\n"},
		{name: "last cells left out", input: "| a | b | c |\n|---|---|---|\n| 1 |\n1 | 2\n| 1 | 2 |\n"},
		{name: "heading and break", input: "Title\n---\n\ntext\n\n---\n"},
		{name: "pipes in the text", input: "a | b\nc | d | e\n"},
		{name: "empty last header cell", input: "| a ||\n|---|---|\n| 1 | 2 |\n"},
		{name: "empty last header cell, without outer pipes", input: "a ||\n--|--\n1 | 2\n"},
		{name: "empty header cell", input: "||\n|---|\n| 1 |\n"},
		{name: "empty header cells", input: "|||\n|---|---|\n| 1 ||\n"},
		{name: "escaped pipe at the end", input: "| a | b \\|\n|---|---|\n| 1 | 2 \\|\n"},
		{
			name:  "extra cells",
			input: "| a | b |\n|---|---|\n| 1 | 2 | 3 |\n",
			want: []validator.Problem{{
				Line: 3, Column: 1, Rule: rule, Message: "row has 3 cells but the table has 2 columns: the extra cells are not rendered",
			}},
		},
		{
			name:  "extra empty cell",
			input: "| a | b |\n|---|---|\n| 1 | 2 ||\n",
			want: []validator.Problem{{
				Line: 3, Column: 1, Rule: rule, Message: "row has 3 cells but the table has 2 columns: the extra cells are not rendered",
			}},
		},
		{name: "pipe in code", input: "| a | b |\n|---|---|\n| 1 | `x | y` |\n", want: []validator.Problem{at(3, 1, rule)}},
		{
			name:  "text after the table",
			input: "| a | b |\n|---|---|\n| 1 | 2 |\ntext\n",
			want: []validator.Problem{{
				Line: 4, Column: 1, Rule: rule, Message: "text is rendered as a table row: add a blank line after the table",
			}},
		},
		{name: "indented, in a quote", input: "> a | b\n> --|--\n>   1\n", want: []validator.Problem{at(3, 5, rule)}},
		{
			name:  "short delimiter row",
			input: "text\n\n| a | b |\n|---|\n| 1 | 2 |\n",
			want: []validator.Problem{{
				Line: 4, Column: 1, Rule: rule,
				Message: "delimiter row has 1 cell but the header has 2: the table is rendered as text",
			}},
		},
		{name: "short delimiter row in a list", input: "- a | b\n  --|\n", want: []validator.Problem{at(2, 3, rule)}},
		{
			name:  "long delimiter row",
			input: "| a | b |\n|---|---|---|\n| 1 | 2 | 3 |\n",
			want: []validator.Problem{{
				Line: 1, Column: 1, Rule: rule, Message: "header has 2 cells but the table has 3 columns",
			}},
		},
		{
			name:  "extra empty header cell",
			input: "| a | b ||\n|---|---|\n| 1 | 2 |\n",
			want: []validator.Problem{{
				Line: 1, Column: 1, Rule: rule, Message: "header has 3 cells but the table has 2 columns",
			}},
		},
		{
			name:  "header without cells",
			input: "|\n|---|\n| 1 |\n",
			want: []validator.Problem{{
				Line: 1, Column: 1, Rule: rule, Message: "header has 0 cells but the table has 1 column",
			}},
		},
	})
}

func TestLinter_HeadingSpace(t *testing.T) {
	const rule = validator.RuleHeadingSpace
	runLintTests(t, "", []lintTest{
		{name: "headings", input: "# One\n\n## Two\n\n###\n\n#\tTab\n"},
		{name: "issue number", input: "#60 is open\n"},
		{name: "tag in the text", input: "see\n#tag\n"},
		{name: "escaped", input: "\\#tag\n"},
		{name: "code", input: "```\n#include\n```\n\n`#tag`\n"},
		{name: "too many", input: "#######Seven\n"},
		{
			name:  "level 1",
			input: "#Title\n",
			want: []validator.Problem{{
				Line: 1, Column: 1, Rule: rule, Message: `no space after "#": the heading is rendered as text`,
			}},
		},
		{name: "level 2 after text", input: "text\n  ##1. Title\n", want: []validator.Problem{at(2, 3, rule)}},
		{name: "in a list", input: "- ###Title\n", want: []validator.Problem{at(1, 3, rule)}},
	})
}

func TestLinter_Lint(t *testing.T) {
	runLintTests(t, t.TempDir(), []lintTest{
		{name: "empty"},
		{name: "binary", input: "\x00\xff[\xfe][\xfd"},
		{name: "front matter", input: "---\ntitle: Title\ntags: [a, b]\n---\n\ntext\n"},
		{
			name:  "order of the text",
			input: "[a](#nope)\r\n\r\n![b](nope.png) [c][d]\r\n\r\n#Title[^1]\r\n\r\n```\r\ncode\r\n",
			want: []validator.Problem{
				at(1, 1, validator.RuleBrokenAnchor),
				at(3, 1, validator.RuleMissingImage),
				at(3, 16, validator.RuleUndefinedReference),
				at(5, 1, validator.RuleHeadingSpace),
				at(5, 7, validator.RuleUndefinedFootnote),
				at(7, 1, validator.RuleUnclosedFence),
			},
		},
	})

	t.Run("never nil", func(t *testing.T) {
		if got := newLinter(converter.DefaultOptions()).Lint(nil, ""); got == nil {
			t.Error("Lint() = nil, want an empty slice")
		}
	})
}

// FuzzLinter_Lint checks that no document makes the linter panic, and that the
// positions it returns are in the document.
func FuzzLinter_Lint(f *testing.F) {
	for _, seed := range []string{
		"", "```", "-\t```\n\tcode", "> ~~~\n>\t~~~", "| a |\n|-|-|\n", "a|b\n-|-\n|||\n|", "[a][b]\n[^1]: x\n[^1][^2]",
		"![]() [](#x) ![a](x%zz)", "#a\n##b", "1. >\t[a][\n   > b]", "<a id=x>\n\n[x](#x)", "\\[a][b]\\",
	} {
		f.Add(seed)
	}
	linter := newLinter(converter.DefaultOptions())

	f.Fuzz(func(t *testing.T, input string) {
		lines := strings.Split(input, "\n")
		for _, p := range linter.Lint([]byte(input), "") {
			if p.Line < 1 || p.Line > len(lines) || p.Column < 1 || p.Column > len([]rune(lines[p.Line-1]))+1 {
				t.Errorf("%+v is not in the document %q", p, input)
			}
		}
	})
}

func BenchmarkLinter_Lint(b *testing.B) {
	content := []byte(strings.Repeat("# Title\n\nSome [text][ref] and [link](#title).\n\n| a | b |\n|---|---|\n| 1 | 2 |\n\n", 100))
	linter := newLinter(converter.DefaultOptions())

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		linter.Lint(content, "")
	}
}
