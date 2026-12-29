package ansi

import (
	"bytes"
	"fmt"
	"io"
	"regexp"
	"strings"

	xansi "github.com/charmbracelet/x/ansi"
	"github.com/microcosm-cc/bluemonday"
	"github.com/yuin/goldmark/ast"
	"golang.org/x/net/html"

	"charm.land/glamour/v2/internal/controls"
)

// imagePolicy removes all HTML other than images.
var imagePolicy = bluemonday.StrictPolicy().AllowAttrs("src", "alt").OnElements("img")

// htmlPolicy keeps line breaks as well. Without attributes, which can contain a
// tag or the end of one, they are easy to find.
var htmlPolicy = bluemonday.StrictPolicy().AllowAttrs("src", "alt").OnElements("img").AllowElements("br")

// htmlLineBreak matches a <br> tag along with the newlines next to it, as those
// are kept in HTML blocks and would add empty lines.
var htmlLineBreak = regexp.MustCompile(`(?i)([ \t]*\n)?[ \t]*<br/?>([ \t]*\n)?`)

// htmlElement renders the text and the images of a piece of HTML.
type htmlElement struct {
	HTML  string
	Style StylePrimitive
}

// Render renders an htmlElement.
func (e *htmlElement) Render(w io.Writer, ctx RenderContext) error {
	source := htmlLineBreak.ReplaceAllString(htmlPolicy.Sanitize(e.HTML), "\n")
	z := html.NewTokenizer(strings.NewReader(strings.TrimSpace(source)))
	for z.Next() != html.ErrorToken {
		var el ElementRenderer
		// A token has its entities decoded, which can make a command.
		if token := z.Token(); token.Type == html.TextToken {
			el = &literalElement{Token: controls.Remove(token.Data), Style: e.Style}
		} else {
			el = htmlImage(ctx, token)
		}
		if err := el.Render(w, ctx); err != nil {
			return fmt.Errorf("glamour: error rendering HTML: %w", err)
		}
	}
	return nil
}

// htmlImage returns the image of an <img> tag.
func htmlImage(ctx RenderContext, tag html.Token) *ImageElement {
	image := &ImageElement{BaseURL: ctx.options.BaseURL}
	for _, attr := range tag.Attr {
		switch value := controls.Remove(attr.Val); attr.Key {
		case "src":
			image.URL = lineBreaks.Replace(strings.TrimSpace(value))
		case "alt":
			image.Text = strings.Join(strings.Fields(value), " ")
		}
	}
	image.TextOnly = image.URL == ""
	return image
}

// htmlBlockElement renders an HTML block on a line of its own.
type htmlBlockElement struct {
	content ElementRenderer
	newLine *newLineElement
}

// Render renders an htmlBlockElement.
func (e *htmlBlockElement) Render(w io.Writer, ctx RenderContext) error {
	var b bytes.Buffer
	if err := e.content.Render(&b, ctx); err != nil {
		return fmt.Errorf("glamour: error rendering HTML: %w", err)
	}
	indent, err := e.newLine.indent(ctx)
	if err != nil {
		return err
	}
	content := b.String()
	if _, ok := e.content.(*htmlElement); ok {
		content = strings.ReplaceAll(content, "\n", "\n"+indent)
	}

	// A comment shows nothing, and some images start a line themselves.
	if content != "" && content[0] != '\n' {
		var start string
		if onNewLine(ctx) {
			start = indent
		} else if e.newLine.needed(ctx) {
			start = "\n" + indent
		}
		_, _ = renderText(w, ctx.blockStack.Current().Style.StylePrimitive, start)
	}
	if _, err := io.WriteString(w, content); err != nil {
		return fmt.Errorf("glamour: error writing HTML: %w", err)
	}
	return nil
}

// newLineElement starts a new line for node, unless it is at the start of one or
// nothing comes before it in its block.
type newLineElement struct {
	tr     *ANSIRenderer
	node   ast.Node
	source []byte
}

// Render renders a newLineElement.
func (e *newLineElement) Render(w io.Writer, ctx RenderContext) error {
	if !e.needed(ctx) {
		return nil
	}
	indent, err := e.indent(ctx)
	if err != nil {
		return err
	}
	_, err = renderText(w, ctx.blockStack.Current().Style.StylePrimitive, "\n"+indent)
	return err
}

func (e *newLineElement) needed(ctx RenderContext) bool {
	if onNewLine(ctx) {
		return false
	}
	prev := e.node.PreviousSibling()
	for prev != nil && showsNothing(prev, e.source) {
		prev = prev.PreviousSibling()
	}
	return prev != nil // Otherwise only the marker of a list item or a prefix is there.
}

// indent returns what aligns a line with the text of the list item that node is
// in, if any.
func (e *newLineElement) indent(ctx RenderContext) (string, error) {
	item := e.node.Parent()
	if item.Kind() != ast.KindListItem {
		return "", nil
	}
	var marker strings.Builder
	if err := e.tr.NewElement(item, e.source).Renderer.Render(&marker, ctx); err != nil {
		return "", fmt.Errorf("glamour: error rendering list item marker: %w", err)
	}
	return strings.Repeat(" ", xansi.StringWidth(marker.String())), nil
}

// onNewLine reports whether nothing is on the last line of the current block.
func onNewLine(ctx RenderContext) bool {
	written := ctx.blockStack.Current().Block.Bytes()
	return xansi.Strip(string(written[bytes.LastIndexByte(written, '\n')+1:])) == ""
}

// showsNothing reports whether node is a block without any output, such as a
// comment.
func showsNothing(node ast.Node, source []byte) bool {
	if n, ok := node.(*ast.HTMLBlock); ok {
		return strings.TrimSpace(imagePolicy.Sanitize(string(n.Text(source)))) == "" //nolint: staticcheck
	}
	return node.Kind() == ast.KindLinkReferenceDefinition
}
