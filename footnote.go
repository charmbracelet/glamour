package glamour

import (
	"fmt"

	"github.com/yuin/goldmark/ast"
	astext "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
)

// Goldmark has already numbered the references and moved their definitions to
// the end. Turn the markers into inline text before rendering so that parents
// that read their children's text (e.g. strikethrough) also see the numbers.
type footnoteTransformer struct{}

func (footnoteTransformer) Transform(doc *ast.Document, _ text.Reader, _ parser.Context) {
	if _, ok := doc.LastChild().(*astext.FootnoteList); ok {
		renderFootnoteMarkers(doc)
	}
}

func renderFootnoteMarkers(parent ast.Node) {
	for child := parent.FirstChild(); child != nil; {
		next := child.NextSibling()
		switch n := child.(type) {
		case *astext.FootnoteLink:
			parent.ReplaceChild(parent, n, footnoteMarker(n.Index))
		case *astext.FootnoteBacklink:
			// There are no HTML anchors to navigate back to in a terminal.
			parent.RemoveChild(parent, n)
		case *astext.Footnote:
			renderFootnoteMarkers(n)
			prependFootnoteLabel(n)
		default:
			renderFootnoteMarkers(n)
		}
		child = next
	}
}

func footnoteMarker(index int) *ast.String {
	return ast.NewString(fmt.Appendf(nil, "[^%d]", index))
}

// Keep the label inside the first paragraph so wrapping accounts for its
// width. An empty note or a note starting with a list needs its own label line.
func prependFootnoteLabel(n *astext.Footnote) {
	marker := footnoteMarker(n.Index)
	first := n.FirstChild()
	p, ok := first.(*ast.Paragraph)
	if !ok {
		p = ast.NewParagraph()
		if first == nil {
			n.AppendChild(n, p)
		} else {
			n.InsertBefore(n, first, p)
		}
	}
	if p.HasChildren() {
		marker.Value = append(marker.Value, ' ')
		p.InsertBefore(p, p.FirstChild(), marker)
	} else {
		p.AppendChild(p, marker)
	}
}
