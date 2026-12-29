package ansi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	xansi "github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/golden"
	"github.com/yuin/goldmark"
	emoji "github.com/yuin/goldmark-emoji"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/util"
)

const (
	examplesDir = "../styles/examples/"
	issuesDir   = "../testdata/issues/"
)

func TestRenderer(t *testing.T) {
	files, err := filepath.Glob(examplesDir + "*.md")
	if err != nil {
		t.Fatal(err)
	}

	for _, f := range files {
		bn := strings.TrimSuffix(filepath.Base(f), ".md")
		t.Run(bn, func(t *testing.T) {
			sn := filepath.Join(examplesDir, bn+".style")

			in, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			b, err := os.ReadFile(sn)
			if err != nil {
				t.Fatal(err)
			}

			options := Options{
				WordWrap: 80,
			}
			err = json.Unmarshal(b, &options.Styles)
			if err != nil {
				t.Fatal(err)
			}

			switch bn {
			case "table_wrap":
				tableWrap := true
				options.TableWrap = &tableWrap
			case "table_truncate":
				tableWrap := false
				options.TableWrap = &tableWrap
			case "table_with_inline_links":
				options.InlineTableLinks = true
			case "table_with_footer_links", "table_with_footer_links_no_color":
				options.InlineTableLinks = false
			}

			md := goldmark.New(
				goldmark.WithExtensions(
					extension.GFM,
					extension.DefinitionList,
					emoji.Emoji,
				),
				goldmark.WithParserOptions(
					parser.WithAutoHeadingID(),
				),
			)

			ar := NewRenderer(options)
			md.SetRenderer(
				renderer.NewRenderer(
					renderer.WithNodeRenderers(util.Prioritized(ar, 1000))))

			var buf bytes.Buffer
			if err := md.Convert(in, &buf); err != nil {
				t.Error(err)
			}

			golden.RequireEqual(t, buf.Bytes())
		})
	}
}

func TestRendererIssues(t *testing.T) {
	files, err := filepath.Glob(issuesDir + "*.md")
	if err != nil {
		t.Fatal(err)
	}

	for _, f := range files {
		bn := strings.TrimSuffix(filepath.Base(f), ".md")
		t.Run(bn, func(t *testing.T) {
			in, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			b, err := os.ReadFile("../styles/dark.json")
			if err != nil {
				t.Fatal(err)
			}

			options := Options{
				WordWrap: 80,
			}
			err = json.Unmarshal(b, &options.Styles)
			if err != nil {
				t.Fatal(err)
			}
			if bn == "493" {
				tableWrap := false
				options.TableWrap = &tableWrap
			}
			if bn == "637" {
				options.BaseURL = "https://github.com/charmbracelet/glamour"
			}

			md := goldmark.New(
				goldmark.WithExtensions(
					extension.GFM,
					extension.DefinitionList,
					emoji.Emoji,
				),
				goldmark.WithParserOptions(
					parser.WithAutoHeadingID(),
				),
			)

			ar := NewRenderer(options)
			md.SetRenderer(
				renderer.NewRenderer(
					renderer.WithNodeRenderers(util.Prioritized(ar, 1000))))

			var buf bytes.Buffer
			if err := md.Convert(in, &buf); err != nil {
				t.Error(err)
			}

			golden.RequireEqual(t, buf.Bytes())
		})
	}
}

func TestResolveRelativeURL(t *testing.T) {
	tests := []struct {
		name    string
		baseURL string
		rel     string
		want    string
	}{
		{"relative path", "file:///tmp/docs/", "img.png", "file:///tmp/docs/img.png"},
		{"dot relative path", "file:///tmp/docs/", "./img.png", "file:///tmp/docs/img.png"},
		{"parent path", "file:///tmp/docs/", "../img.png", "file:///tmp/img.png"},
		{"absolute path", "file:///tmp/docs/", "/img.png", "file:///img.png"},
		{
			"absolute path against windows base",
			"file:///C:/Users/x/docs/",
			"/img.png",
			"file:///img.png",
		},
		{"http base", "https://example.com/docs/", "img.png", "https://example.com/docs/img.png"},
		{
			"http base absolute path",
			"https://example.com/docs/",
			"/img.png",
			"https://example.com/img.png",
		},
		{
			"full url is unchanged",
			"file:///tmp/docs/",
			"https://example.com/img.png",
			"https://example.com/img.png",
		},
		{"query and fragment", "file:///tmp/docs/", "img.png?x#y", "file:///tmp/docs/img.png?x#y"},
		{
			"scheme relative",
			"file:///tmp/docs/",
			"//example.com/img.png",
			"file://example.com/img.png",
		},
		{"unparsable relative url", "file:///tmp/docs/", "://bad", "://bad"},
		{"empty base url", "", "img.png", "img.png"},
		{"empty base url dot relative", "", "./assets/image.png", "./assets/image.png"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := resolveRelativeURL(tc.baseURL, tc.rel); got != tc.want {
				t.Errorf("resolveRelativeURL(%q, %q) = %q, want %q", tc.baseURL, tc.rel, got, tc.want)
			}
		})
	}
}

func TestBackslashEscapes(t *testing.T) {
	const table = "| h |\n|---|\n| %s |"
	for in, want := range map[string]string{
		`\!\"\#\$\%\&\'\(\)\*\+\,\-\.\/\:\;\<\=\>\?\@\[\\\]\^\_\{\|\}\~`: "!\"#$%&'()*+,-./:;<=>?@[\\]^_{|}~",
		`\a \\~ \\\~`:                                     `\a \~ \~`,
		"`\\~`":                                           `\~`,
		"[`\\~` \\~](http://e.com)":                       `\~ ~ http://e.com`,
		"![`\\~` a\\_b](http://e.com/a.png)":              `Image: \~ a_b → http://e.com/a.png`,
		"![a\nb](http://e.com/a.png)":                     "Image: a b → http://e.com/a.png",
		"![a <http://x.y> b](http://e.com/a.png)":         `Image: a http://x.y b → http://e.com/a.png`,
		fmt.Sprintf(table, `![a\_b](http://e.com/a.png)`): `h Image: a_b[1] [1]: Image: a_b → http://e.com/a.png`,
		fmt.Sprintf(table, "[`\\~` \\~](http://e.com)"):   `h \~ ~[1] [1]: \~ ~ http://e.com`,
	} {
		out, _ := renderImage(t, Options{WordWrap: 80}, in)
		text := strings.NewReplacer("─", " ", "\u00a0", " ").Replace(xansi.Strip(out))
		if got := strings.Join(strings.Fields(text), " "); got != want {
			t.Errorf("%s: got %q, want %q", in, got, want)
		}
	}
}

func TestRendererTypographerStringNodes(t *testing.T) {
	md := goldmark.New(goldmark.WithExtensions(extension.Typographer))
	ar := NewRenderer(Options{WordWrap: 80})
	md.SetRenderer(renderer.NewRenderer(
		renderer.WithNodeRenderers(util.Prioritized(ar, 1000))))

	var buf bytes.Buffer
	if err := md.Convert([]byte(`Before -- after ... "quote"`), &buf); err != nil {
		t.Fatal(err)
	}

	got := strings.TrimSpace(buf.String())
	const want = "Before – after … “quote”"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
