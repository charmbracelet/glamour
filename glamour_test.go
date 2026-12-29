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

func TestTableRowSpacing(t *testing.T) {
	t.Parallel()

	multiRow := strings.TrimSpace(`
| Header A | Header B |
| -------- | -------- |
| Cell 1   | Cell 2   |
| Cell 3   | Cell 4   |
| Cell 5   | Cell 6   |
`)

	t.Run("default omits blank lines", func(t *testing.T) {
		t.Parallel()

		style := styles.ASCIIStyleConfig
		r, err := NewTermRenderer(WithStyles(style), WithWordWrap(40))
		if err != nil {
			t.Fatal(err)
		}
		got, err := r.Render(multiRow)
		if err != nil {
			t.Fatal(err)
		}

		zero := uint(0)
		styleZero := styles.ASCIIStyleConfig
		styleZero.Table.RowSpacing = &zero
		rZero, err := NewTermRenderer(WithStyles(styleZero), WithWordWrap(40))
		if err != nil {
			t.Fatal(err)
		}
		gotZero, err := rZero.Render(multiRow)
		if err != nil {
			t.Fatal(err)
		}
		if got != gotZero {
			t.Errorf("row_spacing=0 differed from default:\ndefault:\n%s\nzero:\n%s", got, gotZero)
		}
	})

	t.Run("spacing 1 inserts blank line with column separator between body rows", func(t *testing.T) {
		t.Parallel()

		spacing := uint(1)
		style := styles.ASCIIStyleConfig
		style.Table.RowSpacing = &spacing

		r, err := NewTermRenderer(WithStyles(style), WithWordWrap(40))
		if err != nil {
			t.Fatal(err)
		}
		got, err := r.Render(multiRow)
		if err != nil {
			t.Fatal(err)
		}

		lines := strings.Split(strings.Trim(got, "\n"), "\n")
		// Expected non-empty table lines:
		// 0: Header A | Header B
		// 1: ---------+---------
		// 2: Cell 1   | Cell 2
		// 3:          |          (spacer)
		// 4: Cell 3   | Cell 4
		// 5:          |          (spacer)
		// 6: Cell 5   | Cell 6
		// (plus trailing blank document line if any — trim outer blank lines)
		var tableLines []string
		for _, l := range lines {
			if strings.TrimSpace(l) != "" {
				tableLines = append(tableLines, l)
			}
		}
		if len(tableLines) != 7 {
			t.Fatalf("expected 7 table lines, got %d:\n%s", len(tableLines), got)
		}
		if !strings.Contains(tableLines[2], "Cell 1") {
			t.Errorf("line 2 should contain Cell 1, got %q", tableLines[2])
		}
		if strings.TrimSpace(tableLines[3]) != "|" {
			t.Errorf("line 3 should be a blank spacer keeping column separator '|', got %q", tableLines[3])
		}
		if !strings.Contains(tableLines[4], "Cell 3") {
			t.Errorf("line 4 should contain Cell 3, got %q", tableLines[4])
		}
		if strings.TrimSpace(tableLines[5]) != "|" {
			t.Errorf("line 5 should be a blank spacer keeping column separator '|', got %q", tableLines[5])
		}
		if !strings.Contains(tableLines[6], "Cell 5") {
			t.Errorf("line 6 should contain Cell 5, got %q", tableLines[6])
		}
	})

	t.Run("spacing 2 inserts two blank lines between body rows", func(t *testing.T) {
		t.Parallel()

		spacing := uint(2)
		style := styles.ASCIIStyleConfig
		style.Table.RowSpacing = &spacing

		r, err := NewTermRenderer(WithStyles(style), WithWordWrap(40))
		if err != nil {
			t.Fatal(err)
		}
		got, err := r.Render(multiRow)
		if err != nil {
			t.Fatal(err)
		}

		var tableLines []string
		for _, l := range strings.Split(got, "\n") {
			if strings.TrimSpace(l) != "" {
				tableLines = append(tableLines, l)
			}
		}
		if len(tableLines) != 9 {
			t.Fatalf("expected 9 table lines, got %d:\n%s", len(tableLines), got)
		}
		for _, idx := range []int{3, 4, 6, 7} {
			if strings.TrimSpace(tableLines[idx]) != "|" {
				t.Errorf("line %d should be spacer '|', got %q", idx, tableLines[idx])
			}
		}
	})

	t.Run("single row adds no trailing blank line", func(t *testing.T) {
		t.Parallel()

		singleRow := strings.TrimSpace(`
| Header A | Header B |
| -------- | -------- |
| Only 1   | Only 2   |
`)
		spacing := uint(1)
		style := styles.ASCIIStyleConfig
		style.Table.RowSpacing = &spacing

		rSpaced, err := NewTermRenderer(WithStyles(style), WithWordWrap(40))
		if err != nil {
			t.Fatal(err)
		}
		gotSpaced, err := rSpaced.Render(singleRow)
		if err != nil {
			t.Fatal(err)
		}

		rPlain, err := NewTermRenderer(WithStyles(styles.ASCIIStyleConfig), WithWordWrap(40))
		if err != nil {
			t.Fatal(err)
		}
		gotPlain, err := rPlain.Render(singleRow)
		if err != nil {
			t.Fatal(err)
		}
		if gotSpaced != gotPlain {
			t.Errorf("single-row table should match unspaced output:\nwant:\n%s\ngot:\n%s", gotPlain, gotSpaced)
		}
	})

	t.Run("wrapped multiline cells preserve spacer", func(t *testing.T) {
		t.Parallel()

		wrapped := strings.TrimSpace(`
| Column A | Column B |
| -------- | -------- |
| First row with a longer sentence that wraps across lines. | Short cell. |
| Second row with another paragraph of text to wrap. | Final cell. |
`)
		spacing := uint(1)
		style := styles.ASCIIStyleConfig
		style.Table.RowSpacing = &spacing

		r, err := NewTermRenderer(WithStyles(style), WithWordWrap(44))
		if err != nil {
			t.Fatal(err)
		}
		got, err := r.Render(wrapped)
		if err != nil {
			t.Fatal(err)
		}

		var tableLines []string
		for _, l := range strings.Split(got, "\n") {
			if strings.TrimSpace(l) != "" {
				tableLines = append(tableLines, l)
			}
		}
		spacerIdx := -1
		secondRowIdx := -1
		for i, l := range tableLines {
			if strings.TrimSpace(l) == "|" {
				spacerIdx = i
			}
			if strings.Contains(l, "Second row") {
				secondRowIdx = i
			}
		}
		if spacerIdx == -1 || secondRowIdx == -1 || spacerIdx != secondRowIdx-1 {
			t.Errorf("expected single spacer line immediately before Second row (spacerIdx=%d, secondRowIdx=%d):\n%s", spacerIdx, secondRowIdx, got)
		}
	})

	t.Run("json style with margin and alignments", func(t *testing.T) {
		t.Parallel()

		aligned := strings.TrimSpace(`
| Left | Center | Right |
| :--- | :----: | ----: |
| A1   | B1     | C1    |
| A2   | B2     | C2    |
`)
		styleJSON := []byte(`{
			"table": {
				"margin": 2,
				"center_separator": "+",
				"column_separator": "|",
				"row_separator": "-",
				"row_spacing": 1
			}
		}`)

		r, err := NewTermRenderer(WithStylesFromJSONBytes(styleJSON), WithWordWrap(60))
		if err != nil {
			t.Fatal(err)
		}
		got, err := r.Render(aligned)
		if err != nil {
			t.Fatal(err)
		}

		var tableLines []string
		for _, l := range strings.Split(got, "\n") {
			if strings.TrimSpace(l) != "" {
				tableLines = append(tableLines, l)
			}
		}
		if len(tableLines) != 5 {
			t.Fatalf("expected 5 table lines, got %d:\n%s", len(tableLines), got)
		}
		if strings.Count(tableLines[3], "|") != 2 || strings.Trim(tableLines[3], " |") != "" {
			t.Errorf("line 3 should be a spacer with two '|' column separators, got %q", tableLines[3])
		}
	})

	t.Run("consecutive tables reset row count", func(t *testing.T) {
		t.Parallel()

		twoTables := strings.TrimSpace(`
| A | B |
| - | - |
| 1 | 2 |
| 3 | 4 |

| C | D |
| - | - |
| 5 | 6 |
`)
		spacing := uint(1)
		style := styles.ASCIIStyleConfig
		style.Table.RowSpacing = &spacing

		r, err := NewTermRenderer(WithStyles(style), WithWordWrap(40))
		if err != nil {
			t.Fatal(err)
		}
		got, err := r.Render(twoTables)
		if err != nil {
			t.Fatal(err)
		}

		var tableLines []string
		for _, l := range strings.Split(got, "\n") {
			if strings.TrimSpace(l) != "" {
				tableLines = append(tableLines, l)
			}
		}
		// First table: header, rule, row 1, spacer, row 2 (5 lines).
		// Second table (single row): header, rule, row 1 (3 lines, no spacer).
		if len(tableLines) != 8 {
			t.Fatalf("expected 8 table lines across both tables, got %d:\n%s", len(tableLines), got)
		}
		if strings.TrimSpace(tableLines[3]) != "|" {
			t.Errorf("expected spacer at line 3 of first table, got %q", tableLines[3])
		}
		if !strings.Contains(tableLines[7], "5") {
			t.Errorf("expected second table's single row to be last line without trailing spacer, got %q", tableLines[7])
		}
	})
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
