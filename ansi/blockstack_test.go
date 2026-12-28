package ansi

import (
	"strings"
	"testing"
)

func TestBlockStackWidth(t *testing.T) {
	t.Parallel()

	number := func(n uint) *uint { return &n }
	wide, empty := "│ ", ""
	for name, tt := range map[string]struct {
		stack BlockStack
		want  uint
	}{
		"no blocks":               {nil, 80},
		"indent and margin":       {BlockStack{{Style: StyleBlock{Indent: number(2), Margin: number(3)}}}, 72},
		"wide token":              {BlockStack{{Style: StyleBlock{Indent: number(1), IndentToken: &wide}}, {Style: StyleBlock{Indent: number(2)}}}, 76},
		"wide token and a margin": {BlockStack{{Style: StyleBlock{Indent: number(1), Margin: number(4), IndentToken: &wide}}}, 66},
		"token without an indent": {BlockStack{{Style: StyleBlock{Margin: number(4), IndentToken: &wide}}}, 68},
		"empty token":             {BlockStack{{Style: StyleBlock{Indent: number(5), IndentToken: &empty}}}, 80},
		"no room":                 {BlockStack{{Style: StyleBlock{Indent: number(90)}}}, 0},
	} {
		t.Run(name, func(t *testing.T) {
			if got := tt.stack.Width(NewRenderContext(Options{WordWrap: 80})); got != tt.want {
				t.Fatalf("got %d, want %d", got, tt.want)
			}
		})
	}
}

// TestDeepQuotesStaySmall guards against quotes deeper than the width, whose
// lines every enclosing quote would wrap again. That took minutes.
func TestDeepQuotesStaySmall(t *testing.T) {
	bar, indent := "│ ", uint(1)
	options := Options{WordWrap: 40, Styles: StyleConfig{BlockQuote: StyleBlock{Indent: &indent, IndentToken: &bar}}}
	const levels = 60
	screen, rows := renderCells(t, options, strings.Repeat(">", levels)+" hello")
	if rows > 2*levels {
		t.Fatalf("got %d rows for %d levels", rows, levels)
	}
	var text strings.Builder
	for y := range rows {
		text.WriteString(strings.Trim(screen.Line(y).String(), "│ "))
	}
	if text.String() != "hello" {
		t.Fatalf("got %q", text.String())
	}
}
