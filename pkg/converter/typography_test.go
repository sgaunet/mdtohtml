package converter_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sgaunet/mdtohtml/pkg/converter"
)

func convert(t *testing.T, opts converter.Options, input string) string {
	t.Helper()
	output, err := converter.NewGoldmarkConverter(opts).Convert([]byte(input))
	if err != nil {
		t.Fatalf("Convert() error = %v", err)
	}
	return strings.TrimSuffix(string(output), "\n")
}

// TestTypography_AllCombinations checks that no typography option leaks into
// another one.
func TestTypography_AllCombinations(t *testing.T) {
	const input = `"q" 'q' it's a -- b --- c - d ... 1/2`

	const (
		plain       = `&quot;q&quot; 'q' it's a -- b --- c - d ...`
		latex       = `&ldquo;q&rdquo; &lsquo;q&rsquo; it&rsquo;s a &ndash; b &mdash; c - d &hellip;`
		latexDashes = `&ldquo;q&rdquo; &lsquo;q&rsquo; it&rsquo;s a &mdash; b &mdash; c &ndash; d &hellip;`
	)

	tests := []struct {
		smart, latex, fractions bool
		want                    string
	}{
		{false, false, false, plain + " 1/2"},
		{false, false, true, plain + " &frac12;"},
		{false, true, false, plain + " 1/2"},
		{false, true, true, plain + " &frac12;"},
		{true, false, false, latexDashes + " 1/2"},
		{true, false, true, latexDashes + " &frac12;"},
		{true, true, false, latex + " 1/2"},
		{true, true, true, latex + " &frac12;"},
	}

	for _, tt := range tests {
		name := fmt.Sprintf("smart=%t,latex=%t,fractions=%t", tt.smart, tt.latex, tt.fractions)
		t.Run(name, func(t *testing.T) {
			got := convert(t, converter.Options{
				SmartPunctuation: tt.smart,
				LaTeXDashes:      tt.latex,
				Fractions:        tt.fractions,
			}, input)
			if want := "<p>" + tt.want + "</p>"; got != want {
				t.Errorf("Convert()\n got: %s\nwant: %s", got, want)
			}
		})
	}
}

func TestTypography_Fractions(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"all fractions", "1/2, 1/4 and 3/4.", "<p>&frac12;, &frac14; and &frac34;.</p>"},
		{"parentheses", "(1/2)", "<p>(&frac12;)</p>"},
		{"mixed number", "1 1/2 cups", "<p>1 &frac12; cups</p>"},
		{"hyphenated", "a 1/2-inch pipe", "<p>a &frac12;-inch pipe</p>"},
		{"emphasis", "**1/2** _3/4_", "<p><strong>&frac12;</strong> <em>&frac34;</em></p>"},
		{"next to a multi-byte rune", "«1/2» €1/4", "<p>«&frac12;» €&frac14;</p>"},
		{"soft line break", "1/2\n1/4\nend", "<p>&frac12;\n&frac14;\nend</p>"},
		{"hard line break", "a 1/2  \nend", "<p>a &frac12;<br />\nend</p>"},
		{"heading keeps its ID", "# 1/2 cup", `<h1 id="12-cup">&frac12; cup</h1>`},
		{"link text", "[1/2](/1/2)", `<p><a href="/1/2">&frac12;</a></p>`},
		{"image alt text", "![1/2 cup](1/2.png)", `<p><img src="1/2.png" alt="&frac12; cup" /></p>`},

		{"other fraction", "1/3 2/4", "<p>1/3 2/4</p>"},
		{"date", "1/2/2026 and 2026/1/2", "<p>1/2/2026 and 2026/1/2</p>"},
		{"longer number", "11/2 1/25 3/40", "<p>11/2 1/25 3/40</p>"},
		{"decimals", "0.1/2 1/2.5", "<p>0.1/2 1/2.5</p>"},
		{"letters", "a1/2 é1/2 1/2x 1/2é", "<p>a1/2 é1/2 1/2x 1/2é</p>"},
		{"path", "docs/1/2 1/2/", "<p>docs/1/2 1/2/</p>"},
		{"escaped", `1\/2`, "<p>1/2</p>"},
		{"code span", "`1/2`", "<p><code>1/2</code></p>"},
		{"fenced code", "```\n1/2\n```", "<pre><code>1/2\n</code></pre>"},
		{"indented code", "    1/2", "<pre><code>1/2\n</code></pre>"},
		{
			"bare URL", "https://example.com/1/2",
			`<p><a href="https://example.com/1/2">https://example.com/1/2</a></p>`,
		},
		{
			"autolink", "<https://example.com/?q=1/2>",
			`<p><a href="https://example.com/?q=1/2">https://example.com/?q=1/2</a></p>`,
		},
		{"HTML attribute", `<b title="1/2">x</b>`, `<p><b title="1/2">x</b></p>`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := convert(t, converter.Options{Fractions: true}, tt.input); got != tt.want {
				t.Errorf("Convert(%q)\n got: %s\nwant: %s", tt.input, got, tt.want)
			}
		})
	}
}

func TestTypography_NonLaTeXDashes(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"spaced hyphen", "a - b", "<p>a &ndash; b</p>"},
		{"spaced hyphen before a line break", "a -\nb", "<p>a &ndash;\nb</p>"},
		{"compound word", "well-known", "<p>well-known</p>"},
		{"space on one side", "a -b c- d", "<p>a -b c- d</p>"},
		{"trailing hyphen", "a -", "<p>a -</p>"},
		{"escaped", `a \- b`, "<p>a - b</p>"},
		{"code span", "`a - b`", "<p><code>a - b</code></p>"},
		{"list marker", "- a - b", "<ul>\n<li>a &ndash; b</li>\n</ul>"},
		{"unspaced double hyphen", "a--b", "<p>a&mdash;b</p>"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := convert(t, converter.Options{SmartPunctuation: true}, tt.input); got != tt.want {
				t.Errorf("Convert(%q)\n got: %s\nwant: %s", tt.input, got, tt.want)
			}
		})
	}

	t.Run("hyphen alone in a table cell", func(t *testing.T) {
		got := convert(t, converter.Options{SmartPunctuation: true}, "| a |\n|---|\n| - |")
		if !strings.Contains(got, "<td>-</td>") {
			t.Errorf("the cell should keep its hyphen, got: %s", got)
		}
	})
}
