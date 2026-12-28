package glamour

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"testing"

	"charm.land/glamour/v2/ansi"
	"charm.land/glamour/v2/styles"
	"github.com/charmbracelet/x/exp/golden"
)

const markdown = "testdata/readme.markdown.in"

func TestTermRendererWriter(t *testing.T) {
	r, err := NewTermRenderer(
		WithStandardStyle(styles.DarkStyle),
	)
	if err != nil {
		t.Fatal(err)
	}

	in, err := os.ReadFile(markdown)
	if err != nil {
		t.Fatal(err)
	}

	_, err = r.Write(in)
	if err != nil {
		t.Fatal(err)
	}
	err = r.Close()
	if err != nil {
		t.Fatal(err)
	}

	b, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}

	golden.RequireEqual(t, b)
}

func TestTermRenderer(t *testing.T) {
	r, err := NewTermRenderer(
		WithStandardStyle("dark"),
	)
	if err != nil {
		t.Fatal(err)
	}

	in, err := os.ReadFile(markdown)
	if err != nil {
		t.Fatal(err)
	}

	b, err := r.Render(string(in))
	if err != nil {
		t.Fatal(err)
	}

	golden.RequireEqual(t, []byte(b))
}

func TestWithEmoji(t *testing.T) {
	r, err := NewTermRenderer(
		WithEmoji(),
	)
	if err != nil {
		t.Fatal(err)
	}

	b, err := r.Render(":+1:")
	if err != nil {
		t.Fatal(err)
	}
	b = strings.TrimSpace(b)

	// Thumbs up unicode character
	td := "\U0001f44d"

	if td != b {
		t.Errorf("Rendered output doesn't match!\nExpected: `\n%s`\nGot: `\n%s`\n", td, b)
	}
}

func TestModuleVersionsAreNotEmailLinks(t *testing.T) {
	r, err := NewTermRenderer()
	if err != nil {
		t.Fatal(err)
	}

	for _, input := range []string{
		"golang.org/x/net@v0.0.0-20210326060303-6b1517762897",
		"apk-mitm@1.1.0",
		"u@foo.com-",
		"u@..com",
		"u@foo",
	} {
		output, err := r.Render(input)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(output, "mailto:") {
			t.Errorf("%q was rendered as an email link: %q", input, output)
		}
	}

	output, err := r.Render("user@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output, "mailto:user@example.com") {
		t.Errorf("ordinary email was not rendered as an email link: %q", output)
	}
}

func BenchmarkLongLine(b *testing.B) {
	r, err := NewTermRenderer()
	if err != nil {
		b.Fatal(err)
	}
	line := strings.Repeat("word ", 8000)
	for b.Loop() {
		if _, err := r.Render(line); err != nil {
			b.Fatal(err)
		}
	}
}

func TestWithPreservedNewLines(t *testing.T) {
	r, err := NewTermRenderer(
		WithPreservedNewLines(),
	)
	if err != nil {
		t.Fatal(err)
	}

	in, err := os.ReadFile("testdata/preserved_newline.in")
	if err != nil {
		t.Fatal(err)
	}

	b, err := r.Render(string(in))
	if err != nil {
		t.Fatal(err)
	}

	golden.RequireEqual(t, []byte(b))
}

func TestListItemSoftLineBreaks(t *testing.T) {
	const in = "1. alpha beta gamma\n   delta epsilon zeta\n2. second item here with\n   a continuation line\n\n" +
		"- bullet item alpha beta\n  gamma delta epsilon\n"

	render := func(opts ...TermRendererOption) string {
		t.Helper()
		opts = append([]TermRendererOption{WithStandardStyle(styles.NoTTYStyle), WithWordWrap(100)}, opts...)
		r, err := NewTermRenderer(opts...)
		if err != nil {
			t.Fatal(err)
		}
		out, err := r.Render(in)
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(out, "\n")
		for i, l := range lines {
			lines[i] = strings.TrimSpace(l)
		}
		return strings.Join(lines, "\n")
	}

	out := render()
	for _, want := range []string{
		"1. alpha beta gamma delta epsilon zeta",
		"2. second item here with a continuation line",
		"• bullet item alpha beta gamma delta epsilon",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("soft line break not reflowed, missing %q in:\n%s", want, out)
		}
	}

	out = render(WithPreservedNewLines())
	for _, want := range []string{"1. alpha beta gamma\n", "• bullet item alpha beta\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("newline not preserved, missing %q in:\n%s", want, out)
		}
	}
}

