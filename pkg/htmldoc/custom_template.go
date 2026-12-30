package htmldoc

import (
	"fmt"
	"html/template"
	"strings"
)

// CustomTemplate is a page written with the syntax of [html/template]. It can use:
//
//   - {{.Title}}: the title of the document, as plain text. It is escaped for the
//     place where it is used, and is empty if the document has no title.
//   - {{.Content}}: the HTML of the document. It is required.
//   - {{.CSS}}: the stylesheet, for a <style> element. A page without it gets no
//     CSS from the converter.
//
// It is safe for concurrent use. Create it with [ParseTemplate].
type CustomTemplate struct {
	tmpl    *template.Template
	usesCSS bool
}

// page holds the data of a CustomTemplate.
type page struct {
	Title   string
	Content template.HTML
	CSS     template.CSS
}

// ParseTemplate creates a template from its text. The name is only used in the
// error messages.
//
// It returns an error wrapping [ErrInvalidTemplate] if a sample page cannot be
// rendered, or does not include the content.
func ParseTemplate(name, text string) (*CustomTemplate, error) {
	tmpl, err := template.New(name).Parse(text)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidTemplate, err)
	}

	// Unknown variables and escaping errors are only found by a rendering.
	const (
		sampleContent = "<p>mdtohtml-sample</p>"
		sampleCSS     = "mdtohtml-sample { margin: 0 }"
	)
	t := &CustomTemplate{tmpl: tmpl}
	sample, err := t.Render(sampleContent, "Sample", sampleCSS)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidTemplate, err)
	}
	if !strings.Contains(sample, sampleContent) {
		return nil, fmt.Errorf("%w: %s: {{.Content}} is missing from the body", ErrInvalidTemplate, name)
	}
	t.usesCSS = strings.Contains(sample, sampleCSS)
	return t, nil
}

// Render returns the page of a document. The content is HTML and the css is a
// stylesheet, both inserted as is. The title is plain text.
func (t *CustomTemplate) Render(content, title, css string) (string, error) {
	var out strings.Builder
	data := page{Title: title, Content: template.HTML(content), CSS: template.CSS(css)}
	if err := t.tmpl.Execute(&out, data); err != nil {
		return "", fmt.Errorf("rendering the template: %w", err)
	}
	return out.String(), nil
}

// UsesCSS reports whether the page includes the stylesheet given to Render.
func (t *CustomTemplate) UsesCSS() bool {
	return t.usesCSS
}
