package glamour

import (
	"bytes"
	"fmt"

	"charm.land/glamour/v2/ansi"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// StreamRenderer renders a document that keeps growing, such as a reply that
// is still being written. It remembers the last document, and only renders the
// top-level blocks and list items that are different in the next one.
//
// The result is the same as that of [TermRenderer.Render], unless the document
// ends in a long code block that is not closed. That is highlighted in parts, so
// some colors may be off until it is.
//
// Use one StreamRenderer for each document. It is not safe for concurrent use.
type StreamRenderer struct {
	parser   parser.Parser
	renderer renderer.Renderer
	ansi     *ansi.ANSIRenderer
}

// NewStreamRenderer returns a StreamRenderer with the given options.
func NewStreamRenderer(options ...TermRendererOption) (*StreamRenderer, error) {
	tr, err := NewTermRenderer(options...)
	if err != nil {
		return nil, err
	}
	ar := ansi.NewCachedRenderer(tr.ansiOptions)
	return &StreamRenderer{
		parser:   tr.md.Parser(),
		renderer: renderer.NewRenderer(renderer.WithNodeRenderers(util.Prioritized(ar, highPriority))),
		ansi:     ar,
	}, nil
}

// Render returns the markdown rendered into a string.
func (s *StreamRenderer) Render(markdown string) (string, error) {
	source := []byte(markdown)
	var buf bytes.Buffer
	buf.Grow(len(source) * 3)
	if err := s.renderer.Render(&buf, source, s.parser.Parse(text.NewReader(source))); err != nil {
		return "", fmt.Errorf("glamour: error rendering: %w", err)
	}
	return buf.String(), nil
}

// GraphicsCommands returns the commands for the last document that was rendered.
// See [TermRenderer.GraphicsCommands].
func (s *StreamRenderer) GraphicsCommands() []string {
	return s.ansi.GraphicsCommands()
}
