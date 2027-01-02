package ansi

import (
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"

	"github.com/microcosm-cc/bluemonday"
)

// RenderContext holds the current rendering options and state.
type RenderContext struct {
	options Options

	blockStack *BlockStack
	table      *TableElement

	// Shared by value copies of the context so each anchor has a distinct ID.
	hyperlinkID *uint64

	stripper *bluemonday.Policy

	// pendingImages holds graphics protocol sequences to be written after the
	// current paragraph block has been fully rendered.
	pendingImages *[]string

	// graphicsCommands holds out-of-band graphics protocol sequences, i.e.
	// commands that must be written to the terminal before the rendered
	// document is displayed. These are not part of the rendered document and
	// must be retrieved via [ANSIRenderer.GraphicsCommands] after rendering.
	graphicsCommands *graphicsCommands
}

// graphicsCommands collects the commands of all renders of a renderer, which
// can run at the same time.
type graphicsCommands struct {
	mu       sync.Mutex
	commands []string
}

func (g *graphicsCommands) add(commands []string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.commands = append(g.commands, commands...)
}

func (g *graphicsCommands) all() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Clip(g.commands) // Appending to it must not write to ours.
}

// NewRenderContext returns a new RenderContext.
func NewRenderContext(options Options) RenderContext {
	if options.ImageCache == nil {
		// Unless one is shared, each renderer gets its own image cache,
		// which lives and dies with it: applications that render new
		// documents with new renderers release the cached images along
		// with them.
		options.ImageCache = &ImageCache{private: true}
	}
	return RenderContext{
		options:          options,
		blockStack:       &BlockStack{},
		table:            &TableElement{},
		hyperlinkID:      new(uint64),
		stripper:         bluemonday.StrictPolicy(),
		pendingImages:    &[]string{},
		graphicsCommands: &graphicsCommands{commands: []string{}},
	}
}

// forRender returns a copy of the context with state of its own for a render.
// The image cache and the graphics commands stay shared.
func (ctx RenderContext) forRender() RenderContext {
	ctx.blockStack = &BlockStack{}
	ctx.table = &TableElement{}
	ctx.hyperlinkID = new(uint64)
	ctx.pendingImages = &[]string{}
	return ctx
}

// SanitizeHTML sanitizes HTML content.
func (ctx RenderContext) SanitizeHTML(s string, trimSpaces bool) string {
	s = ctx.stripper.Sanitize(s)
	if trimSpaces {
		s = strings.TrimSpace(s)
	}

	return unescapeEntities(s)
}

// flushPendingImages writes any pending graphics protocol sequences to w.
func (ctx *RenderContext) flushPendingImages(w io.Writer) error {
	for _, seq := range *ctx.pendingImages {
		if _, err := io.WriteString(w, seq); err != nil {
			return fmt.Errorf("glamour: error writing graphics sequence: %w", err)
		}
	}
	*ctx.pendingImages = (*ctx.pendingImages)[:0]
	return nil
}
