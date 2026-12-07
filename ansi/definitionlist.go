package ansi

import (
	"bytes"
	"fmt"
	"io"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// DefinitionDescriptionElement renders a definition description as a
// block with a hanging indent: the visible part of the style's BlockPrefix
// (a marker such as "* ") sits in the first line's indentation, and every
// line of the description is indented at least as far as the marker is
// wide, so wrapped lines and later paragraphs line up with its text.
type DefinitionDescriptionElement struct {
	block  BlockElement
	marker string
}

// newDefinitionDescriptionElement splits the style's BlockPrefix into the
// line breaks that start it and the marker after them.
func newDefinitionDescriptionElement(style StyleBlock) *DefinitionDescriptionElement {
	breaks := len(style.BlockPrefix) - len(strings.TrimLeft(style.BlockPrefix, "\n"))
	marker := style.BlockPrefix[breaks:]
	style.BlockPrefix = style.BlockPrefix[:breaks]
	if w := uint(ansi.StringWidth(marker)); style.Indent == nil || *style.Indent < w {
		style.Indent = &w
	}
	return &DefinitionDescriptionElement{
		block:  BlockElement{Block: &bytes.Buffer{}, Style: style, Margin: true},
		marker: marker,
	}
}

// Render renders a DefinitionDescriptionElement.
func (e *DefinitionDescriptionElement) Render(w io.Writer, ctx RenderContext) error {
	return e.block.Render(w, ctx)
}

// Finish finishes rendering a DefinitionDescriptionElement.
func (e *DefinitionDescriptionElement) Finish(w io.Writer, ctx RenderContext) error {
	bs := ctx.blockStack
	rules := bs.Current().Style

	s := lipgloss.Wrap(bs.Current().Block.String(), int(bs.Width(ctx)), " ,.;-+|")
	if err := writeHanging(ctx, w, rules, e.marker, s); err != nil {
		return err
	}

	_, _ = renderText(w, bs.Current().Style.StylePrimitive, rules.Suffix)
	_, _ = renderText(w, bs.Parent().Style.StylePrimitive, rules.BlockSuffix)

	bs.Current().Block.Reset()
	bs.Pop()
	return nil
}

// writeHanging writes s indented as a MarginWriter would, with marker in
// place of the first columns of the first line's indentation.
func writeHanging(ctx RenderContext, w io.Writer, rules StyleBlock, marker, s string) error {
	bs := ctx.blockStack

	var indentation, margin uint
	if rules.Indent != nil {
		indentation = *rules.Indent
	}
	if rules.Margin != nil {
		margin = *rules.Margin
	}

	padCell := styleText(rules.StylePrimitive, " ")
	pw := NewPaddingWriter(w, int(bs.Width(ctx)), func(_ io.Writer) {
		_, _ = io.WriteString(w, padCell)
	})

	ic := " "
	if rules.IndentToken != nil {
		ic = *rules.IndentToken
	}
	indentCell := styleText(bs.Parent().Style.StylePrimitive, ic)
	markerText := styleText(bs.Parent().Style.StylePrimitive, marker)
	markerWidth := ansi.StringWidth(marker)
	total := int(indentation + margin)

	calls := 0
	iw := NewIndentWriter(pw, total, func(_ io.Writer) {
		col := calls - int(margin)
		calls++
		switch {
		case calls > total || col < 0 || markerWidth == 0:
			_, _ = io.WriteString(w, indentCell)
		case col == 0:
			_, _ = io.WriteString(w, markerText)
		case col < markerWidth:
			// Covered by the marker.
		default:
			_, _ = io.WriteString(w, indentCell)
		}
	})
	if _, err := io.WriteString(iw, s); err != nil {
		return fmt.Errorf("glamour: error writing to writer: %w", err)
	}
	if err := iw.Close(); err != nil {
		return fmt.Errorf("glamour: error closing indent writer: %w", err)
	}
	return nil
}
