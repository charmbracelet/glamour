package ansi

import (
	"bytes"
	"fmt"
	"io"
	"net/url"
	"strconv"
	"strings"

	"charm.land/glamour/v2/internal/autolink"
	xansi "github.com/charmbracelet/x/ansi"
	east "github.com/yuin/goldmark-emoji/ast"
	"github.com/yuin/goldmark/ast"
	astext "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/util"
)

type tableLink struct {
	href     string
	title    string
	content  string
	linkType linkType
}

type linkType int

const (
	_ linkType = iota
	linkTypeAuto
	linkTypeImage
	linkTypeRegular
)

// newTableAutoLink returns the footer link for an autolinked URL.
func newTableAutoLink(href string) tableLink {
	content := linkDomain(href)
	if shortned, ok := autolink.Detect(href); ok {
		content = shortned
	} else if content == "" {
		// Addresses such as mailto: have no domain to show.
		content = strings.TrimPrefix(href, "mailto:")
	}
	return tableLink{
		href:     href,
		content:  content,
		linkType: linkTypeAuto,
	}
}

func (e *TableElement) printTableLinks(ctx RenderContext) {
	if !e.shouldPrintTableLinks(ctx) {
		return
	}

	w := ctx.blockStack.Current().Block
	termWidth := int(ctx.blockStack.Width(ctx))

	renderLinkText := func(link tableLink, position, padding int) string {
		token := strings.Repeat(" ", padding)
		style := ctx.options.Styles.LinkText

		switch link.linkType {
		case linkTypeAuto, linkTypeRegular:
			token += fmt.Sprintf("[%d]: %s", position, link.content)
		case linkTypeImage:
			token += link.content
			style = ctx.options.Styles.ImageText
			style.Prefix = fmt.Sprintf("[%d]: %s", position, style.Prefix)
		}

		var b bytes.Buffer
		el := &literalElement{Token: token, Style: style}
		_ = el.Render(io.MultiWriter(w, &b), ctx)
		return b.String()
	}

	renderLinkHref := func(link tableLink, linkText string) {
		href := resolveRelativeURL(ctx.options.BaseURL, link.href)
		hyperlink, resetHyperlink, _ := makeHyperlink(href)

		style := ctx.options.Styles.Link
		if link.linkType == linkTypeImage {
			style = ctx.options.Styles.Image
		}

		linkMaxWidth := max(termWidth-xansi.StringWidth(linkText)-1, 0)
		token := hyperlink + xansi.Truncate(href, linkMaxWidth, "…") + resetHyperlink

		el := &BaseElement{Token: token, Style: style}
		_ = el.Render(w, ctx)
	}

	renderString := func(str string) {
		_, _ = renderText(w, ctx.blockStack.Current().Style.StylePrimitive, str)
	}

	paddingFor := func(total, position int) int {
		totalSize := len(strconv.Itoa(total))
		positionSize := len(strconv.Itoa(position))

		return max(totalSize-positionSize, 0)
	}

	renderList := func(list []tableLink) {
		for i, item := range list {
			position := i + 1
			padding := paddingFor(len(list), position)

			renderString("\n")
			linkText := renderLinkText(item, position, padding)
			renderString(" ")
			renderLinkHref(item, linkText)
		}
	}

	if len(ctx.table.tableLinks.entries) > 0 {
		renderString("\n")
	}
	renderList(ctx.table.tableLinks.entries)

	if len(ctx.table.tableImages.entries) > 0 {
		renderString("\n")
	}
	renderList(ctx.table.tableImages.entries)
}

func (e *TableElement) shouldPrintTableLinks(ctx RenderContext) bool {
	if ctx.options.InlineTableLinks {
		return false
	}
	if len(ctx.table.tableLinks.entries) == 0 && len(ctx.table.tableImages.entries) == 0 {
		return false
	}
	return true
}

