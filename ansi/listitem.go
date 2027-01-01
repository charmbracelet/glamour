package ansi

import (
	"bytes"
	"fmt"
	"io"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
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

// minItemWidth is the least room for the text of a list item beside its marker.
// It fits any character.
const minItemWidth = 2

// A listItemElement renders a list item with its text beside its marker.
type listItemElement struct {
	marker ElementRenderer
}

// Render renders a listItemElement.
func (e *listItemElement) Render(w io.Writer, ctx RenderContext) error {
	bs := ctx.blockStack

	var b strings.Builder
	if err := e.marker.Render(&b, ctx); err != nil {
		return fmt.Errorf("glamour: error rendering list item marker: %w", err)
	}
	(*bs)[bs.Len()-1].items++

	marker := lipgloss.Wrap(b.String(), 0, "")
	indent := uint(xansi.StringWidth(marker[strings.LastIndexByte(marker, '\n')+1:]))

	block := &bytes.Buffer{}
	if _, width := bs.widths(ctx); ctx.options.WordWrap > 0 && int(width)-lipgloss.Width(marker) < minItemWidth {
		// There is no room beside the marker, so wrap it with the text.
		indent = 0
		w = block
	}
	if _, err := io.WriteString(w, marker); err != nil {
		return fmt.Errorf("glamour: error writing list item marker: %w", err)
	}

	bs.Push(BlockElement{
		Block: block,
		Style: StyleBlock{
			StylePrimitive: bs.Current().Style.StylePrimitive,
			Indent:         &indent,
		},
		item: true,
	})
	return nil
}

// Finish finishes rendering a listItemElement.
func (e *listItemElement) Finish(_ io.Writer, ctx RenderContext) error {
	flushItem(ctx)
	ctx.blockStack.Pop()
	return nil
}

// flushItem moves what the current list item has so far to its list. This is
// done before a list in the item too, so that no line is wrapped twice.
func flushItem(ctx RenderContext) {
	bs := ctx.blockStack
	item := bs.Current()
	_, width := bs.widths(ctx)
	s := lipgloss.Wrap(item.Block.String(), int(width), wrapBreakpoints)
	indent := styleText(item.Style.StylePrimitive, strings.Repeat(" ", int(*item.Style.Indent)))
	writeIndented(bs.Parent().Block, s, indent)
	item.Block.Reset()
}

// writeIndented writes s to w, with indent before each line that starts in it.
// Styles must not go on over the end of a line.
func writeIndented(w *bytes.Buffer, s, indent string) {
	for line := range strings.Lines(s) {
		if atLineStart(w.Bytes()) {
			w.WriteString(indent)
		}
		w.WriteString(line)
	}
}

// atLineStart reports whether b ends with a newline, other than styles.
func atLineStart(b []byte) bool {
	i := bytes.LastIndexByte(b, '\n')
	return i >= 0 && xansi.Strip(string(b[i+1:])) == ""
}

// isFirst reports whether node is the first shown child of its parent. Link
// reference definitions are not shown.
func isFirst(node ast.Node) bool {
	for n := node.PreviousSibling(); n != nil; n = n.PreviousSibling() {
		if n.Kind() != ast.KindLinkReferenceDefinition {
			return false
		}
	}
	return true
}
