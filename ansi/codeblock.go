package ansi

import (
	"fmt"
	"io"
	"slices"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/alecthomas/chroma/v3"
	"github.com/alecthomas/chroma/v3/formatters"
	"github.com/alecthomas/chroma/v3/lexers"
	"github.com/alecthomas/chroma/v3/styles"
)

const (
	// The name given to the chroma style built from a style's own chroma
	// section. It is not registered, so it is not looked up by name.
	chromaStyleTheme = "charm"

	// The chroma formatter name used for rendering.
	chromaFormatter = "terminal256"
)

// A CodeBlockElement is used to render code blocks.
type CodeBlockElement struct {
	Code     string
	Language string
}

func chromaStyle(style StylePrimitive) string {
	var s string

	if style.Color != nil {
		s = *style.Color
	}
	if style.BackgroundColor != nil {
		if s != "" {
			s += " "
		}
		s += "bg:" + *style.BackgroundColor
	}
	if style.Italic != nil && *style.Italic {
		if s != "" {
			s += " "
		}
		s += "italic"
	}
	if style.Bold != nil && *style.Bold {
		if s != "" {
			s += " "
		}
		s += "bold"
	}
	if style.Underline != nil && *style.Underline {
		if s != "" {
			s += " "
		}
		s += "underline"
	}

	return s
}

// Render renders a CodeBlockElement.
func (e *CodeBlockElement) Render(w io.Writer, ctx RenderContext) error {
	bs := ctx.blockStack

	var indentation uint
	var margin uint
	formatter := chromaFormatter
	rules := ctx.options.Styles.CodeBlock
	if rules.Indent != nil {
		indentation = *rules.Indent
	}
	if rules.Margin != nil {
		margin = *rules.Margin
	}
	if len(ctx.options.ChromaFormatter) > 0 {
		formatter = ctx.options.ChromaFormatter
	}

	var style *chroma.Style
	if rules.Chroma != nil {
		// Build the style for this render. Registering it under a fixed
		// name would keep the first style built in the process.
		var err error
		style, err = chroma.NewStyle(chromaStyleTheme,
			chroma.StyleEntries{
				chroma.Text:                chromaStyle(rules.Chroma.Text),
				chroma.Error:               chromaStyle(rules.Chroma.Error),
				chroma.Comment:             chromaStyle(rules.Chroma.Comment),
				chroma.CommentPreproc:      chromaStyle(rules.Chroma.CommentPreproc),
				chroma.Keyword:             chromaStyle(rules.Chroma.Keyword),
				chroma.KeywordReserved:     chromaStyle(rules.Chroma.KeywordReserved),
				chroma.KeywordNamespace:    chromaStyle(rules.Chroma.KeywordNamespace),
				chroma.KeywordType:         chromaStyle(rules.Chroma.KeywordType),
				chroma.Operator:            chromaStyle(rules.Chroma.Operator),
				chroma.Punctuation:         chromaStyle(rules.Chroma.Punctuation),
				chroma.Name:                chromaStyle(rules.Chroma.Name),
				chroma.NameBuiltin:         chromaStyle(rules.Chroma.NameBuiltin),
				chroma.NameTag:             chromaStyle(rules.Chroma.NameTag),
				chroma.NameAttribute:       chromaStyle(rules.Chroma.NameAttribute),
				chroma.NameClass:           chromaStyle(rules.Chroma.NameClass),
				chroma.NameConstant:        chromaStyle(rules.Chroma.NameConstant),
				chroma.NameDecorator:       chromaStyle(rules.Chroma.NameDecorator),
				chroma.NameException:       chromaStyle(rules.Chroma.NameException),
				chroma.NameFunction:        chromaStyle(rules.Chroma.NameFunction),
				chroma.NameOther:           chromaStyle(rules.Chroma.NameOther),
				chroma.Literal:             chromaStyle(rules.Chroma.Literal),
				chroma.LiteralNumber:       chromaStyle(rules.Chroma.LiteralNumber),
				chroma.LiteralDate:         chromaStyle(rules.Chroma.LiteralDate),
				chroma.LiteralString:       chromaStyle(rules.Chroma.LiteralString),
				chroma.LiteralStringEscape: chromaStyle(rules.Chroma.LiteralStringEscape),
				chroma.GenericDeleted:      chromaStyle(rules.Chroma.GenericDeleted),
				chroma.GenericEmph:         chromaStyle(rules.Chroma.GenericEmph),
				chroma.GenericInserted:     chromaStyle(rules.Chroma.GenericInserted),
				chroma.GenericStrong:       chromaStyle(rules.Chroma.GenericStrong),
				chroma.GenericSubheading:   chromaStyle(rules.Chroma.GenericSubheading),
				chroma.Background:          chromaStyle(rules.Chroma.Background),
			})
		if err != nil {
			return fmt.Errorf("glamour: error building chroma style: %w", err)
		}
	} else if len(rules.Theme) > 0 {
		style = styles.Get(rules.Theme)
	}

	var code strings.Builder
	if style != nil {
		_, _ = renderText(&code, bs.Current().Style.StylePrimitive, rules.BlockPrefix)
		if err := highlight(&code, e.Code, e.Language, formatter, style); err != nil {
			return fmt.Errorf("glamour: error highlighting code: %w", err)
		}
		_, _ = renderText(&code, bs.Current().Style.StylePrimitive, rules.BlockSuffix)
	} else {
		// fallback rendering
		el := &literalElement{
			Token: e.Code,
			Style: rules.StylePrimitive,
		}
		if err := el.Render(&code, ctx); err != nil {
			return err
		}
	}

	parent := bs.Current().Style.StylePrimitive
	blanks := int(indentation + margin)
	var tokens string
	if rules.IndentToken != nil {
		// As in blockIndent, the token replaces the indent, not the margin.
		blanks = int(margin)
		tokens = strings.Repeat(styleText(parent, *rules.IndentToken), int(indentation))
	}
	if item := bs.Current(); item.item {
		// The text of the item is indented by the width of its marker.
		blanks = max(0, blanks-int(*item.Style.Indent))
	}
	indent := styledBlanks(parent, blanks, bs.depth()) + tokens
	iw := newIndentRunWriter(w, w, indent)
	defer iw.Close() //nolint:errcheck
	if _, err := io.WriteString(iw, wrapCode(code.String(), int(bs.Width(ctx))-lipgloss.Width(indent))); err != nil {
		return fmt.Errorf("glamour: error writing code: %w", err)
	}
	return nil
}

