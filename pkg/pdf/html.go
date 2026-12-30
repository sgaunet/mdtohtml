package pdf

import (
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/net/html"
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

// assetFS opens the files that a page refers to, starting from a directory. The
// names are those of the page: "my%20pic.png?raw=1" is the file "my pic.png".
type assetFS string

func (dir assetFS) Open(name string) (fs.File, error) {
	if u, err := url.Parse(name); err == nil {
		name = u.Path
	}
	return os.Open(filepath.Join(string(dir), filepath.FromSlash(name))) //nolint:wrapcheck // fs.FS returns a *PathError
}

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
			switch tag := tokens.Token(); tag.Data {
			case "input":
				raw = prepareInput(tag, raw)
			case "img":
				raw = prepareImage(tag, raw)
			}
		}
		out.WriteString(raw)
	}
}

func prepareInput(tag html.Token, raw string) string {
	if !strings.EqualFold(attribute(tag, "type"), "checkbox") {
		return raw
	}
	if slices.ContainsFunc(tag.Attr, func(a html.Attribute) bool { return a.Key == "checked" }) {
		return checkedBox
	}
	return uncheckedBox
}

// encodedParent is "..", in a form that folio does not reject before it opens the
// file. assetFS decodes it.
const encodedParent = "%2E%2E"

// prepareImage encodes the ".." of the path of an image. If the image has no
// description, folio shows its path instead when it is missing: it must still be
// the one of the document.
func prepareImage(tag html.Token, raw string) string {
	src := strings.TrimSpace(attribute(tag, "src"))
	if u, err := url.Parse(src); err == nil && u.Scheme != "" {
		return raw
	}
	elements := strings.Split(src, "/")
	for i, element := range elements {
		if element == ".." {
			elements[i] = encodedParent
		}
	}
	encoded := strings.Join(elements, "/")
	if encoded == src {
		return raw
	}
	setAttribute(&tag, "src", encoded)
	if attribute(tag, "alt") == "" {
		setAttribute(&tag, "alt", "[image: "+src+"]")
	}
	return tag.String()
}

func attribute(tag html.Token, name string) string {
	for _, attr := range tag.Attr {
		if attr.Key == name {
			return attr.Val
		}
	}
	return ""
}

func setAttribute(tag *html.Token, name, value string) {
	for i := range tag.Attr {
		if tag.Attr[i].Key == name {
			tag.Attr[i].Val = value
			return
		}
	}
	tag.Attr = append(tag.Attr, html.Attribute{Key: name, Val: value})
}
