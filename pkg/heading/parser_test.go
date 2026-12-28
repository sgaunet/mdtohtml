package heading_test

import (
	"testing"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"

	"github.com/sgaunet/mdtohtml/pkg/heading"
)

// TestMarkdownTitleExtractor_ExtractTitle tests title extraction functionality
func TestMarkdownTitleExtractor_ExtractTitle(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "prefix header",
			input:    "# My Title\n\nContent here.",
			expected: "My Title",
		},
		{
			name:     "prefix header with extra spaces",
			input:    "#  Title with Spaces  \n\nContent.",
			expected: "Title with Spaces",
		},
		{
			name:     "prefix header with tab",
			input:    "#\tTabbed Title\n\nContent.",
			expected: "Tabbed Title",
		},
		{
			name:     "underlined header with equals",
			input:    "Underlined Title\n================\n\nContent here.",
			expected: "Underlined Title",
		},
		{
			name:     "underlined header with trailing spaces",
			input:    "Title With Spaces   \n====     \n\nContent.",
			expected: "Title With Spaces",
		},
		{
			name:     "no title - regular text",
			input:    "This is just regular text.\n\nMore content.",
			expected: "",
		},
		{
			name:     "no title - level 2 header",
			input:    "## Level 2 Header\n\nContent here.",
			expected: "",
		},
		{
			name:     "no title - underlined with dashes",
			input:    "Not a Title\n-----------\n\nContent here.",
			expected: "",
		},
		{
			name:     "empty input",
			input:    "",
			expected: "",
		},
		{
			name:     "only whitespace",
			input:    "   \n\n  \n",
			expected: "",
		},
		{
			name:     "title after blank lines",
			input:    "\n\n# Title After Blanks\n\nContent.",
			expected: "Title After Blanks",
		},
		{
			name:     "underlined title after blank lines",
			input:    "\n\nTitle After Blanks\n==================\n\nContent.",
			expected: "Title After Blanks",
		},
		{
			name:     "invalid prefix header - no space",
			input:    "#NoSpaceTitle\n\nContent.",
			expected: "",
		},
		{
			name:     "short underline",
			input:    "Title\n==\nMore content on the next line",
			expected: "Title",
		},
		{
			name:     "carriage return line endings",
			input:    "# Title\r\n\r\nContent with CRLF.",
			expected: "Title",
		},
		{
			name:     "mixed line endings",
			input:    "Underlined Title\r\n================\r\n\nContent.",
			expected: "Underlined Title",
		},
	}

	extractor := heading.NewMarkdownTitleExtractor()

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := extractor.ExtractTitle([]byte(tt.input))
			if result != tt.expected {
				t.Errorf("ExtractTitle() = %q, want %q", result, tt.expected)
			}
		})
	}
}

// TestMarkdownTitleExtractor_ExtractTitle_EdgeCases tests edge cases and boundary conditions
func TestMarkdownTitleExtractor_ExtractTitle_EdgeCases(t *testing.T) {
	extractor := heading.NewMarkdownTitleExtractor()

	t.Run("very long title", func(t *testing.T) {
		longTitle := "This is a very long title that exceeds normal length expectations and contains many words to test handling of lengthy content"
		input := "# " + longTitle + "\n\nContent."
		result := extractor.ExtractTitle([]byte(input))
		if result != longTitle {
			t.Errorf("ExtractTitle() = %q, want %q", result, longTitle)
		}
	})

	t.Run("title with special characters", func(t *testing.T) {
		title := "Title with Special Characters: @#$%^&*()_+-={}[]|:\";<>?,./~`"
		input := "# " + title + "\n\nContent."
		result := extractor.ExtractTitle([]byte(title))
		if result != "" { // Should not extract from plain text
			t.Errorf("ExtractTitle() should not extract from plain text, got %q", result)
		}
		
		// Test with proper markdown
		result = extractor.ExtractTitle([]byte(input))
		if result != title {
			t.Errorf("ExtractTitle() = %q, want %q", result, title)
		}
	})

	t.Run("unicode characters", func(t *testing.T) {
		title := "Unicode Title: 你好世界 🌍 العالم мир"
		input := "# " + title + "\n\nContent."
		result := extractor.ExtractTitle([]byte(input))
		if result != title {
			t.Errorf("ExtractTitle() = %q, want %q", result, title)
		}
	})

	t.Run("single character title", func(t *testing.T) {
		input := "# A\n\nContent."
		result := extractor.ExtractTitle([]byte(input))
		if result != "A" {
			t.Errorf("ExtractTitle() = %q, want %q", result, "A")
		}
	})
}

