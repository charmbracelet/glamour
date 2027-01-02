package ansi

import "io"

// A CodeSpanElement is used to render codespan.
type CodeSpanElement struct {
	Text  string
	Style StylePrimitive
}

// Render renders a CodeSpanElement.
func (e *CodeSpanElement) Render(w io.Writer, ctx RenderContext) error {
	var parent StylePrimitive
	if ctx.blockStack != nil {
		parent = ctx.blockStack.Current().Style.StylePrimitive
	}
	if _, err := renderText(w, parent, e.Style.BlockPrefix); err != nil {
		return err
	}
	if _, err := renderText(w, e.Style, e.Style.Prefix+e.Text+e.Style.Suffix); err != nil {
		return err
	}
	_, err := renderText(w, parent, e.Style.BlockSuffix)
	return err
}
