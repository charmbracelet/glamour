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
	xansi "github.com/charmbracelet/x/ansi"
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

func TestOrderedTaskList(t *testing.T) {
	r, err := NewTermRenderer(WithStandardStyle("dark"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := r.Render("3. [x] alpha\n4. plain\n5. [ ] beta\n\n- [x] gamma\n")
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, line := range strings.Split(xansi.Strip(got), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	want := "3. [✓] alpha\n4. plain\n5. [ ] beta\n[✓] gamma"
	if got := strings.Join(lines, "\n"); got != want {
		t.Fatalf("rendered list = %q, want %q", got, want)
	}
}

func TestHeadingMargins(t *testing.T) {
	zero, one, two := uint(0), uint(1), uint(2)
	style := ansi.StyleConfig{
		Heading: ansi.StyleBlock{Margin: &two},
		H1:      ansi.StyleBlock{Margin: &one},
		H2:      ansi.StyleBlock{Margin: &zero},
	}
	r, err := NewTermRenderer(WithStyles(style), WithWordWrap(20))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		input string
		want  string
	}{
		{"# title", " title"},
		{"## title", "title"},
		{"### title", "  title"},
	} {
		out, err := r.Render(tc.input)
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.TrimRight(out, " \n"); got != tc.want {
			t.Errorf("rendering %q: got %q, want %q", tc.input, got, tc.want)
		}
	}
}

func TestReferenceDefinitionsDoNotAddLeadingBreak(t *testing.T) {
	r, err := NewTermRenderer(WithStandardStyle(styles.DarkStyle))
	if err != nil {
		t.Fatal(err)
	}
	for _, in := range []string{"# Hello", "Hello"} {
		want, err := r.Render(in)
		if err != nil {
			t.Fatal(err)
		}
		got, err := r.Render("[unused]: https://example.com\n\n" + in)
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("%q after a definition = %q, want %q", in, got, want)
		}
	}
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

func TestBlockQuoteMargin(t *testing.T) {
	token := "| "
	for _, tc := range []struct {
		name   string
		margin uint
		indent uint
		prefix string
	}{
		{"margin and indent", 2, 1, "  | "},
		{"margin only", 2, 0, "  "},
		{"indent only", 0, 1, "| "},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, err := NewTermRenderer(WithStyles(ansi.StyleConfig{
				BlockQuote: ansi.StyleBlock{Margin: &tc.margin, Indent: &tc.indent, IndentToken: &token},
			}), WithPreservedNewLines())
			if err != nil {
				t.Fatal(err)
			}
			output, err := r.Render("> first\n> second")
			if err != nil {
				t.Fatal(err)
			}
			for _, word := range []string{"first", "second"} {
				if !strings.Contains("\n"+output, "\n"+tc.prefix+word) {
					t.Errorf("expected a line starting with %q in %q", tc.prefix+word, output)
				}
			}
		})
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

func TestTableLinkEmoji(t *testing.T) {
	tests := []struct {
		name  string
		label string
		emoji bool
		want  string
	}{
		{name: "emoji only", label: ":rocket:", emoji: true, want: "🚀"},
		{name: "text and emoji", label: "Deploy :rocket:", emoji: true, want: "Deploy 🚀"},
		{name: "emphasis", label: "*Deploy :rocket:*", emoji: true, want: "Deploy 🚀"},
		{name: "emoji disabled", label: ":rocket:", want: ":rocket:"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var opts []TermRendererOption
			if tc.emoji {
				opts = append(opts, WithEmoji())
			}
			r, err := NewTermRenderer(opts...)
			if err != nil {
				t.Fatal(err)
			}

			md := fmt.Sprintf("| Status |\n| --- |\n| [%s](https://example.com) |", tc.label)
			got, err := r.Render(md)
			if err != nil {
				t.Fatal(err)
			}

			for _, want := range []string{tc.want + "[1]", "[1]: " + tc.want} {
				if !strings.Contains(got, want) {
					t.Errorf("expected %q in rendered table, got:\n%s", want, got)
				}
			}
		})
	}
}

func TestTableImageEmoji(t *testing.T) {
	r, err := NewTermRenderer(WithEmoji())
	if err != nil {
		t.Fatal(err)
	}
	got, err := r.Render("| Status |\n| --- |\n| ![Deploy :rocket:](https://example.com/i.png) |")
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(got, "Deploy 🚀"); n != 2 {
		t.Errorf("expected the emoji in the cell and below the table, got:\n%s", got)
	}
}

func TestTableCellCodeSpanBackslashes(t *testing.T) {
	// A code span keeps its backslashes, inside a table cell as well as
	// outside of one.
	markdown := "| Name | Code |\n" +
		"| ---- | ---- |\n" +
		"| two  | `\\\\` |\n" +
		"| four | `\\\\\\\\` |\n"

	renderer, err := NewTermRenderer(
		WithStyles(styles.NoTTYStyleConfig),
		WithWordWrap(80),
	)
	if err != nil {
		t.Fatal(err)
	}

	result, err := renderer.Render(markdown)
	if err != nil {
		t.Fatal(err)
	}

	want := map[string]string{
		"two":  `\\`,
		"four": `\\\\`,
	}
	for _, line := range strings.Split(result, "\n") {
		name, code, ok := strings.Cut(line, "|")
		if !ok {
			continue
		}
		name = strings.TrimSpace(name)
		if w, ok := want[name]; ok {
			if got := strings.TrimSpace(code); got != w {
				t.Errorf("row %q: expected code cell %q, got %q", name, w, got)
			}
			delete(want, name)
		}
	}
	if len(want) > 0 {
		t.Errorf("rows %v not found in output:\n%s", want, result)
	}
}

func TestEmphasisDelimiters(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{"**see [docs](https://example.com) now**", "**see docs https://example.com now**"},
		{"*[guide](#next)*", "*guide*"},
		{"**<br>**", ""},
	} {
		out, err := Render(tc.input, styles.NoTTYStyle)
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.TrimSpace(xansi.Strip(out)); got != tc.want {
			t.Errorf("%q: got %q, want %q", tc.input, got, tc.want)
		}
	}
}

