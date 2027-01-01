package ansi

import "io"

// A CodeSpanElement is used to render codespan.
type CodeSpanElement struct {
	Text  string
	Style StylePrimitive
}

// Render renders a CodeSpanElement.
func (e *CodeSpanElement) Render(w io.Writer, _ RenderContext) error {
	_, _ = renderText(w, e.Style, e.Style.Prefix+e.Text+e.Style.Suffix)
	return nil
}

type highlightedSpan struct {
	CodeSpanElement
	language string
}

func (e *highlightedSpan) Render(w io.Writer, ctx RenderContext) error {
	style, err := syntaxStyle(ctx.options.Styles.CodeBlock)
	if err != nil {
		return err
	}
	if style == nil {
		return e.CodeSpanElement.Render(w, ctx)
	}
	formatter := ctx.options.ChromaFormatter
	if formatter == "" {
		formatter = chromaFormatter
	}
	_, _ = renderText(w, e.Style, e.Style.Prefix)
	if err := highlight(w, e.Text, e.language, formatter, style); err != nil {
		return err
	}
	_, err = renderText(w, e.Style, e.Style.Suffix)
	return err
}
