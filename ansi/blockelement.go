package ansi

import (
	"bytes"
	"fmt"
	"io"

	"charm.land/lipgloss/v2"
)

// wrapBreakpoints are the characters after which a line can be wrapped.
const wrapBreakpoints = " ,.;-+|"

// BlockElement provides a render buffer for children of a block element.
// After all children have been rendered into it, it applies indentation and
// margins around them and writes everything to the parent rendering buffer.
type BlockElement struct {
	Block   *bytes.Buffer
	Style   StyleBlock
	Margin  bool
	Newline bool

	// reflow is set when newlines in the block are replaced with spaces.
	reflow bool

	// list and item are set for lists and for their items.
	list, item bool

	// items is the number of items that a list has so far.
	items uint
}

// Render renders a BlockElement.
func (e *BlockElement) Render(w io.Writer, ctx RenderContext) error {
	bs := ctx.blockStack
	_, _ = renderText(w, bs.Current().Style.StylePrimitive, e.Style.BlockPrefix)
	if e.list && bs.Current().item {
		flushItem(ctx)
	}
	bs.Push(*e)

	prefix := styleText(bs.Current().Style.StylePrimitive, e.Style.Prefix)
	if e.list {
		// The list does not wrap its block when it finishes.
		prefix = lipgloss.Wrap(prefix, int(bs.Width(ctx)), wrapBreakpoints)
	}
	_, _ = io.WriteString(bs.Current().Block, prefix)
	return nil
}

// Finish finishes rendering a BlockElement.
func (e *BlockElement) Finish(w io.Writer, ctx RenderContext) error {
	bs := ctx.blockStack

	switch {
	case e.list && bs.Parent().item:
		e.finishNestedList(ctx)
	case e.Margin:
		s := bs.Current().Block.String()
		if !e.list { // The items of a list are wrapped already.
			s = lipgloss.Wrap(s, int(bs.Width(ctx)), wrapBreakpoints)
		}

		mw := NewMarginWriter(ctx, w, bs.Current().Style)
		defer mw.Close() //nolint:errcheck
		if _, err := io.WriteString(mw, s); err != nil {
			return fmt.Errorf("glamour: error writing to writer: %w", err)
		}

		if e.Newline {
			if _, err := io.WriteString(mw, "\n"); err != nil {
				return fmt.Errorf("glamour: error writing to writer: %w", err)
			}
		}
	default:
		_, err := bs.Parent().Block.Write(bs.Current().Block.Bytes())
		if err != nil {
			return fmt.Errorf("glamour: error writing to writer: %w", err)
		}
	}

	_, _ = renderText(w, bs.Current().Style.StylePrimitive, e.Style.Suffix)
	_, _ = renderText(w, bs.Parent().Style.StylePrimitive, e.Style.BlockSuffix)

	bs.Current().Block.Reset()
	bs.Pop()
	return nil
}

// finishNestedList writes a list straight to the list around it. Its lines are
// wrapped already, and the outermost list pads them, so that the time a line
// takes does not grow with every list around it.
func (e *BlockElement) finishNestedList(ctx RenderContext) {
	bs := ctx.blockStack
	s := bs.Current().Block.String()
	if e.Newline {
		s += "\n"
	}
	outer := (*bs)[bs.Len()-3].Block
	writeIndented(outer, s, blockIndent(ctx, bs.Current().Style))
}
