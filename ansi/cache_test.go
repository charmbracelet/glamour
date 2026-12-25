package ansi

import (
	"bytes"
	"strings"
	"testing"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/util"
)

func TestCachedRendererOnlyRendersWhatChanged(t *testing.T) {
	r := NewCachedRenderer(Options{WordWrap: 80})
	md := goldmark.New(goldmark.WithExtensions(extension.GFM))
	md.SetRenderer(renderer.NewRenderer(renderer.WithNodeRenderers(util.Prioritized(r, 1000))))
	render := func(doc string) {
		t.Helper()
		if err := md.Convert([]byte(doc), &bytes.Buffer{}); err != nil {
			t.Fatal(err)
		}
	}

	doc := "# Title\n\n<b>html</b>\n\n[a] [b]\n\n[a]: https://a.example\n[b]: https://b.example\n\n- one\n- two\n- three"
	render(doc)
	render(doc + " and more")
	var changed []string
	for key := range r.context.cache.next {
		if _, ok := r.context.cache.last[key]; !ok {
			changed = append(changed, key.step)
		}
	}
	// The last item, and its line in the margins of the list and the document.
	if len(changed) != 3 {
		t.Fatalf("rendered %d steps again: %q", len(changed), changed)
	}

	render("other")
	for key := range r.context.cache.next {
		if strings.Contains(key.input, "Title") {
			t.Fatalf("still remembers %q", key.input)
		}
	}
}

func TestCodeChunks(t *testing.T) {
	block := strings.Repeat("\tline of code\n", 200) + "\n"
	for name, tt := range map[string]struct {
		code, language string
		want           int
	}{
		"short":             {"a\n\nb\n", "go", 1},
		"after blank lines": {strings.Repeat("func f() {\n"+block, 4), "go", 4},
		"no blank lines":    {strings.Repeat("a: 1\n", 4000), "yaml", 1},
		"no language":       {strings.Repeat("a: 1\n", 4000), "", 10},
	} {
		t.Run(name, func(t *testing.T) {
			chunks := codeChunks(tt.code, tt.language)
			if strings.Join(chunks, "") != tt.code {
				t.Fatal("the chunks are not the code")
			}
			if len(chunks) != tt.want {
				t.Fatalf("got %d chunks, want %d", len(chunks), tt.want)
			}
		})
	}
}

func TestUnknownNodesAreNotCached(t *testing.T) {
	paragraph := ast.NewParagraph()
	if _, ok := nodeKey(paragraph, 1, nil); !ok {
		t.Fatal("paragraphs have a key")
	}
	paragraph.AppendChild(paragraph, &unknownNode{})
	if _, ok := nodeKey(paragraph, 1, nil); ok {
		t.Fatal("a node with an unknown one in it has a key")
	}
}

type unknownNode struct{ ast.BaseInline }

func (*unknownNode) Kind() ast.NodeKind { return ast.NodeKind(1 << 20) }

func (*unknownNode) Dump([]byte, int) {}