func TestStyles(t *testing.T) {
	_, err := NewTermRenderer()
	if err != nil {
		t.Fatal(err)
	}

	_, err = NewTermRenderer(
		WithStandardStyle(styles.DarkStyle),
	)
	if err != nil {
		t.Fatal(err)
	}

	_, err = NewTermRenderer(
		WithEnvironmentConfig(),
	)
	if err != nil {
		t.Fatal(err)
	}
}

// TestCustomStyle checks the expected errors with custom styling. We need to
// support built-in styles and custom style sheets.
func TestCustomStyle(t *testing.T) {
	md := "testdata/example.md"
	tests := []struct {
		name      string
		stylePath string
		err       error
		expected  string
	}{
		{name: "style exists", stylePath: "testdata/custom.style", err: nil, expected: "testdata/custom.style"},
		{name: "style doesn't exist", stylePath: "testdata/notfound.style", err: os.ErrNotExist, expected: styles.DarkStyle},
		{name: "style is empty", stylePath: "", err: nil, expected: styles.DarkStyle},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("GLAMOUR_STYLE", tc.stylePath)
			g, err := NewTermRenderer(
				WithEnvironmentConfig(),
			)
			if !errors.Is(err, tc.err) {
				t.Fatal(err)
			}
			if !errors.Is(tc.err, os.ErrNotExist) {
				w, err := NewTermRenderer(WithStylePath(tc.expected))
				if err != nil {
					t.Fatal(err)
				}
				text, _ := os.ReadFile(md)
				want, err := w.RenderBytes(text)
				got, err := g.RenderBytes(text)
				if !bytes.Equal(want, got) {
					t.Error("Wrong style used")
				}
			}
		})
	}
}

func TestRenderHelpers(t *testing.T) {
	in, err := os.ReadFile(markdown)
	if err != nil {
		t.Fatal(err)
	}

	b, err := Render(string(in), "dark")
	if err != nil {
		t.Error(err)
	}

	golden.RequireEqual(t, []byte(b))
}

func TestCapitalization(t *testing.T) {
	p := true
	style := styles.DarkStyleConfig
	style.H1.Upper = &p
	style.H2.Title = &p
	style.H3.Lower = &p

	r, err := NewTermRenderer(
		WithStyles(style),
	)
	if err != nil {
		t.Fatal(err)
	}

	b, err := r.Render("# everything is uppercase\n## everything is titled\n### everything is lowercase")
	if err != nil {
		t.Fatal(err)
	}

	golden.RequireEqual(t, []byte(b))
}

func FuzzData(f *testing.F) {
	f.Fuzz(func(t *testing.T, data []byte) {
		func() int {
			_, err := RenderBytes(data, styles.DarkStyle)
			if err != nil {
				return 0
			}
			return 1
		}()
	})
}

func TestTableAscii(t *testing.T) {
	markdown := strings.TrimSpace(`
| Header A  | Header B  |
| --------- | --------- |
| Cell 1    | Cell 2    |
| Cell 3    | Cell 4    |
| Cell 5    | Cell 6    |
`)

	renderer, err := NewTermRenderer(
		WithStyles(styles.ASCIIStyleConfig),
		WithWordWrap(80),
	)
	if err != nil {
		t.Fatal(err)
	}

	result, err := renderer.Render(markdown)
	if err != nil {
		t.Fatal(err)
	}

	nonAsciiRegexp := regexp.MustCompile(`[^\x00-\x7f]+`)
	nonAsciiChars := nonAsciiRegexp.FindAllString(result, -1)
	if len(nonAsciiChars) > 0 {
		t.Errorf("Non-ASCII characters found in output: %v", nonAsciiChars)
	}
}