// wrapCode wraps lines wider than width, so that the enclosing block does not
// wrap them after they are indented, which would leave the rest of the line
// without its indentation.
func wrapCode(code string, width int) string {
	// Wrap counts a tab as one cell, and Width does not count it.
	if width <= 0 || lipgloss.Width(strings.ReplaceAll(code, "\t", " ")) <= width {
		return code
	}
	return lipgloss.Wrap(code, width, wrapBreakpoints)
}

// highlight writes code to w, colored with style. It chooses the lexer and
// the formatter as quick.Highlight does, but takes the style itself rather
// than the name of a registered one. Code that the lexer cannot handle is
// written as plain text, so that it does not cost the rest of the document.
func highlight(w io.Writer, code, language, formatter string, style *chroma.Style) error {
	l := lexers.Get(language)
	if l == nil {
		l = lexers.Analyse(code)
	}
	if l == nil {
		l = lexers.Fallback
	}

	f := formatters.Get(formatter)
	if f == nil {
		f = formatters.Fallback
	}

	tokens, err := tokenise(l, code)
	if err != nil {
		if tokens, err = tokenise(lexers.Fallback, code); err != nil {
			return err
		}
	}
	if err := f.Format(w, style, slices.Values(tokens)); err != nil {
		return fmt.Errorf("glamour: error formatting code: %w", err)
	}
	return nil
}

// tokenise runs the lexer to its end, as it can panic part way.
func tokenise(l chroma.Lexer, code string) (tokens []chroma.Token, err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("glamour: error tokenizing code: %v", p)
		}
	}()
	it, err := chroma.Coalesce(l).Tokenise(code)
	if err != nil {
		return nil, fmt.Errorf("glamour: error tokenizing code: %w", err)
	}
	return slices.Collect(it), nil
}
