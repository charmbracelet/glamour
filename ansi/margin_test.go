package ansi

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/util"
)

// TestIndentWriterCloseOrder guards against a use-after-close crash in the
// writer chain. IndentWriter.pw wraps IndentWriter.w, so closing w before pw
// used to tear down the writer that pw's closing style/link reset flushes
// through, panicking on a nil ANSI parser. Closing pw first avoids that.
func TestIndentWriterCloseOrder(t *testing.T) {
	var buf bytes.Buffer

	// pw stands in for the downstream PaddingWriter: a passthrough whose own
	// underlying WrapWriter gets closed when pw is closed.
	pw := newWrapCloser(&buf)
	iw := NewIndentWriter(pw, 2, nil)

	// Write content carrying an open SGR style so closing flushes a reset.
	if _, err := io.WriteString(iw, "\x1b[1mhello\n"); err != nil {
		t.Fatalf("write: %v", err)
	}

	// Must not panic.
	if err := iw.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
}

// wrapCloser models glamour's PaddingWriter: it forwards writes through an
// inner lipgloss WrapWriter and closes that writer on Close.
type wrapCloser struct {
	w *lipgloss.WrapWriter
}

func newWrapCloser(w *bytes.Buffer) *wrapCloser {
	return &wrapCloser{w: lipgloss.NewWrapWriter(w)}
}

func (c *wrapCloser) Write(p []byte) (int, error) { return c.w.Write(p) }

func (c *wrapCloser) Close() error { return c.w.Close() }

// TestPaddingLooksLikeSeparateCells guards padding and indentation that can be
// seen, which must survive the wrapping of every enclosing block.
func TestPaddingLooksLikeSeparateCells(t *testing.T) {
	ptr := func(s string) *string { return &s }
	one, two, yes := uint(1), uint(2), true
	red := StylePrimitive{BackgroundColor: ptr("52")}

	for name, tt := range map[string]*struct {
		styles   StyleConfig
		markdown string
		want     string // The columns of the first line of text with a background.
	}{
		"quote that is too wide": {
			StyleConfig{BlockQuote: StyleBlock{StylePrimitive: red, Indent: &one, IndentToken: ptr("│ ")}},
			"> hello", "..################..",
		},
		"nested quotes": {
			StyleConfig{BlockQuote: StyleBlock{StylePrimitive: red, Indent: &one, IndentToken: ptr("│ ")}},
			"> > hello", "..################..",
		},
		"token that resets its style": {
			StyleConfig{
				Document:  StyleBlock{StylePrimitive: red},
				Paragraph: StyleBlock{Indent: &two, IndentToken: ptr("\x1b[35m|\x1b[0m ")},
			},
			"hello", "#.#.###############.",
		},
		"title case token": {
			StyleConfig{
				Document:  StyleBlock{StylePrimitive: StylePrimitive{Title: &yes, BackgroundColor: ptr("52")}},
				Paragraph: StyleBlock{Indent: &two, IndentToken: ptr("ab")},
			},
			"hello", "###################.",
		},
	} {
		t.Run(name, func(t *testing.T) {
			screen, rows := renderCells(t, Options{WordWrap: 18, Styles: tt.styles}, tt.markdown)
			for y := range rows {
				if !strings.Contains(strings.ToLower(screen.Line(y).String()), "hello") {
					continue
				}
				var got strings.Builder
				for x := range 20 {
					if screen.CellAt(x, y).Style.Bg != nil {
						got.WriteByte('#')
					} else {
						got.WriteByte('.')
					}
				}
				if got.String() != tt.want {
					t.Fatalf("got %s, want %s in %q", got.String(), tt.want, screen.Line(y).String())
				}
				return
			}
			t.Fatal("no text")
		})
	}
}

// TestBlanksSurviveEveryBlock has a line of only indentation in three quotes
// and the document, each of which wraps it again and drops its last blanks.
func TestBlanksSurviveEveryBlock(t *testing.T) {
	token, background := "|||", "52"
	indent, margin := uint(1), uint(12)
	screen, _ := renderCells(t, Options{WordWrap: 10, Styles: StyleConfig{
		BlockQuote: StyleBlock{
			StylePrimitive: StylePrimitive{BackgroundColor: &background},
			Indent:         &indent, IndentToken: &token,
		},
		CodeBlock: StyleCodeBlock{StyleBlock: StyleBlock{Margin: &margin}},
	}}, "> > > ```\n> > > hello\n> > >\n> > > x\n> > > ```")
	var got strings.Builder
	for x := range 24 {
		cell := screen.CellAt(x, 4)
		if cell.Style.Bg != nil && cell.Content == " " {
			cell.Content = "#"
		}
		got.WriteString(cell.Content)
	}
	if want := "|||||||||########       "; got.String() != want {
		t.Fatalf("got %q, want %q", got.String(), want)
	}
}

// renderCells draws rendered markdown on a screen, and returns its rows too.
func renderCells(t *testing.T, options Options, markdown string) (uv.ScreenBuffer, int) {
	t.Helper()
	md := goldmark.New()
	md.SetRenderer(renderer.NewRenderer(renderer.WithNodeRenderers(
		util.Prioritized(NewRenderer(options), 1000),
	)))
	var out bytes.Buffer
	if err := md.Convert([]byte(markdown), &out); err != nil {
		t.Fatal(err)
	}
	rows := strings.Count(out.String(), "\n") + 1
	screen := uv.NewScreenBuffer(60, rows)
	uv.NewStyledString(out.String()).Draw(screen, screen.Bounds())
	return screen, rows
}