func TestWithHyperlinkModeInline(t *testing.T) {
	r, err := NewTermRenderer(
		WithHyperlinkMode(ansi.HyperlinkModeInline),
	)
	if err != nil {
		t.Fatal(err)
	}

	b, err := r.Render("[click here](https://charm.land)")
	if err != nil {
		t.Fatal(err)
	}

	// the URL should not be printed as text
	if strings.Contains(b, "https://charm.land\x1b]8;;\a") && strings.Contains(b, "https://charm.land https://charm.land") {
		t.Errorf("expected URL to be hidden, got: %q", b)
	}
	// link text should be wrapped in an OSC 8 hyperlink
	if !strings.Contains(b, "\x1b]8;") || !strings.Contains(b, "click here") {
		t.Errorf("expected OSC 8 hyperlink around link text, got: %q", b)
	}
	// link text should be underlined (SGR 4)
	if !strings.Contains(b, "\x1b[4m") {
		t.Errorf("expected link text to be underlined, got: %q", b)
	}
}

func TestWithHyperlinkModeInlineWithBase(t *testing.T) {
	r, err := NewTermRenderer(
		WithHyperlinkMode(ansi.HyperlinkModeInline),
		WithBaseURL("https://charm.land"),
	)
	if err != nil {
		t.Fatal(err)
	}

	b, err := r.Render("[click here](/libs)")
	if err != nil {
		t.Fatal(err)
	}

	// the URL should not be printed as text
	if strings.Contains(b, "https://charm.land/libs\x1b]8;;\a") && strings.Contains(b, "https://charm.land/libs https://charm.land/libs") {
		t.Errorf("expected URL to be hidden, got: %q", b)
	}
	// link text should be wrapped in an OSC 8 hyperlink
	if !strings.Contains(b, "\x1b]8;") || !strings.Contains(b, "click here") {
		t.Errorf("expected OSC 8 hyperlink around link text, got: %q", b)
	}
	// link text should be underlined (SGR 4)
	if !strings.Contains(b, "\x1b[4m") {
		t.Errorf("expected link text to be underlined, got: %q", b)
	}
}

func TestWithHyperlinkModeAuto(t *testing.T) {
	r, err := NewTermRenderer(
		WithHyperlinkMode(ansi.HyperlinkModeAuto),
	)
	if err != nil {
		t.Fatal(err)
	}

	b, err := r.Render("[click here](https://charm.land)")
	if err != nil {
		t.Fatal(err)
	}

	// the URL should be printed as text after the link text
	if !strings.Contains(b, "click here") || !strings.Contains(b, "https://charm.land") {
		t.Errorf("expected link text and URL in output, got: %q", b)
	}
}

func ExampleASCIIStyleConfig() {
	markdown := strings.TrimSpace(`
| Header A  | Header B  |
| --------- | --------- |
| Cell 1    | Cell 2    |
| Cell 3    | Cell 4    |
| Cell 5    | Cell 6    |
`)

	renderer, err := NewTermRenderer(
		WithStyles(styles.ASCIIStyleConfig),
		WithWordWrap(80),
	)
	if err != nil {
		return
	}

	result, err := renderer.Render(markdown)
	if err != nil {
		return
	}
	result = strings.ReplaceAll(result, " ", ".")
	fmt.Println(result)

	// Output:
	// ..............................................................................
	// ...Header.A.............................|.Header.B............................
	// ..--------------------------------------|-------------------------------------
	// ...Cell.1...............................|.Cell.2..............................
	// ...Cell.3...............................|.Cell.4..............................
	// ...Cell.5...............................|.Cell.6..............................
}