// TestMarkdownTitleExtractor_RenderedHeading checks that the title is the text
// of the heading as Goldmark renders it.
func TestMarkdownTitleExtractor_RenderedHeading(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		// Heading syntax
		{"closing sequence", "# Real Title #\n", "Real Title"},
		{"long closing sequence", "# Real Title ####  \n", "Real Title"},
		{"hash that closes nothing", "# About C#\n", "About C#"},
		{"one equal sign", "Title\n=\n\nContent.", "Title"},
		{"indented underline", "Title\n   ===\n", "Title"},
		{"underline indented too much", "Title\n    ===\n", ""},
		{"underline with other text", "Title\n=== x\n", ""},
		{"underlined heading on several lines", "Line one\nLine two\n===\n", "Line one Line two"},
		{"indented heading", "   # Title\n", "Title"},
		{"indented code", "    # Not a title\n", ""},
		{"first line of spaces", "   \n# Title\n", "Title"},

		// Position of the heading
		{"after badges", "[![CI](a.svg)](b)\n![Coverage](c.svg)\n\n# Title\n", "Title"},
		{"after a comment", "<!-- comment -->\n\n# Title\n", "Title"},
		{"after a lower level", "## Two\n\n# One\n", "One"},
		{"first of several", "# One\n\n# Two\n", "One"},
		{"after an empty heading", "#\n\n# Title\n", "Title"},
		{"after a heading without text", "# <br>\n\n# Title\n", "Title"},
		{"in a quote", "> # Quoted\n", ""},
		{"in a list", "- # Item\n", ""},
		{"in a code block", "```\n# Comment\n```\n", ""},

		// Inline markup
		{"emphasis and code", "# Title **bold** _it_ ~~old~~ and `code`\n", "Title bold it old and code"},
		{"link", "# See [the *docs*](https://example.org \"tip\")\n", "See the docs"},
		{"reference link", "# See [docs]\n\n[docs]: https://example.org\n", "See docs"},
		{"autolinks", "# <https://a.org> and https://b.org\n", "https://a.org and https://b.org"},
		{"image", "# ![Logo](logo.png) Project\n", "Logo Project"},
		{"raw HTML", "# <a name=\"x\"></a>My <b>Project</b><br>\n", "My Project"},
		{"footnote", "# Title[^1]\n\n[^1]: Note.\n", "Title"},
		{"escapes", "# 1\\. \\*Title\\*\n", "1. *Title*"},
		{"entities", "# A &amp; B &lt;i&gt; &copy; &#35;\n", "A & B <i> © #"},
		{"escaped entity", "# The \\&amp; entity\n", "The &amp; entity"},
		{"escape and entity in code", "# The `&nbsp;` and `\\*` codes\n", "The &nbsp; and \\* codes"},
		{"tag in code", "# The `<title>` tag\n", "The <title> tag"},
		{"typography", "# Don't -- \"1/2\"...\n", "Don't -- \"1/2\"..."},
	}

	extractor := heading.NewMarkdownTitleExtractor()

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := extractor.ExtractTitle([]byte(tt.input)); got != tt.expected {
				t.Errorf("ExtractTitle(%q) = %q, want %q", tt.input, got, tt.expected)
			}
		})
	}
}

// TestNewMarkdownTitleExtractorWithParser checks that the title has the
// typography of the given parser.
func TestNewMarkdownTitleExtractorWithParser(t *testing.T) {
	md := goldmark.New(goldmark.WithExtensions(extension.Typographer))
	extractor := heading.NewMarkdownTitleExtractorWithParser(md.Parser())

	const want = "Don’t – “quote”… a -- b"
	got := extractor.ExtractTitle([]byte("# Don't -- \"quote\"... `a -- b`\n"))
	if got != want {
		t.Errorf("ExtractTitle() = %q, want %q", got, want)
	}
}

// BenchmarkMarkdownTitleExtractor_ExtractTitle benchmarks the title extraction performance
func BenchmarkMarkdownTitleExtractor_ExtractTitle(b *testing.B) {
	extractor := heading.NewMarkdownTitleExtractor()
	input := []byte("# This is a test title\n\nThis is some content that follows the title and contains multiple paragraphs.\n\nMore content here.")

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		extractor.ExtractTitle(input)
	}
}