package glamour

import (
	"bytes"
	"regexp"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
)

// scpPath matches a colon and the start of a path, but not an email address
// that is followed by punctuation.
var scpPath = regexp.MustCompile(`^:[/._]*[~\pL\pN]`)

// scpAddresses turns the start of addresses such as git@host.com:path back
// into text. The parser takes git@host.com for an email address.
type scpAddresses struct{}

// Transform implements [parser.ASTTransformer].
func (scpAddresses) Transform(doc *ast.Document, reader text.Reader, _ parser.Context) {
	source := reader.Source()
	var links []*ast.AutoLink
	_ = ast.Walk(doc, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if link, ok := node.(*ast.AutoLink); ok && entering && link.AutoLinkType == ast.AutoLinkEmail {
			links = append(links, link)
		}
		return ast.WalkContinue, nil
	})
	for _, link := range links {
		path, ok := link.NextSibling().(*ast.Text)
		if !ok {
			continue
		}
		start := path.Segment.Start
		if !scpPath.Match(path.Segment.Value(source)) {
			continue
		}
		address := link.Label(source)
		if !bytes.HasSuffix(source[:start], address) {
			continue // It is in angle brackets, so it is meant as a link.
		}
		path.Segment = path.Segment.WithStart(start - len(address))
		link.Parent().RemoveChild(link.Parent(), link)
	}
}