// The delimiters look the same around plain text and around several elements.
func TestEmphasisDelimiterStyles(t *testing.T) {
	const style = `{"text":{"color":"99"},"strong":{"block_prefix":"[","prefix":"S","suffix":"E","block_suffix":"]","bold":true}}`
	r, err := NewTermRenderer(WithStylesFromJSONBytes([]byte(style)))
	if err != nil {
		t.Fatal(err)
	}
	for _, in := range []string{"**plain**", "**a [l](u) b**"} {
		out, err := r.Render(in)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"\x1b[1m[", "\x1b[38;5;99;1mS", "\x1b[1m]"} {
			if !strings.Contains(out, want) {
				t.Errorf("%q: expected %q in %q", in, want, out)
			}
		}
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

func TestTableFooterLinksWithBaseURL(t *testing.T) {
	tests := []struct {
		name, base, link, image, wantLink, wantImage string
		inline                                       bool
	}{
		{
			name: "relative", base: "https://docs.example/guide/",
			link: "page.md", image: "figure.png",
			wantLink: "https://docs.example/guide/page.md", wantImage: "https://docs.example/guide/figure.png",
		},
		{
			name: "root relative", base: "https://docs.example",
			link: "/page.md", image: "/figure.png",
			wantLink: "https://docs.example/page.md", wantImage: "https://docs.example/figure.png",
		},
		{
			name: "absolute", base: "https://docs.example/guide/",
			link: "https://other.example/page.md", image: "https://other.example/figure.png",
			wantLink: "https://other.example/page.md", wantImage: "https://other.example/figure.png",
		},
		{
			name: "fragment", base: "https://docs.example/guide/",
			link: "#section", image: "#diagram",
			wantLink: "https://docs.example/guide/#section", wantImage: "https://docs.example/guide/#diagram",
		},
		{
			name: "no base", link: "page.md", image: "figure.png",
			wantLink: "page.md", wantImage: "figure.png",
		},
		{
			name: "inline", base: "https://docs.example/guide/", inline: true,
			link: "page.md", image: "figure.png",
			wantLink: "https://docs.example/guide/page.md", wantImage: "https://docs.example/guide/figure.png",
		},
		{
			name: "absolute opaque", base: "https://docs.example/guide/",
			link: "mailto:reader@example.com", image: "https://other.example/figure.png",
			wantLink: "mailto:reader@example.com", wantImage: "https://other.example/figure.png",
		},
	}
	osc := regexp.MustCompile("\x1b\\]8;[^;]*;([^\x1b\a]*)")
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r, err := NewTermRenderer(WithStandardStyle(styles.NoTTYStyle), WithWordWrap(160), WithBaseURL(tc.base), WithInlineTableLinks(tc.inline))
			if err != nil {
				t.Fatal(err)
			}
			markdown := fmt.Sprintf("| links |\n| --- |\n| [guide](%s) ![diagram](%s) |\n", tc.link, tc.image)
			out, err := r.Render(markdown)
			if err != nil {
				t.Fatal(err)
			}
			plain := xansi.Strip(out)
			for _, want := range []string{tc.wantLink, tc.wantImage} {
				if !strings.Contains(plain, want) {
					t.Errorf("visible URL %q missing from %q", want, plain)
				}
				count := 0
				for _, match := range osc.FindAllStringSubmatch(out, -1) {
					if match[1] == want {
						count++
					}
				}
				if count != 2 {
					t.Errorf("URL %q has %d OSC 8 targets, want 2 (cell and footer, or inline text and URL)", want, count)
				}
			}
		})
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

func TestTableEmailAutoLinks(t *testing.T) {
	r, err := NewTermRenderer(WithStandardStyle(styles.AsciiStyle), WithWordWrap(60))
	if err != nil {
		t.Fatal(err)
	}

	for name, link := range map[string]string{
		"bare":   "jane@example.com",
		"angled": "<jane@example.com>",
		"mailto": "<mailto:jane@example.com>",
	} {
		t.Run(name, func(t *testing.T) {
			out, err := r.Render("| Contact |\n|---|\n| " + link + " |\n")
			if err != nil {
				t.Fatal(err)
			}
			out = xansi.Strip(out)
			for _, want := range []string{" jane@example.com[1]", "[1]: jane@example.com mailto:jane@example.com"} {
				if !strings.Contains(out, want) {
					t.Errorf("missing %q in:\n%s", want, out)
				}
			}
		})
	}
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
