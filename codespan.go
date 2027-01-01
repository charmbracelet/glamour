package glamour

import (
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"regexp"
)

var codeLanguageClass = regexp.MustCompile(`^\{\.([A-Za-z0-9][A-Za-z0-9_+#.-]*)\}`)

type codeSpanLanguages struct{}

func (codeSpanLanguages) Transform(doc *ast.Document, reader text.Reader, _ parser.Context) {
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering && n.Kind() == ast.KindCodeSpan {
			if next, ok := n.NextSibling().(*ast.Text); ok {
				value := next.Segment.Value(reader.Source())
				if match := codeLanguageClass.FindSubmatch(value); match != nil {
					n.SetAttributeString("language", string(match[1]))
					next.Segment.Start += len(match[0])
				}
			}
		}
		return ast.WalkContinue, nil
	})
}
