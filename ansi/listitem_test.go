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

func TestLaterParagraphsOfAListItem(t *testing.T) {
	arrow := &StyleConfig{Item: StylePrimitive{Format: "--> "}}
	plain := &StyleConfig{
		Item:        StylePrimitive{BlockPrefix: "* "},
		Enumeration: StylePrimitive{BlockPrefix: ". "},
		Task:        StyleTask{Ticked: "[x] ", Unticked: "[ ] "},
	}
	for name, tt := range map[string]struct {
		styles         *StyleConfig
		markdown, want string
	}{
		"bullet":            {plain, "- a\n\n  b\n\n  c", "* a\n  b\n  c"},
		"number":            {plain, "10. a\n\n    b", "10. a\n    b"},
		"task":              {plain, "- [x] a\n\n  b", "[x] a\n    b"},
		"formatted marker":  {arrow, "- a\n\n  b", "--> a\n    b"},
		"after a reference": {plain, "- [r]: u\n\n  a", "* a"},
	} {
		t.Run(name, func(t *testing.T) {
			md := goldmark.New(goldmark.WithExtensions(extension.GFM))
			md.SetRenderer(renderer.NewRenderer(renderer.WithNodeRenderers(
				util.Prioritized(NewRenderer(Options{WordWrap: 40, Styles: *tt.styles}), 1000),
			)))
			var out bytes.Buffer
			if err := md.Convert([]byte(tt.markdown), &out); err != nil {
				t.Fatal(err)
			}
			var lines []string
			for line := range strings.Lines(xansi.Strip(out.String())) {
				if line = strings.TrimRight(line, " \n"); line != "" {
					lines = append(lines, line)
				}
			}
			if got := strings.Join(lines, "\n"); got != tt.want {
				t.Fatalf("got\n%s\nwant\n%s", got, tt.want)
			}
		})
	}
}
