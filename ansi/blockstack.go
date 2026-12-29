package ansi

import (
	"bytes"

	"github.com/charmbracelet/x/ansi"
)

// BlockStack is a stack of block elements, used to calculate the current
// indentation & margin level during the rendering process.
type BlockStack []BlockElement

// Len returns the length of the stack.
func (s *BlockStack) Len() int {
	return len(*s)
}

// depth returns how many blocks wrap a line of the current one, at most. A list
// and its items count as one, and a list right inside an item does not count,
// as the item does not wrap it again.
func (s BlockStack) depth() int {
	var n int
	for i, v := range s {
		if !v.item && (i == 0 || !s.besideMarker(i-1)) {
			n++
		}
	}
	return n
}

// besideMarker reports whether block i is a list item with a list in it. That
// list is indented from the marker of the item rather than from its text.
func (s BlockStack) besideMarker(i int) bool {
	return s[i].item && i+1 < len(s) && s[i+1].list
}

// Push appends an item to the stack.
func (s *BlockStack) Push(e BlockElement) {
	*s = append(*s, e)
}

// Pop removes the last item on the stack.
func (s *BlockStack) Pop() {
	stack := *s
	if len(stack) == 0 {
		return
	}

	stack = stack[0 : len(stack)-1]
	*s = stack
}

// Indent returns the current indentation level of all elements in the stack.
func (s BlockStack) Indent() uint {
	var i uint

	for n, v := range s {
		if v.Style.Indent == nil || s.besideMarker(n) {
			continue
		}
		i += *v.Style.Indent
	}

	return i
}

// Margin returns the current margin level of all elements in the stack.
func (s BlockStack) Margin() uint {
	var i uint

	for _, v := range s {
		if v.Style.Margin == nil {
			continue
		}
		i += *v.Style.Margin
	}

	return i
}

// Width returns the available rendering width, or 0 if there is none left.
func (s BlockStack) Width(ctx RenderContext) uint {
	width, _ := s.widths(ctx)
	return width
}

// widths returns the available rendering width, and that of the innermost
// block that has any left. A block without room is not indented, so its lines
// have the width of that block.
func (s BlockStack) widths(ctx RenderContext) (width, usable uint) {
	left := ctx.options.WordWrap
	usable = uint(max(0, left))
	for i, v := range s {
		var indent, margin int
		if v.Style.Indent != nil && !s.besideMarker(i) {
			indent = int(*v.Style.Indent)
		}
		if v.Style.Margin != nil {
			margin = int(*v.Style.Margin)
		}
		token := 1
		if v.Style.IndentToken != nil {
			token = ansi.StringWidth(*v.Style.IndentToken)
		}
		left -= indent*token + margin*2
		if left > 0 {
			usable = uint(left)
		} else if v.item {
			usable -= min(usable, uint(indent)) // Its lines are indented still.
		}
	}
	return uint(max(0, left)), usable
}

// Parent returns the current BlockElement's parent.
func (s BlockStack) Parent() BlockElement {
	if len(s) == 1 {
		return BlockElement{
			Block: &bytes.Buffer{},
		}
	}

	return s[len(s)-2]
}

// Current returns the current BlockElement.
func (s BlockStack) Current() BlockElement {
	if len(s) == 0 {
		return BlockElement{
			Block: &bytes.Buffer{},
		}
	}

	return s[len(s)-1]
}

// With returns a StylePrimitive that inherits the current BlockElement's style.
func (s BlockStack) With(child StylePrimitive) StylePrimitive {
	sb := StyleBlock{}
	sb.StylePrimitive = child
	return cascadeStyle(s.Current().Style, sb, false).StylePrimitive
}
