package glamour

import (
	"html"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"

	"charm.land/glamour/v2/internal/controls"
)

// splitCommands joins the text of terminal commands that are written with
// entities, such as &#27;[2J. The parser splits the text at the bracket, and a
// part of a command cannot be recognized and removed.
type splitCommands struct{}

// Transform implements [parser.ASTTransformer].
func (splitCommands) Transform(doc *ast.Document, reader text.Reader, _ parser.Context) {
	source := reader.Source()
	_ = ast.Walk(doc, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		first, ok := node.(*ast.Text)
		if !ok || !entering || !controls.In(html.UnescapeString(string(first.Segment.Value(source)))) {
			return ast.WalkContinue, nil
		}
		for {
			next, ok := first.NextSibling().(*ast.Text)
			if !ok || !first.Merge(next, source) {
				return ast.WalkContinue, nil
			}
			first.Parent().RemoveChild(first.Parent(), next)
		}
	})
}
