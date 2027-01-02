package ansi

import (
	"bytes"
	"strings"
	"testing"

	xansi "github.com/charmbracelet/x/ansi"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/util"
)

func TestURLsThatCannotBeParsedAreShown(t *testing.T) {
	for name, tt := range map[string]struct{ markdown, want string }{
		"plain URL":      {"see https://e.com/100% ok", "see https://e.com/100% ok"},
		"in brackets":    {"<https://e.com/%zz>", "https://e.com/%zz"},
		"link":           {"[a](<https://e.com/%zz>) b", "a https://e.com/%zz b"},
		"anchor":         {"[a](#b) c", "a c"},
		"invalid anchor": {"[a](<#%zz>) c", "a c"},
		"heading":        {"# [a](<https://e.com/%zz>)", "a https://e.com/%zz"},
	} {
		for modeName, mode := range map[string]HyperlinkMode{
			"auto":   0,
			"inline": HyperlinkModeInline,
		} {
			t.Run(name+"/"+modeName, func(t *testing.T) {
				md := goldmark.New(goldmark.WithExtensions(extension.GFM))
				md.SetRenderer(renderer.NewRenderer(renderer.WithNodeRenderers(
					util.Prioritized(NewRenderer(Options{HyperlinkMode: mode}), 1000),
				)))
				var out bytes.Buffer
				if err := md.Convert([]byte(tt.markdown), &out); err != nil {
					t.Fatal(err)
				}
				if got := strings.TrimSpace(xansi.Strip(out.String())); got != tt.want {
					t.Fatalf("got %q, want %q", got, tt.want)
				}
				if strings.Contains(out.String(), "\x1b]8;") {
					t.Fatalf("got a hyperlink in %q", out.String())
				}
			})
		}
	}
}

func TestURLsThatCannotBeParsedIgnoreTheBaseURL(t *testing.T) {
	md := goldmark.New()
	md.SetRenderer(renderer.NewRenderer(renderer.WithNodeRenderers(
		util.Prioritized(NewRenderer(Options{BaseURL: "https://base.com/"}), 1000),
	)))
	var out bytes.Buffer
	if err := md.Convert([]byte("[a](<https://e.com/%zz>)"), &out); err != nil {
		t.Fatal(err)
	}
	if got, want := strings.TrimSpace(xansi.Strip(out.String())), "a https://e.com/%zz"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestHyperlinkIDsAreLocalToEachRender(t *testing.T) {
	ctx := NewRenderContext(Options{})
	const target = "https://example.com"
	first, _, _ := ctx.makeHyperlink(target)
	other := ctx.forRender()
	restarted, _, _ := other.makeHyperlink(target)
	if first != restarted {
		t.Fatalf("first hyperlink of a new render = %q, want %q", restarted, first)
	}
	second, _, _ := ctx.makeHyperlink(target)
	if second == first {
		t.Fatal("two anchors in the same render have the same ID")
	}
}
