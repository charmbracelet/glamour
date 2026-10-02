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

type itemMarkerRenderer interface {
	renderMarker(w io.Writer, ctx RenderContext) error
}

// An ItemElement is used to render items inside a list.
type ItemElement struct {
	IsOrdered   bool
	Enumeration uint
	IsTask      bool
	TaskChecked bool
}

// Render renders an ItemElement.
func (e *ItemElement) Render(w io.Writer, ctx RenderContext) error {
	bs := ctx.blockStack
	st := bs.Current().Style
	st.Indent = nil
	st.Margin = nil
	be := BlockElement{
		Block:    &bytes.Buffer{},
		Style:    st,
		listItem: true,
	}
	bs.Push(be)
	return nil
}

func (e *ItemElement) renderMarker(w io.Writer, ctx RenderContext) error {
	var el *BaseElement
	if e.IsTask {
		pre := ctx.options.Styles.Task.Unticked
		if e.TaskChecked {
			pre = ctx.options.Styles.Task.Ticked
		}
		el = &BaseElement{
			Prefix: pre,
			Style:  ctx.options.Styles.Task.StylePrimitive,
		}
	} else if e.IsOrdered {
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

// Finish finishes rendering an ItemElement.
func (e *ItemElement) Finish(w io.Writer, ctx RenderContext) error {
	bs := ctx.blockStack
	content := bs.Current().Block.String()
	bs.Current().Block.Reset()
	bs.Pop()

	var buf bytes.Buffer
	if err := e.renderMarker(&buf, ctx); err != nil {
		return err
	}
	prefix := buf.String()
	prefixWidth := xansi.StringWidth(prefix)

	if len(content) == 0 {
		_, err := io.WriteString(w, prefix)
		return err
	}

	width := int(bs.Width(ctx))
	hangingIndent := strings.Repeat(" ", prefixWidth)

	wrapWidth := width - prefixWidth
	if wrapWidth <= 0 {
		wrapWidth = 1
	}

	// Close and reopen active ANSI styles across newlines before splitting lines.
	// Nested blocks (e.g. nested lists) already have indentation and formatting applied.
	if strings.Contains(content, "\n") {
		content = lipgloss.Wrap(content, len(content)+1, "")
	}
	lines := strings.Split(content, "\n")
	var out strings.Builder
	firstLine := true

	for i := 0; i < len(lines); i++ {
		line := lines[i]
		// An empty trailing element from a trailing newline
		if i == len(lines)-1 && len(line) == 0 {
			break
		}

		// If this is a nested block (already indented by child margin writer)
		if !firstLine && len(line) > 0 && strings.HasPrefix(xansi.Strip(line), " ") {
			out.WriteString("\n")
			out.WriteString(line)
			continue
		}

		// Wrap the text line
		var flow string
		if width > 0 {
			flow = lipgloss.Wrap(line, wrapWidth, wrapBreakpoints)
		} else {
			flow = line
		}

		wrappedLines := strings.Split(flow, "\n")
		for j, wl := range wrappedLines {
			if firstLine && j == 0 {
				out.WriteString(prefix)
				out.WriteString(wl)
				firstLine = false
			} else {
				out.WriteString("\n")
				if len(wl) > 0 {
					out.WriteString(hangingIndent)
					out.WriteString(wl)
				}
			}
		}
	}

	if strings.HasSuffix(content, "\n") && !strings.HasSuffix(out.String(), "\n") {
		out.WriteString("\n")
	}

	_, err := io.WriteString(w, out.String())
	return err
}

// An itemParagraphElement starts a later paragraph of a list item on its own
// line, below the text of the first.
type itemParagraphElement struct {
	marker func() ElementRenderer
}

// Render renders an itemParagraphElement.
func (e *itemParagraphElement) Render(w io.Writer, ctx RenderContext) error {
	var marker strings.Builder
	r := e.marker()
	var err error
	if mr, ok := r.(itemMarkerRenderer); ok {
		err = mr.renderMarker(&marker, ctx)
	} else {
		err = r.Render(&marker, ctx)
	}
	if err != nil {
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
