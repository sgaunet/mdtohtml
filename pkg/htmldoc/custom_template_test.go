package htmldoc_test

import (
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/sgaunet/mdtohtml/pkg/htmldoc"
)

func parseTemplate(t *testing.T, text string) *htmldoc.CustomTemplate {
	t.Helper()
	tmpl, err := htmldoc.ParseTemplate("page.html", text)
	if err != nil {
		t.Fatalf("ParseTemplate() error = %v", err)
	}
	return tmpl
}

func TestCustomTemplate_Render(t *testing.T) {
	const (
		content = `<p>a &amp; b</p><script>alert("1")</script>`
		title   = `</title> "A" & 'B'`
		css     = `a > b { content: "</p>" }`
	)
	tests := []struct {
		name  string
		text  string
		title string
		want  string
	}{
		{
			name:  "content and CSS are inserted as is",
			text:  "<style>{{.CSS}}</style><main>{{.Content}}</main>",
			title: title,
			want:  "<style>" + css + "</style><main>" + content + "</main>",
		},
		{
			name:  "title in an element",
			text:  "<title>{{.Title}}</title>{{.Content}}",
			title: title,
			want:  "<title>&lt;/title&gt; &#34;A&#34; &amp; &#39;B&#39;</title>" + content,
		},
		{
			// The title is plain text: a browser must show the entities as they are.
			name:  "title with entities",
			text:  "<title>{{.Title}}</title>{{.Content}}",
			title: "A &amp; B",
			want:  "<title>A &amp;amp; B</title>" + content,
		},
		{
			name:  "title in an attribute",
			text:  `<meta property="og:title" content="{{.Title}}">{{.Content}}`,
			title: title,
			want:  `<meta property="og:title" content="&lt;/title&gt; &#34;A&#34; &amp; &#39;B&#39;">` + content,
		},
		{
			name:  "title in a script",
			text:  `<script>const title = {{.Title}};</script>{{.Content}}`,
			title: title,
			want: `<script>const title = "\u003c/title\u003e \"A\" \u0026 'B'";</script>` +
				content,
		},
		{
			name: "default title",
			text: `<title>{{or .Title "Untitled"}}</title>{{.Content}}`,
			want: "<title>Untitled</title>" + content,
		},
		{
			name:  "content used twice",
			text:  "{{.Content}}<hr>{{.Content}}",
			title: title,
			want:  content + "<hr>" + content,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseTemplate(t, tt.text).Render(content, tt.title, css)
			if err != nil {
				t.Fatalf("Render() error = %v", err)
			}
			if got != tt.want {
				t.Errorf("Render() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestCustomTemplate_UsesCSS(t *testing.T) {
	tests := []struct {
		name string
		text string
		want bool
	}{
		{"used", "<style>{{.CSS}}</style>{{.Content}}", true},
		{"used if there is any", "{{if .CSS}}<style>{{.CSS}}</style>{{end}}{{.Content}}", true},
		{"not used", "<style>p { margin: 0 }</style>{{.Content}}", false},
		{"in a comment of the template", "{{/* .CSS */}}{{.Content}}", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := parseTemplate(t, tt.text).UsesCSS(); got != tt.want {
				t.Errorf("UsesCSS() = %t, want %t", got, tt.want)
			}
		})
	}
}

func TestParseTemplate_Errors(t *testing.T) {
	tests := []struct {
		name    string
		text    string
		wantMsg string
	}{
		{"syntax error", "<p>\n{{.Content}\n", "page.html:2"},
		{"unknown variable", "{{.Content}}\n{{.Author}}", "Author"},
		{"unknown function", "{{.Content | markdown}}", `"markdown"`},
		{"variable where it cannot be escaped", "{{.Content}}<a href='{{if .Title}}x'{{end}}>", "page.html"},
		{"empty", "", "page.html"},
		{"no content", "<title>{{.Title}}</title>", "{{.Content}} is missing"},
		// There, the content is escaped.
		{"content only in the title", "<title>{{.Content}}</title>", "{{.Content}} is missing"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tmpl, err := htmldoc.ParseTemplate("page.html", tt.text)
			if !errors.Is(err, htmldoc.ErrInvalidTemplate) {
				t.Fatalf("ParseTemplate() = %v, %v, want an error wrapping %v", tmpl, err, htmldoc.ErrInvalidTemplate)
			}
			if !strings.Contains(err.Error(), tt.wantMsg) {
				t.Errorf("error = %q, want it to contain %q", err, tt.wantMsg)
			}
		})
	}
}

// TestCustomTemplate_RenderError uses a template that only fails for some titles.
func TestCustomTemplate_RenderError(t *testing.T) {
	tmpl := parseTemplate(t, "{{slice .Title 0 3}}{{.Content}}")
	if got, err := tmpl.Render("<p>x</p>", "Title", ""); err != nil || got != "Tit<p>x</p>" {
		t.Errorf("Render() = %q, %v", got, err)
	}
	if got, err := tmpl.Render("<p>x</p>", "T", ""); err == nil || got != "" {
		t.Errorf("Render() = %q, %v, want only an error", got, err)
	}
}

// TestCustomTemplate_Concurrency is only useful with the race detector.
func TestCustomTemplate_Concurrency(t *testing.T) {
	tmpl := parseTemplate(t, "<title>{{.Title}}</title>{{.Content}}")
	var wg sync.WaitGroup
	for _, title := range []string{"a", "b", "c", "d"} {
		wg.Go(func() {
			got, err := tmpl.Render("<p>"+title+"</p>", title, "")
			if want := "<title>" + title + "</title><p>" + title + "</p>"; err != nil || got != want {
				t.Errorf("Render() = %q, %v, want %q", got, err, want)
			}
		})
	}
	wg.Wait()
}
