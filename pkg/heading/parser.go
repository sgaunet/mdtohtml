// Package heading provides markdown title/heading extraction utilities
package heading

// TitleExtractor defines the interface for extracting titles from markdown content.
type TitleExtractor interface {
	// ExtractTitle extracts the title from markdown content. The title is plain
	// text: it is not escaped, and has no markdown or HTML markup.
	ExtractTitle(content []byte) string
}