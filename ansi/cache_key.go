package ansi

import (
	"encoding/binary"

	east "github.com/yuin/goldmark-emoji/ast"
	"github.com/yuin/goldmark/ast"
	astext "github.com/yuin/goldmark/extension/ast"
)

// nodeKey returns a key for all that [ANSIRenderer.NewElement] reads from node
// and the nodes in it, where node is child number i. It returns false if there
// is a kind it does not know, which must then not be cached.
func nodeKey(node ast.Node, i int, source []byte) (string, bool) {
	k := keyWriter{source: source}
	k.bool(node.PreviousSibling() == nil)
	k.bool(node.NextSibling() == nil)
	if list, ok := node.Parent().(*ast.List); ok {
		k.int(int(list.Marker))
		if list.IsOrdered() {
			k.int(list.Start + i)
		}
	}
	ok := k.node(node)
	return string(k.key), ok
}

// keyWriter builds a key that differs for nodes that are rendered differently.
type keyWriter struct {
	key    []byte
	source []byte
}

func (k *keyWriter) int(i int) { k.key = binary.AppendVarint(k.key, int64(i)) }

func (k *keyWriter) bool(b bool) {
	if b {
		k.key = append(k.key, 1)
	} else {
		k.key = append(k.key, 0)
	}
}

func (k *keyWriter) text(s []byte) {
	k.int(len(s))
	k.key = append(k.key, s...)
}

func (k *keyWriter) node(node ast.Node) bool {
	k.int(int(node.Kind()))
	switch n := node.(type) {
	case *ast.Paragraph, *ast.TextBlock, *ast.Blockquote, *ast.ThematicBreak, *ast.ListItem,
		*ast.CodeSpan, *ast.LinkReferenceDefinition, *astext.Strikethrough, *astext.TableHeader, *astext.TableRow, *astext.TableCell,
		*astext.DefinitionList, *astext.DefinitionTerm, *astext.DefinitionDescription:
	case *ast.Heading:
		k.int(n.Level)
	case *ast.List:
		k.int(int(n.Marker))
		k.int(n.Start)
	case *ast.Emphasis:
		k.int(n.Level)
	case *ast.Text:
		k.text(n.Segment.Value(k.source))
		k.bool(n.HardLineBreak())
		k.bool(n.SoftLineBreak())
	case *ast.String:
		k.text(n.Value)
	case *ast.Link:
		k.text(n.Destination)
		k.text(n.Title)
	case *ast.Image:
		k.text(n.Destination)
		k.text(n.Title)
	case *ast.AutoLink:
		k.int(int(n.AutoLinkType))
		k.text(n.URL(k.source))
		k.text(n.Label(k.source))
	case *ast.FencedCodeBlock:
		k.text(n.Language(k.source))
		k.text(n.Lines().Value(k.source))
	case *ast.CodeBlock:
		k.text(n.Lines().Value(k.source))
	case *ast.HTMLBlock:
		k.text(n.Text(k.source)) //nolint:staticcheck
	case *ast.RawHTML:
		k.text(n.Text(k.source)) //nolint:staticcheck
	case *astext.Table:
		for _, alignment := range n.Alignments {
			k.int(int(alignment))
		}
	case *astext.TaskCheckBox:
		k.bool(n.IsChecked)
	case *east.Emoji:
		k.text([]byte(string(n.Value.Unicode)))
	default:
		return false
	}
	k.int(node.ChildCount())
	for child := node.FirstChild(); child != nil; child = child.NextSibling() {
		if !k.node(child) {
			return false
		}
	}
	return true
}
