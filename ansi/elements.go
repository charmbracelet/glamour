package ansi

import (
	"bytes"
	"fmt"
	"io"
	"regexp"
	"strings"

	east "github.com/yuin/goldmark-emoji/ast"
	"github.com/yuin/goldmark/ast"
	astext "github.com/yuin/goldmark/extension/ast"
)

var lineBreakTag = regexp.MustCompile(`(?i)^<br(\s(?s:.*))?/?>$`)

// isLineBreakTag reports whether node is a <br> tag.
func isLineBreakTag(node ast.Node, source []byte) bool {
	raw, ok := node.(*ast.RawHTML)
	return ok && lineBreakTag.Match(raw.Segments.Value(source))
}

// startsLine reports whether only spaces come between node and a <br> tag
// before it. The parser can split those over several nodes.
func startsLine(node ast.Node, source []byte) bool {
	prev := node.PreviousSibling()
	for prev != nil {
		text, ok := prev.(*ast.Text)
		if !ok || strings.Trim(string(text.Segment.Value(source)), " ") != "" {
			break
		}
		prev = prev.PreviousSibling()
	}
	return isLineBreakTag(prev, source)
}

// endsBlock reports whether nothing is shown after node in its block.
func endsBlock(node ast.Node, source []byte) bool {
	for ; node != nil && node.Type() == ast.TypeInline; node = node.Parent() {
		for next := node.NextSibling(); next != nil; next = next.NextSibling() {
			var shown string
			switch n := next.(type) {
			case *ast.Text:
				shown = string(n.Segment.Value(source))
			case *ast.RawHTML:
				if isLineBreakTag(n, source) {
					return false
				}
				shown = imagePolicy.Sanitize(string(n.Segments.Value(source)))
			default:
				return false
			}
			if strings.TrimSpace(shown) != "" {
				return false
			}
		}
	}
	return true
}

// isInsideHeading reports whether node is rendered within a heading.
func isInsideHeading(node ast.Node) bool {
	for n := node.Parent(); n != nil; n = n.Parent() {
		if n.Kind() == ast.KindHeading {
			return true
		}
	}
	return false
}

// A lineBreakElement renders a <br> tag.
type lineBreakElement struct{}

// Render renders a lineBreakElement.
func (lineBreakElement) Render(w io.Writer, ctx RenderContext) error {
	s := "\n"
	if ctx.blockStack.Current().reflow {
		s = hardLineBreak
	}
	if _, err := io.WriteString(w, s); err != nil {
		return fmt.Errorf("glamour: error writing line break: %w", err)
	}
	return nil
}

// ElementRenderer is called when entering a markdown node.
type ElementRenderer interface {
	Render(w io.Writer, ctx RenderContext) error
}

// StyleOverriderElementRenderer is called when entering a markdown node with a specific style.
type StyleOverriderElementRenderer interface {
	StyleOverrideRender(w io.Writer, ctx RenderContext, style StylePrimitive) error
}

// ElementFinisher is called when leaving a markdown node.
type ElementFinisher interface {
	Finish(w io.Writer, ctx RenderContext) error
}

// An Element is used to instruct the renderer how to handle individual markdown
// nodes.
type Element struct {
	Entering string
	Exiting  string
	Renderer ElementRenderer
	Finisher ElementFinisher
}

