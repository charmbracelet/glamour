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

func TestLinkInsideHeadingUsesHeadingStyle(t *testing.T) {
	color := func(s string) *string { return &s }
	underline := true
	bold := true
	styles := StyleConfig{
		Heading:  StyleBlock{StylePrimitive: StylePrimitive{Color: color("228"), BackgroundColor: color("63")}},
		Link:     StylePrimitive{Color: color("30"), Underline: &underline},
		LinkText: StylePrimitive{Color: color("35"), Bold: &bold},
	}

	for name, tt := range map[string]struct {
		mode          HyperlinkMode
		wantUnderline bool
	}{
		"auto":   {mode: HyperlinkModeAuto},
		"inline": {mode: HyperlinkModeInline, wantUnderline: true},
	} {
		t.Run(name, func(t *testing.T) {
			md := goldmark.New()
			md.SetRenderer(renderer.NewRenderer(renderer.WithNodeRenderers(
				util.Prioritized(NewRenderer(Options{Styles: styles, HyperlinkMode: tt.mode}), 1000),
			)))
			var out bytes.Buffer
			if err := md.Convert([]byte("# [a link](https://example.com)"), &out); err != nil {
				t.Fatal(err)
			}
			got := out.String()
			if !strings.Contains(got, "\x1b]8;") || !strings.Contains(got, "a link") {
				t.Fatalf("expected an OSC 8 hyperlink around the link text, got %q", got)
			}
			if !strings.Contains(got, "38;5;228") {
				t.Fatalf("expected the heading color on the link, got %q", got)
			}
			if strings.Contains(got, "38;5;35") || strings.Contains(got, "38;5;30") {
				t.Fatalf("expected no link colors inside the heading, got %q", got)
			}
			if underlined := strings.Contains(got, ";4m") || strings.Contains(got, "[4m"); underlined != tt.wantUnderline {
				t.Fatalf("underline = %v, want %v in %q", underlined, tt.wantUnderline, got)
			}
		})
	}
}
