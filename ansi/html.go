package ansi

import (
	"fmt"
	"io"
	"regexp"
	"strings"

	"github.com/microcosm-cc/bluemonday"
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