// NewElement returns the appropriate render Element for a given node.
func (tr *ANSIRenderer) NewElement(node ast.Node, source []byte) Element {
	ctx := tr.context

	switch node.Kind() {
	// Document
	case ast.KindDocument:
		e := &BlockElement{
			Block:  &bytes.Buffer{},
			Style:  ctx.options.Styles.Document,
			Margin: true,
		}
		return Element{
			Renderer: e,
			Finisher: e,
		}

	// Heading
	case ast.KindHeading:
		n := node.(*ast.Heading)
		he := &HeadingElement{
			Level: n.Level,
			First: isFirst(node),
		}
		return Element{
			Exiting:  "",
			Renderer: he,
			Finisher: he,
		}

	// Paragraph
	case ast.KindParagraph:
		if node.Parent() != nil {
			kind := node.Parent().Kind()
			if kind == ast.KindListItem {
				if isFirst(node) {
					return Element{}
				}
				return Element{Entering: "\n"}
			}
		}
		return Element{
			Renderer: &ParagraphElement{
				First: isFirst(node),
			},
			Finisher: &ParagraphElement{},
		}

	// Blockquote
	case ast.KindBlockquote:
		e := &BlockElement{
			Block:  &bytes.Buffer{},
			Style:  cascadeStyle(ctx.blockStack.Current().Style, ctx.options.Styles.BlockQuote, false),
			Margin: true,
		}
		return Element{
			Entering: "\n",
			Renderer: e,
			Finisher: e,
		}

	// Lists
	case ast.KindList:
		s := ctx.options.Styles.List.StyleBlock
		if s.Indent == nil {
			var i uint
			s.Indent = &i
		}
		n := node.Parent()
		for n != nil {
			if n.Kind() == ast.KindList {
				i := ctx.options.Styles.List.LevelIndent
				s.Indent = &i
				break
			}
			n = n.Parent()
		}

		// A nested list that is the last item of its parent list item would
		// otherwise emit a trailing blank line for each level of nesting,
		// accumulating extra blank lines after deeply nested items (#102).
		newline := true
		if p := node.Parent(); p != nil && p.Kind() == ast.KindListItem && p.NextSibling() == nil && node.NextSibling() == nil {
			newline = false
		}

		e := &BlockElement{
			Block:   &bytes.Buffer{},
			Style:   cascadeStyle(ctx.blockStack.Current().Style, s, false),
			Margin:  true,
			Newline: newline,

			list: true,
		}
		return Element{
			Entering: "\n",
			Renderer: e,
			Finisher: e,
		}

	case ast.KindListItem:
		list := node.Parent().(*ast.List)
		var e uint
		if list.IsOrdered() {
			e = uint(list.Start) + ctx.blockStack.Current().items
		}

		post := "\n"
		if (node.LastChild() != nil && node.LastChild().Kind() == ast.KindList) ||
			node.NextSibling() == nil {
			post = ""
		}

		item := &listItemElement{
			marker: &ItemElement{
				IsOrdered:   list.IsOrdered(),
				Enumeration: e,
			},
		}
		if node.FirstChild() != nil &&
			node.FirstChild().FirstChild() != nil &&
			node.FirstChild().FirstChild().Kind() == astext.KindTaskCheckBox {
			nc := node.FirstChild().FirstChild().(*astext.TaskCheckBox)
			task := &TaskElement{Checked: nc.IsChecked}
			if list.IsOrdered() {
				item.marker = &CompoundElement{Elements: []ElementRenderer{item.marker, task}}
			} else {
				item.marker = task
			}
		}

		return Element{
			Exiting:  post,
			Renderer: item,
			Finisher: item,
		}

	// Text Elements
	case ast.KindText:
		n := node.(*ast.Text)
		// Decode first, as that would replace the mark of a hard line break.
		s := unescapeEntities(string(n.Segment.Value(source)))
		afterBreak := startsLine(n, source)
		if afterBreak {
			s = strings.TrimLeft(s, " ") // It would indent the new line.
		}

		switch {
		case n.HardLineBreak() && ctx.blockStack.Current().reflow:
			s += hardLineBreak
		case n.HardLineBreak():
			s += "\n"
		case n.SoftLineBreak() && (!afterBreak || s != ""):
			// A soft line break is a space unless newlines are preserved.
			// Paragraphs do this when they finish, but list item text is
			// rendered without a paragraph element, so do it here.
			if ctx.options.PreserveNewLines {
				s += "\n"
			} else {
				s += " "
			}
		}
		return Element{
			Renderer: &BaseElement{
				Token: s,
				Style: ctx.options.Styles.Text,
			},
		}

	case ast.KindEmphasis:
		n := node.(*ast.Emphasis)
		var children []ElementRenderer
		nn := n.FirstChild()
		for nn != nil {
			children = append(children, tr.NewElement(nn, source).Renderer)
			nn = nn.NextSibling()
		}
		return Element{
			Renderer: &EmphasisElement{
				Level:    n.Level,
				Children: children,
			},
		}

	case astext.KindStrikethrough:
		return Element{
			Renderer: &strikethroughElement{
				node:   node,
				source: source,
			},
		}

	case ast.KindThematicBreak:
		return Element{
			Entering: "",
			Exiting:  "",
			Renderer: &BaseElement{
				Style: ctx.options.Styles.HorizontalRule,
			},
		}

	// Links
	case ast.KindLink:
		n := node.(*ast.Link)
		isFooterLinks := !ctx.options.InlineTableLinks && isInsideTable(node)

		var children []ElementRenderer
		content, err := nodeContent(node, source)

		if isFooterLinks && err == nil {
			text := string(content)
			tl := tableLink{
				content:  text,
				href:     string(n.Destination),
				title:    string(n.Title),
				linkType: linkTypeRegular,
			}
			text = linkWithSuffix(tl, ctx.table.tableLinks)
			children = []ElementRenderer{&literalElement{Token: text}}
		} else {
			nn := n.FirstChild()
			for nn != nil {
				children = append(children, tr.NewElement(nn, source).Renderer)
				nn = nn.NextSibling()
			}
		}

		return Element{
			Renderer: &LinkElement{
				BaseURL:   ctx.options.BaseURL,
				URL:       string(n.Destination),
				Children:  children,
				SkipHref:  isFooterLinks,
				SkipStyle: isInsideHeading(node),
			},
		}
	case ast.KindAutoLink:
		n := node.(*ast.AutoLink)
		u := string(n.URL(source))
		isFooterLinks := !ctx.options.InlineTableLinks && isInsideTable(node)

		var children []ElementRenderer
		nn := n.FirstChild()
		for nn != nil {
			children = append(children, tr.NewElement(nn, source).Renderer)
			nn = nn.NextSibling()
		}

		if len(children) == 0 {
			children = append(children, &BaseElement{Token: u})
		}

		if n.AutoLinkType == ast.AutoLinkEmail && !strings.HasPrefix(strings.ToLower(u), "mailto:") {
			u = "mailto:" + u
		}

		var renderer ElementRenderer
		if isFooterLinks {
			text := linkWithSuffix(newTableAutoLink(u), ctx.table.tableLinks)

			renderer = &LinkElement{
				Children:  []ElementRenderer{&literalElement{Token: text}},
				URL:       u,
				SkipHref:  true,
				SkipStyle: isInsideHeading(node),
			}
		} else {
			isEmail := n.AutoLinkType == ast.AutoLinkEmail
			renderer = &LinkElement{
				Children:  children,
				URL:       u,
				SkipText:  !isEmail, // For non-email links, skip text (show only href)
				SkipHref:  isEmail,  // For email links, skip href (hide mailto: URL)
				SkipStyle: isInsideHeading(node),
			}
		}
		return Element{Renderer: renderer}

	// Images
	case ast.KindImage:
		n := node.(*ast.Image)
		content, err := nodeContent(node, source)
		if err != nil {
			content = n.Text(source) //nolint: staticcheck
		}
		text := string(content)
		isFooterLinks := !ctx.options.InlineTableLinks && isInsideTable(node)

		if isFooterLinks {
			if text == "" {
				text = linkDomain(string(n.Destination))
			}
			tl := tableLink{
				title:    string(n.Title),
				content:  text,
				href:     string(n.Destination),
				linkType: linkTypeImage,
			}
			text = linkWithSuffix(tl, ctx.table.tableImages)
		}

		return Element{
			Renderer: &ImageElement{
				Text:     text,
				BaseURL:  ctx.options.BaseURL,
				URL:      string(n.Destination),
				TextOnly: isFooterLinks,
			},
		}

	// Code
	case ast.KindFencedCodeBlock:
		n := node.(*ast.FencedCodeBlock)
		l := n.Lines().Len()
		// Repeated string concatenation copies the accumulated body each time.
		// A Builder keeps code extraction linear in the total number of bytes.
		var code strings.Builder
		for i := 0; i < l; i++ {
			line := n.Lines().At(i)
			code.Write(line.Value(source))
		}
		s := code.String()
		return Element{
			Entering: "\n",
			Renderer: &CodeBlockElement{
				Code:     s,
				Language: string(n.Language(source)),
			},
		}

	case ast.KindCodeBlock:
		n := node.(*ast.CodeBlock)
		l := n.Lines().Len()
		var code strings.Builder
		for i := 0; i < l; i++ {
			line := n.Lines().At(i)
			code.Write(line.Value(source))
		}
		s := code.String()
		return Element{
			Entering: "\n",
			Renderer: &CodeBlockElement{
				Code: s,
			},
		}

	case ast.KindCodeSpan:
		n := node.(*ast.CodeSpan)
		s := string(n.Text(source)) //nolint: staticcheck
		return Element{
			Renderer: &CodeSpanElement{
				Text:  s,
				Style: cascadeStyle(ctx.blockStack.Current().Style, ctx.options.Styles.Code, false).StylePrimitive,
			},
		}

	// Tables
	case astext.KindTable:
		table := node.(*astext.Table)
		te := &TableElement{
			table:  table,
			source: source,
		}
		return Element{
			Entering: "\n",
			Exiting:  "\n",
			Renderer: te,
			Finisher: te,
		}

	case astext.KindTableCell:
		n := node.(*astext.TableCell)
		var children []ElementRenderer
		nn := n.FirstChild()
		for nn != nil {
			children = append(children, tr.NewElement(nn, source).Renderer)
			nn = nn.NextSibling()
		}

		r := &TableCellElement{
			Children: children,
			Head:     node.Parent().Kind() == astext.KindTableHeader,
		}
		return Element{
			Renderer: r,
		}

	case astext.KindTableHeader:
		return Element{
			Finisher: &TableHeadElement{},
		}
	case astext.KindTableRow:
		return Element{
			Finisher: &TableRowElement{},
		}

	// HTML Elements
	case ast.KindHTMLBlock:
		n := node.(*ast.HTMLBlock)
		if ctx.options.ImageProtocol != ImageProtocolNone {
			if el := parseHTMLImages(ctx, string(n.Text(source))); el != nil { //nolint: staticcheck
				return Element{Renderer: &htmlBlockElement{content: el, newLine: &newLineElement{node: node, source: source}}}
			}
		}
		return Element{
			Renderer: &htmlBlockElement{
				content: &htmlElement{
					HTML:  string(n.Text(source)), //nolint: staticcheck
					Style: ctx.options.Styles.HTMLBlock.StylePrimitive,
				},
				newLine: &newLineElement{node: node, source: source},
			},
		}
	case ast.KindRawHTML:
		n := node.(*ast.RawHTML)
		if isLineBreakTag(n, source) {
			if !isInsideTable(n) && endsBlock(n, source) {
				return Element{} // It would add an empty line.
			}
			return Element{Renderer: lineBreakElement{}}
		}
		if ctx.options.ImageProtocol != ImageProtocolNone {
			if el := parseHTMLImages(ctx, string(n.Text(source))); el != nil { //nolint: staticcheck
				return Element{Renderer: el}
			}
		}
		return Element{
			Renderer: &htmlElement{
				HTML:  string(n.Text(source)), //nolint: staticcheck
				Style: ctx.options.Styles.HTMLSpan.StylePrimitive,
			},
		}

	// Definition Lists
	case astext.KindDefinitionList:
		e := &BlockElement{
			Block:   &bytes.Buffer{},
			Style:   cascadeStyle(ctx.blockStack.Current().Style, ctx.options.Styles.DefinitionList, false),
			Margin:  true,
			Newline: true,
		}
		var entering string
		if ctx.blockStack.Current().item && !onNewLine(ctx) {
			// Its first line is padded, and would follow the item's text.
			entering = "\n"
		}
		return Element{
			Entering: entering,
			Renderer: e,
			Finisher: e,
		}

	case astext.KindDefinitionTerm:
		entering := "\n"
		if item := ctx.blockStack.Parent(); node.PreviousSibling() == nil && item.item &&
			(item.Block.Len() > 0 || followsShown(node.Parent(), source)) {
			entering = "" // The list is on a new line already.
		}
		return Element{
			Entering: entering,
			Renderer: &BaseElement{
				Style: ctx.options.Styles.DefinitionTerm,
			},
		}

	case astext.KindDefinitionDescription:
		return Element{
			Exiting: "\n",
			Renderer: &BaseElement{
				Style: ctx.options.Styles.DefinitionDescription,
			},
		}

	// Handled by parents
	case astext.KindTaskCheckBox:
		// handled by KindListItem
		return Element{}
	case ast.KindTextBlock:
		return Element{Renderer: &newLineElement{node: node, source: source}}

	case east.KindEmoji:
		n := node.(*east.Emoji)
		return Element{
			Renderer: &BaseElement{
				Token: string(n.Value.Unicode),
			},
		}

	// Unknown case
	default:
		fmt.Println("Warning: unhandled element", node.Kind().String())
		return Element{}
	}
}
