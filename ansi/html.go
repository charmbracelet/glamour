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

// blockElements are the HTML elements that start on a new line. Their tags
// are kept, without attributes, so that the text of two of them is not run
// together when the tags themselves are dropped.
var blockElements = []string{
	"address", "article", "aside", "blockquote", "caption", "dd", "details",
	"dialog", "div", "dl", "dt", "fieldset", "figcaption", "figure", "footer",
	"form", "h1", "h2", "h3", "h4", "h5", "h6", "header", "hgroup", "hr",
	"legend", "li", "main", "menu", "nav", "ol", "p", "pre", "search",
	"section", "summary", "table", "tbody", "tfoot", "thead", "tr", "ul",
}

// htmlPolicy keeps line breaks as well. Without attributes, which can contain a
// tag or the end of one, they are easy to find.
var htmlPolicy = bluemonday.StrictPolicy().AllowAttrs("src", "alt").OnElements("img").AllowElements(append([]string{"br", "td", "th"}, blockElements...)...)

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
	// A block element only breaks the line between two pieces of content, so
	// that the tags around a lone paragraph add no empty lines.
	var written, pendingBreak, pendingSpace, atLineStart, afterSpace bool
	for z.Next() != html.ErrorToken {
		token := z.Token()
		if token.Type != html.TextToken && token.Data != "img" {
			// A table cell follows the one before it on the same line.
			if token.Data == "td" || token.Data == "th" {
				pendingSpace = true
			} else {
				pendingBreak = true
			}
			continue
		}
		var el ElementRenderer
		// A token has its entities decoded, which can make a command.
		if token.Type == html.TextToken {
			data := token.Data
			if !written && (pendingBreak || pendingSpace) {
				// The whitespace after an opening block tag is not content.
				data = strings.TrimLeft(data, " \t\r\n")
			}
			el = &literalElement{Token: controls.Remove(data), Style: e.Style}
		} else {
			el = htmlImage(ctx, token)
		}
		var b bytes.Buffer
		if err := el.Render(&b, ctx); err != nil {
			return fmt.Errorf("glamour: error rendering HTML: %w", err)
		}
		text := xansi.Strip(b.String())
		if strings.TrimSpace(text) == "" {
			// The whitespace between two block elements is the break itself.
			if pendingBreak || pendingSpace {
				continue
			}
		} else {
			separator := ""
			if written && !atLineStart {
				switch {
				case pendingBreak:
					separator = "\n"
				case pendingSpace && !afterSpace:
					separator = " "
				}
			}
			if _, err := io.WriteString(w, separator); err != nil {
				return fmt.Errorf("glamour: error rendering HTML: %w", err)
			}
			pendingBreak, pendingSpace = false, false
			written = true
		}
		if text != "" {
			atLineStart = strings.HasSuffix(strings.TrimRight(text, " \t"), "\n")
			afterSpace = strings.HasSuffix(text, " ") || strings.HasSuffix(text, "\t")
		}
		if _, err := b.WriteTo(w); err != nil {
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

	// A comment shows nothing, and some images start a line themselves.
	if b.Len() > 0 && b.Bytes()[0] != '\n' {
		if err := e.newLine.Render(w, ctx); err != nil {
			return err
		}
	}
	if _, err := b.WriteTo(w); err != nil {
		return fmt.Errorf("glamour: error writing HTML: %w", err)
	}
	return nil
}

// newLineElement starts a new line for node, unless it is at the start of one or
// nothing comes before it in its block.
type newLineElement struct {
	node   ast.Node
	source []byte
}

// Render renders a newLineElement.
func (e *newLineElement) Render(w io.Writer, ctx RenderContext) error {
	if !e.needed(ctx) {
		return nil
	}
	_, err := renderText(w, ctx.blockStack.Current().Style.StylePrimitive, "\n")
	return err
}

func (e *newLineElement) needed(ctx RenderContext) bool {
	if onNewLine(ctx) {
		return false
	}
	// Otherwise only the marker of a list item or a prefix is there.
	return followsShown(e.node, e.source)
}

// followsShown reports whether a block before node, in the same parent, is
// shown.
func followsShown(node ast.Node, source []byte) bool {
	prev := node.PreviousSibling()
	for prev != nil && showsNothing(prev, source) {
		prev = prev.PreviousSibling()
	}
	return prev != nil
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
