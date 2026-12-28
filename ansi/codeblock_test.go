package ansi

import (
	"bytes"
	"errors"
	"io"
	"iter"
	"strings"
	"testing"

	"github.com/alecthomas/chroma/v3"
	"github.com/alecthomas/chroma/v3/formatters"
	"github.com/alecthomas/chroma/v3/lexers"
	chromastyles "github.com/alecthomas/chroma/v3/styles"
	xansi "github.com/charmbracelet/x/ansi"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/util"
)

// chromaTestStyle returns a style whose code blocks differ only in the color
// given to every token, by way of the chroma text and name entries.
func chromaTestStyle(color string) StyleConfig {
	var s StyleConfig
	s.CodeBlock.Chroma = &Chroma{}
	s.CodeBlock.Chroma.Text.Color = &color
	s.CodeBlock.Chroma.Name.Color = &color
	return s
}

func renderCodeBlock(s StyleConfig) (string, error) {
	md := goldmark.New()
	ar := NewRenderer(Options{WordWrap: 80, Styles: s})
	md.SetRenderer(renderer.NewRenderer(
		renderer.WithNodeRenderers(util.Prioritized(ar, 1000))))

	var buf bytes.Buffer
	err := md.Convert([]byte("```go\nfmt.Println(x)\n```\n"), &buf)
	return buf.String(), err
}

// TestCodeBlockChromaStyleIsPerRender renders the same code block with
// different chroma styles in one process. Each render must carry its own
// colors, not those of whichever style was rendered first.
func TestCodeBlockChromaStyleIsPerRender(t *testing.T) {
	// terminal256 writes #ff0000 as color 196 and #00ff00 as color 46.
	red := chromaTestStyle("#ff0000")
	green := chromaTestStyle("#00ff00")

	for i, tc := range []*struct {
		name string
		s    StyleConfig
		has  string
		not  string
	}{
		{"red first", red, "38;5;196", "38;5;46"},
		{"green second", green, "38;5;46", "38;5;196"},
		{"red again", red, "38;5;196", "38;5;46"},
	} {
		got, err := renderCodeBlock(tc.s)
		if err != nil {
			t.Fatalf("%d %s: %v", i, tc.name, err)
		}
		if !strings.Contains(got, tc.has) {
			t.Errorf("%d %s: no %q in %q", i, tc.name, tc.has, got)
		}
		if strings.Contains(got, tc.not) {
			t.Errorf("%d %s: found %q from another style in %q", i, tc.name, tc.not, got)
		}
	}
}

// TestCodeBlockChromaStyleBadColor checks that a chroma color chroma cannot
// parse is returned as an error and does not panic. An ANSI number or a color
// name is valid elsewhere in a style, but not in a chroma section.
func TestCodeBlockChromaStyleBadColor(t *testing.T) {
	// A good style first, so that the bad one is not the first of the process.
	if _, err := renderCodeBlock(chromaTestStyle("#ff0000")); err != nil {
		t.Fatal(err)
	}

	for _, color := range []string{"203", "red", "#ggg"} {
		t.Run(color, func(t *testing.T) {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("panic: %v", r)
				}
			}()
			if _, err := renderCodeBlock(chromaTestStyle(color)); err == nil {
				t.Error("no error for a color chroma cannot parse")
			}
		})
	}
}

// failingLexer writes a keyword and then fails in one of the ways lexers do.
type failingLexer struct {
	chroma.Lexer
	err   error
	panic bool
}

func (l failingLexer) Tokenise(string, ...chroma.TokeniseOption) (iter.Seq[chroma.Token], error) {
	if l.panic {
		panic("cannot start")
	}
	return func(yield func(chroma.Token) bool) {
		yield(chroma.Token{Type: chroma.Keyword, Value: "x"})
		panic("cannot go on")
	}, l.err
}

// TestCodeThatCannotBeHighlighted guards against a lexer that fails, which must
// not cost the rest of the document.
func TestCodeThatCannotBeHighlighted(t *testing.T) {
	for name, lexer := range map[string]failingLexer{
		"returns an error": {err: errors.New("cannot lex this")},
		"panics":           {panic: true},
		"panics part way":  {},
	} {
		t.Run(name, func(t *testing.T) {
			lexer.Lexer = lexers.Fallback
			tokens, err := tokenise(lexer, "x := 1\n")
			if err == nil {
				t.Fatalf("got %v, want an error", tokens)
			}
		})
	}

	const name = "fails-part-way"
	lexers.Register(namedLexer{failingLexer{Lexer: lexers.Fallback}, &chroma.Config{Name: name}})
	md := goldmark.New()
	md.SetRenderer(renderer.NewRenderer(renderer.WithNodeRenderers(
		util.Prioritized(NewRenderer(Options{Styles: StyleConfig{CodeBlock: StyleCodeBlock{Theme: "dracula"}}}), 1000),
	)))
	var out bytes.Buffer
	if err := md.Convert([]byte("before\n\n```"+name+"\nx\\d := 1\n```\n\nafter"), &out); err != nil {
		t.Fatal(err)
	}
	if got, want := xansi.Strip(out.String()), "before\n\nx\\d := 1\n\nafter\n"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

type namedLexer struct {
	failingLexer
	config *chroma.Config
}

func (l namedLexer) Config() *chroma.Config { return l.config }

func (l namedLexer) SetRegistry(*chroma.LexerRegistry) chroma.Lexer { return l }

// TestFormatterErrorsAreReturned guards an app's own formatter, whose errors
// are not for the lexer to answer for.
func TestFormatterErrorsAreReturned(t *testing.T) {
	const name = "fails-on-keywords"
	failed := errors.New("no keywords please")
	calls := 0
	formatters.Register(name, chroma.FormatterFunc(func(_ io.Writer, _ *chroma.Style, it iter.Seq[chroma.Token]) error {
		calls++
		for token := range it {
			if token.Type.InCategory(chroma.Keyword) {
				return failed
			}
		}
		return nil
	}))
	err := highlight(io.Discard, "func main() {}\n", "go", name, chromastyles.Fallback)
	if !errors.Is(err, failed) || calls != 1 {
		t.Fatalf("got %v after %d calls", err, calls)
	}
}

// TestCodeBlockFallbackKeepsBackslashes renders a code block with a style that
// has no chroma theme, which takes the fallback path. A code block is not
// Markdown text, so a backslash in it is part of the code and must reach the
// terminal unchanged: a regex or a Windows path must not be rewritten.
func TestCodeBlockFallbackKeepsBackslashes(t *testing.T) {
	source := "```\n" +
		`"3\.14"` + "\n" +
		`regex: \d+\.\d+` + "\n" +
		"```\n"

	md := goldmark.New()
	ar := NewRenderer(Options{WordWrap: 80})
	md.SetRenderer(renderer.NewRenderer(
		renderer.WithNodeRenderers(util.Prioritized(ar, 1000))))

	var buf bytes.Buffer
	if err := md.Convert([]byte(source), &buf); err != nil {
		t.Fatal(err)
	}

	rendered := buf.String()
	for _, want := range []string{`"3\.14"`, `regex: \d+\.\d+`} {
		if !strings.Contains(rendered, want) {
			t.Errorf("code block lost %q, rendered %q", want, rendered)
		}
	}
}
