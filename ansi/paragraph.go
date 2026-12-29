package ansi

import (
	"bytes"
	"fmt"
	"io"
	"strings"

	"charm.land/lipgloss/v2"
)

// hardLineBreak stands for a hard line break in a paragraph until the other
// newlines have been replaced with spaces.
const hardLineBreak = "\x00"

// A ParagraphElement is used to render individual paragraphs.
type ParagraphElement struct {
	First bool
}

// Render renders a ParagraphElement.
func (e *ParagraphElement) Render(w io.Writer, ctx RenderContext) error {
	bs := ctx.blockStack
	rules := ctx.options.Styles.Paragraph

	if !e.First {
		_, _ = io.WriteString(w, "\n")
	}
	be := BlockElement{
		Block: &bytes.Buffer{},
		Style: cascadeStyle(bs.Current().Style, rules, false),

		reflow: !ctx.options.PreserveNewLines,
	}
	bs.Push(be)

	_, _ = renderText(w, bs.Parent().Style.StylePrimitive, rules.BlockPrefix)
	_, _ = renderText(bs.Current().Block, bs.Current().Style.StylePrimitive, rules.Prefix)
	return nil
}

// Finish finishes rendering a ParagraphElement.
func (e *ParagraphElement) Finish(w io.Writer, ctx RenderContext) error {
	bs := ctx.blockStack
	rules := bs.Current().Style

	mw := NewMarginWriter(ctx, w, rules)
	if len(strings.Trim(bs.Current().Block.String(), " \t\n"+hardLineBreak)) > 0 {
		blk := bs.Current().Block.String()
		if bs.Current().reflow {
			blk = strings.ReplaceAll(blk, "\n", " ")
			blk = strings.ReplaceAll(blk, hardLineBreak, "\n")
		}
		flow := lipgloss.Wrap(blk, int(bs.Width(ctx)), "")

		_, err := io.WriteString(mw, flow)
		if err != nil {
			return fmt.Errorf("glamour: error writing to writer: %w", err)
		}
		_, _ = io.WriteString(mw, "\n")
	}
	if err := mw.Close(); err != nil {
		return fmt.Errorf("glamour: error closing margin writer: %w", err)
	}

	_, _ = renderText(w, bs.Current().Style.StylePrimitive, rules.Suffix)
	_, _ = renderText(w, bs.Parent().Style.StylePrimitive, rules.BlockSuffix)

	bs.Current().Block.Reset()
	bs.Pop()

	// Flush pending image sequences into the parent block so they are
	// rendered in order with the surrounding text.
	if bs.Len() > 0 {
		if err := ctx.flushPendingImages(bs.Current().Block); err != nil {
			return err
		}
	}
	return nil
}
