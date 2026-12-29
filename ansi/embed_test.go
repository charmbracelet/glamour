package ansi

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/util"
)

// embeddingRenderer renders text with a node function of its own.
type embeddingRenderer struct {
	*ANSIRenderer
	text bytes.Buffer
}

func (r *embeddingRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	r.ANSIRenderer.RegisterFuncs(reg)
	reg.Register(ast.KindText, func(_ util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			return ast.WalkContinue, r.NewElement(node, source).Renderer.Render(&r.text, r.context)
		}
		return ast.WalkContinue, nil
	})
}

func TestEmbeddedRendererKeepsTheSurroundingStyle(t *testing.T) {
	color := "35"
	r := &embeddingRenderer{ANSIRenderer: NewRenderer(Options{
		WordWrap: 40,
		Styles:   StyleConfig{Heading: StyleBlock{StylePrimitive: StylePrimitive{Color: &color}}},
	})}
	md := goldmark.New(goldmark.WithRenderer(renderer.NewRenderer(renderer.WithNodeRenderers(util.Prioritized(r, 1000)))))
	if err := md.Convert([]byte("# a"), io.Discard); err != nil {
		t.Fatal(err)
	}
	if got := r.text.String(); !strings.Contains(got, "35m") {
		t.Errorf("got %q without the color of the heading", got)
	}
}