func TestWithChromaFormatterDefault(t *testing.T) {
	r, err := NewTermRenderer(
		WithStandardStyle(styles.DarkStyle),
	)
	if err != nil {
		t.Fatal(err)
	}

	in, err := os.ReadFile("testdata/TestWithChromaFormatter.md")
	if err != nil {
		t.Fatal(err)
	}

	b, err := r.Render(string(in))
	if err != nil {
		t.Fatal(err)
	}

	golden.RequireEqual(t, []byte(b))
}

func TestWithChromaFormatterCustom(t *testing.T) {
	r, err := NewTermRenderer(
		WithStandardStyle(styles.DarkStyle),
		WithChromaFormatter("terminal16"),
	)
	if err != nil {
		t.Fatal(err)
	}

	in, err := os.ReadFile("testdata/TestWithChromaFormatter.md")
	if err != nil {
		t.Fatal(err)
	}

	b, err := r.Render(string(in))
	if err != nil {
		t.Fatal(err)
	}

	golden.RequireEqual(t, []byte(b))
}

func TestHyperlinkAnchorIDs(t *testing.T) {
	const target = "https://example.com"
	opening := regexp.MustCompile(`\x1b\]8;id=([^;]+);https://example\.com\x07`)
	for _, tc := range []struct {
		name     string
		markdown string
		mode     ansi.HyperlinkMode
		anchors  int
	}{
		{"links", "[First](" + target + ")\n\n[Second](" + target + ")", ansi.HyperlinkModeAuto, 2},
		{"inline links", "[First](" + target + ") [Second](" + target + ")", ansi.HyperlinkModeInline, 2},
		{"styled link", "[First **bold** last](" + target + ")", ansi.HyperlinkModeInline, 1},
		{"wrapped link", "[First second third fourth fifth sixth](" + target + ")", ansi.HyperlinkModeInline, 1},
		{"autolinks", "<" + target + "> <" + target + ">", ansi.HyperlinkModeAuto, 2},
		{"images", "![First](" + target + ") ![Second](" + target + ")", ansi.HyperlinkModeAuto, 2},
		{"mixed", "[Link](" + target + ") ![Image](" + target + ")", ansi.HyperlinkModeAuto, 2},
		{"table footer", "| A | B |\n| - | - |\n| [First](" + target + ") | [Second](" + target + ") |", ansi.HyperlinkModeAuto, 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, err := NewTermRenderer(WithWordWrap(24), WithHyperlinkMode(tc.mode))
			if err != nil {
				t.Fatal(err)
			}
			out, err := r.Render(tc.markdown)
			if err != nil {
				t.Fatal(err)
			}
			ids := make(map[string]struct{})
			for _, match := range opening.FindAllStringSubmatch(out, -1) {
				ids[match[1]] = struct{}{}
			}
			if len(ids) != tc.anchors {
				t.Errorf("got %d anchor IDs, want %d in %q", len(ids), tc.anchors, out)
			}
			again, err := r.Render(tc.markdown)
			if err != nil {
				t.Fatal(err)
			}
			if again != out {
				t.Error("rendering the same document changed its output")
			}
		})
	}
}

func TestHyperlinkAnchorIDsWithBaseURL(t *testing.T) {
	opening := regexp.MustCompile(`\x1b\]8;id=([^;]+);https://example\.com/item\x07`)
	for _, tc := range []struct {
		name     string
		markdown string
	}{
		{"links", "[First](/item) [Second](/item)"},
		{"images", "![First](/item) ![Second](/item)"},
		{"mixed", "[Link](/item) ![Image](/item)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, err := NewTermRenderer(WithBaseURL("https://example.com"), WithHyperlinkMode(ansi.HyperlinkModeAuto))
			if err != nil {
				t.Fatal(err)
			}
			out, err := r.Render(tc.markdown)
			if err != nil {
				t.Fatal(err)
			}
			ids := make(map[string]struct{})
			for _, match := range opening.FindAllStringSubmatch(out, -1) {
				ids[match[1]] = struct{}{}
			}
			if len(ids) != 2 {
				t.Errorf("got %d anchor IDs for the resolved URL, want 2 in %q", len(ids), out)
			}
		})
	}
}
