package glamour_test

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"charm.land/glamour/v2/ansi"
)

type plainAnchorText struct{}

func (plainAnchorText) Render(w io.Writer, _ ansi.RenderContext) error {
	_, err := io.WriteString(w, "anchor")
	return err
}

func (text plainAnchorText) StyleOverrideRender(w io.Writer, ctx ansi.RenderContext, _ ansi.StylePrimitive) error {
	return text.Render(w, ctx)
}

func TestDirectRenderContextHyperlink(t *testing.T) {
	var out bytes.Buffer
	link := &ansi.LinkElement{URL: "https://example.com", SkipHref: true, Children: []ansi.ElementRenderer{plainAnchorText{}}}
	if err := link.Render(&out, ansi.RenderContext{}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), ";https://example.com\x07anchor") {
		t.Fatalf("expected OSC 8 anchor, got %q", out.String())
	}
}
