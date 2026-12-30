package pdf

import (
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// Checkboxes as text: folio draws them with characters that its standard fonts do
// not have. A fixed-width font aligns the texts that follow.
//
// The hidden element keeps the spaces around the bold text, the code and the links
// of the item: folio removes them from the items that only have inline elements.
const (
	checkedBox   = hiddenBlock + `<span style="font-family: monospace">[x]</span>`
	uncheckedBox = hiddenBlock + `<span style="font-family: monospace">[ ]</span>`
	hiddenBlock  = `<span style="display: none"></span>`
)

// prepareHTML replaces the elements of a page that folio does not render well.
// It copies the rest as it is.
func prepareHTML(page string) string {
	var out strings.Builder
	tokens := html.NewTokenizer(strings.NewReader(page))
	for {
		kind := tokens.Next()
		if kind == html.ErrorToken {
			return out.String() // end of the page
		}
		raw := string(tokens.Raw()) // before Token, which can change it
		if kind == html.StartTagToken || kind == html.SelfClosingTagToken {
			raw = prepareTag(tokens.Token(), raw)
		}
		out.WriteString(raw)
	}
}

// prepareTag returns the HTML that replaces a tag: raw if there is nothing to change.
func prepareTag(tag html.Token, raw string) string {
	if tag.DataAtom != atom.Input || !strings.EqualFold(attribute(tag, "type"), "checkbox") {
		return raw
	}
	for _, attr := range tag.Attr {
		if attr.Key == "checked" {
			return checkedBox
		}
	}
	return uncheckedBox
}

func attribute(tag html.Token, name string) string {
	for _, attr := range tag.Attr {
		if attr.Key == name {
			return attr.Val
		}
	}
	return ""
}
