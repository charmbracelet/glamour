package ansi

import (
	"fmt"
	"io"
	"strings"
)

// A EmphasisElement is used to render emphasis.
type EmphasisElement struct {
	Children []ElementRenderer
	Level    int
}

// Render renders a EmphasisElement.
func (e *EmphasisElement) Render(w io.Writer, ctx RenderContext) error {
	style := ctx.options.Styles.Emph
	if e.Level > 1 {
		style = ctx.options.Styles.Strong
	}

	return e.doRender(w, ctx, style)
}

// StyleOverrideRender renders a EmphasisElement with a given style.
func (e *EmphasisElement) StyleOverrideRender(w io.Writer, ctx RenderContext, style StylePrimitive) error {
	base := ctx.options.Styles.Emph
	if e.Level > 1 {
		base = ctx.options.Styles.Strong
	}
	return e.doRender(w, ctx, cascadeStylePrimitives(base, style))
}

func (e *EmphasisElement) doRender(w io.Writer, ctx RenderContext, style StylePrimitive) error {
	if style.BlockPrefix == "" && style.Prefix == "" && style.Suffix == "" && style.BlockSuffix == "" {
		return e.renderChildren(w, ctx, style)
	}
	// A single leaf child that accepts the style already renders its delimiters,
	// whereas nested emphasis has its own delimiters that cascading would overwrite.
	if len(e.Children) == 1 {
		switch e.Children[0].(type) {
		case *EmphasisElement:
		case StyleOverriderElementRenderer:
			return e.renderChildren(w, ctx, style)
		}
	}

	// Wrap the rendered span once, unless all its content was omitted (e.g. inline HTML).
	childStyle := style
	childStyle.BlockPrefix, childStyle.BlockSuffix = "", ""
	childStyle.Prefix, childStyle.Suffix = "", ""
	var content strings.Builder
	if err := e.renderChildren(&content, ctx, childStyle); err != nil || content.Len() == 0 {
		return err
	}
	// The styles that BaseElement gives the delimiters of plain text.
	base := cascadeStylePrimitives(ctx.blockStack.Current().Style.StylePrimitive, style)
	effective := cascadeStylePrimitives(ctx.blockStack.With(ctx.options.Styles.Text), style)
	_, err := fmt.Fprint(w, styleText(base, style.BlockPrefix), styleText(effective, style.Prefix),
		content.String(), styleText(effective, style.Suffix), styleText(base, style.BlockSuffix))
	if err != nil {
		return fmt.Errorf("glamour: error writing emphasis: %w", err)
	}
	return nil
}

func (e *EmphasisElement) renderChildren(w io.Writer, ctx RenderContext, style StylePrimitive) error {
	for _, child := range e.Children {
		if child == nil {
			continue
		}
		if r, ok := child.(StyleOverriderElementRenderer); ok {
			if err := r.StyleOverrideRender(w, ctx, style); err != nil {
				return fmt.Errorf("glamour: error rendering with style: %w", err)
			}
		} else {
			if err := child.Render(w, ctx); err != nil {
				return fmt.Errorf("glamour: error rendering: %w", err)
			}
		}
	}

	return nil
}