func (e *TableElement) collectLinksAndImages(ctx RenderContext) error {
	images := make([]tableLink, 0)
	links := make([]tableLink, 0)

	err := ast.Walk(e.table, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}

		switch n := node.(type) {
		case *ast.AutoLink:
			uri := string(n.URL(e.source))
			// The same prefix the cell gets, so that the two match.
			if n.AutoLinkType == ast.AutoLinkEmail && !strings.HasPrefix(strings.ToLower(uri), "mailto:") {
				uri = "mailto:" + uri
			}
			links = append(links, newTableAutoLink(uri))
		case *ast.Image:
			content, err := nodeContent(node, e.source)
			if err != nil {
				return ast.WalkStop, err
			}
			image := tableLink{
				href:     string(n.Destination),
				title:    string(n.Title),
				content:  string(content),
				linkType: linkTypeImage,
			}
			if image.content == "" {
				image.content = linkDomain(image.href)
			}
			images = append(images, image)
		case *ast.Link:
			content, err := nodeContent(node, e.source)
			if err != nil {
				return ast.WalkStop, err
			}
			link := tableLink{
				href:     string(n.Destination),
				title:    string(n.Title),
				content:  string(content),
				linkType: linkTypeRegular,
			}
			links = append(links, link)
		}

		return ast.WalkContinue, nil
	})
	if err != nil {
		return fmt.Errorf("glamour: error collecting links: %w", err)
	}

	ctx.table.tableImages = indexTableLinks(images)
	ctx.table.tableLinks = indexTableLinks(links)
	return nil
}

func isInsideTable(node ast.Node) bool {
	parent := node.Parent()
	for parent != nil {
		switch parent.Kind() {
		case astext.KindTable, astext.KindTableHeader, astext.KindTableRow, astext.KindTableCell:
			return true
		default:
			parent = parent.Parent()
		}
	}
	return false
}

func nodeContent(node ast.Node, source []byte) ([]byte, error) {
	var builder bytes.Buffer

	var traverse func(node ast.Node) error
	traverse = func(node ast.Node) error {
		for n := node.FirstChild(); n != nil; n = n.NextSibling() {
			if isLineBreakTag(n, source) {
				// The text is shown on one line below the table as well.
				builder.WriteByte(' ')
				continue
			}
			switch nn := n.(type) {
			case *ast.Text:
				text := nn.Segment.Value(source)
				if node.Kind() != ast.KindCodeSpan {
					text = []byte(unescapeEntities(string(util.UnescapePunctuations(text))))
				}
				if _, err := builder.Write(text); err != nil {
					return fmt.Errorf("glamour: error writing text node: %w", err)
				}
				if nn.SoftLineBreak() || nn.HardLineBreak() {
					builder.WriteByte(' ')
				}
			case *ast.AutoLink:
				if _, err := builder.Write(nn.Label(source)); err != nil {
					return fmt.Errorf("glamour: error writing autolink node: %w", err)
				}
			case *east.Emoji:
				builder.WriteString(string(nn.Value.Unicode))
			default:
				if err := traverse(nn); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if err := traverse(node); err != nil {
		return nil, err
	}

	return builder.Bytes(), nil
}

func linkDomain(href string) string {
	if uri, err := url.Parse(href); err == nil {
		return uri.Hostname()
	}
	return "link"
}

// tableLinkIndex keeps footer entries in first-seen order and lets each cell
// find its number without scanning all preceding links.
type tableLinkIndex struct {
	entries []tableLink
	numbers map[tableLink]int
}

func indexTableLinks(links []tableLink) tableLinkIndex {
	if len(links) == 0 {
		return tableLinkIndex{}
	}
	numbers := make(map[tableLink]int, len(links))
	entries := links[:0]
	for _, link := range links {
		if numbers[link] == 0 {
			entries = append(entries, link)
			numbers[link] = len(entries)
		}
	}
	clear(links[len(entries):])
	return tableLinkIndex{entries: entries, numbers: numbers}
}

func (idx tableLinkIndex) withSuffix(link tableLink) string {
	number := idx.numbers[link]
	if number == 0 {
		return link.content
	}
	return fmt.Sprintf("%s[%d]", link.content, number)
}
