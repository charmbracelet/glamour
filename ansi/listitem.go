package ansi

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	xansi "github.com/charmbracelet/x/ansi"
	"github.com/yuin/goldmark/ast"
)

// An ItemElement is used to render items inside a list.
type ItemElement struct {
	IsOrdered   bool
	Enumeration uint
}

// Render renders an ItemElement.
func (e *ItemElement) Render(w io.Writer, ctx RenderContext) error {
	var el *BaseElement
	if e.IsOrdered {
		el = &BaseElement{
			Style:  ctx.options.Styles.Enumeration,
			Prefix: strconv.FormatInt(int64(e.Enumeration), 10), //nolint:gosec
		}
	} else {
		el = &BaseElement{
			Style: ctx.options.Styles.Item,
		}
	}

	return el.Render(w, ctx)
}

// An itemParagraphElement starts a later paragraph of a list item on its own
// line, below the text of the first.
type itemParagraphElement struct {
	marker func() ElementRenderer
}

// Render renders an itemParagraphElement.
func (e *itemParagraphElement) Render(w io.Writer, ctx RenderContext) error {
	var marker strings.Builder
	if err := e.marker().Render(&marker, ctx); err != nil {
		return fmt.Errorf("glamour: error rendering list item marker: %w", err)
	}
	indent := strings.Repeat(" ", xansi.StringWidth(marker.String()))
	if _, err := renderText(w, ctx.blockStack.Current().Style.StylePrimitive, "\n"+indent); err != nil {
		return fmt.Errorf("glamour: error writing list item paragraph: %w", err)
	}
	return nil
}

// startsItem reports whether node is the first in its list item, other than
// link reference definitions, which are not shown.
func startsItem(node ast.Node) bool {
	for n := node.PreviousSibling(); n != nil; n = n.PreviousSibling() {
		if n.Kind() != ast.KindLinkReferenceDefinition {
			return false
		}
	}
	return true
}
