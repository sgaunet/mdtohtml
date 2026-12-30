package converter_test

import (
	"strings"
	"testing"

	"github.com/sgaunet/mdtohtml/pkg/converter"
	"github.com/sgaunet/mdtohtml/pkg/htmldoc"
)

func TestCompleteConverter_Template(t *testing.T) {
	const (
		input   = "# A \"b\" & c\n"
		page    = "<title>{{.Title}}</title><style>{{.CSS}}</style>{{.Content}}"
		start   = "<title>A “b” &amp; c</title>"
		heading = `<h1 id="a-b--c">A &ldquo;b&rdquo; &amp; c</h1>` + "\n"
	)
	tests := []struct {
		name string
		text string
		opts converter.Options
		want string
	}{
		{
			name: "CSSSource",
			text: page,
			opts: converter.Options{CSSSource: "a{}"},
			want: start + "<style>a{}</style>" + heading,
		},
		{
			name: "CSSSource and AdditionalCSS",
			text: page,
			opts: converter.Options{CSSSource: "a{}", AdditionalCSS: "b{}"},
			want: start + "<style>a{}\nb{}</style>" + heading,
		},
		{
			name: "default CSS",
			text: page,
			want: start + "<style>" + htmldoc.NewGitHubTemplate().CSS() + "</style>" + heading,
		},
		{
			name: "NoCSS",
			text: page,
			opts: converter.Options{NoCSS: true, CSSSource: "a{}", AdditionalCSS: "b{}"},
			want: start + "<style></style>" + heading,
		},
		{
			// The </head> is where the default page gets its CSS.
			name: "template without CSS",
			text: "<head><title>{{.Title}}</title></head>{{.Content}}",
			opts: converter.Options{CSSSource: "a{}"},
			want: "<head>" + start + "</head>" + heading,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tmpl, err := htmldoc.ParseTemplate("page.html", tt.text)
			if err != nil {
				t.Fatal(err)
			}
			tt.opts.SmartPunctuation = true
			tt.opts.Template = tmpl
			got, err := converter.NewCompleteConverter(tt.opts).Convert([]byte(input))
			if err != nil {
				t.Fatalf("Convert() error = %v", err)
			}
			if string(got) != tt.want {
				t.Errorf("Convert() = %.300q, want %.300q", got, tt.want)
			}
		})
	}
}

func TestCompleteConverter_TemplateError(t *testing.T) {
	tmpl, err := htmldoc.ParseTemplate("page.html", "{{slice .Title 0 3}}{{.Content}}")
	if err != nil {
		t.Fatal(err)
	}
	conv := converter.NewCompleteConverter(converter.Options{Template: tmpl})
	got, err := conv.Convert([]byte("no title\n"))
	if err == nil || !strings.Contains(err.Error(), "error creating the page") {
		t.Errorf("Convert() = %q, %v, want an error about the page", got, err)
	}
}
