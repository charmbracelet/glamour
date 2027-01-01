package ansi

import (
	"bytes"
	"encoding/json"
	"math/rand/v2"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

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

// renderList renders markdown, and returns its lines without styles and
// trailing blanks. Blank lines at the start and the end are left out.
func renderList(t *testing.T, options Options, markdown string) string {
	t.Helper()
	md := goldmark.New(goldmark.WithExtensions(extension.GFM, extension.DefinitionList))
	md.SetRenderer(renderer.NewRenderer(renderer.WithNodeRenderers(
		util.Prioritized(NewRenderer(options), 1000),
	)))
	var out bytes.Buffer
	if err := md.Convert([]byte(markdown), &out); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(xansi.Strip(out.String()), "\n")
	for i, line := range lines {
		if width := xansi.StringWidth(line); options.WordWrap > 0 && width > options.WordWrap {
			t.Errorf("%q: line of %d cells at width %d: %q", markdown, width, options.WordWrap, line)
		}
		lines[i] = strings.TrimRight(line, " ")
	}
	return strings.Trim(strings.Join(lines, "\n"), "\n")
}

func listStyles() StyleConfig {
	bar, one := "| ", uint(1)
	return StyleConfig{
		List:        StyleList{LevelIndent: 2},
		Item:        StylePrimitive{BlockPrefix: "* "},
		Enumeration: StylePrimitive{BlockPrefix: ". "},
		Task:        StyleTask{Ticked: "[x] ", Unticked: "[ ] "},
		BlockQuote:  StyleBlock{Indent: &one, IndentToken: &bar},
	}
}

func TestHangingIndent(t *testing.T) {
	two, token := uint(2), "> "
	for name, tt := range map[string]struct {
		width          int
		change         func(*Options)
		markdown, want string
	}{
		"bullet":     {12, nil, "- aaa bbb ccc ddd", "* aaa bbb\n  ccc ddd"},
		"task":       {12, nil, "- [x] aaa bbb ccc", "[x] aaa bbb\n    ccc"},
		"paragraphs": {12, nil, "- aaa bbb ccc\n\n  ddd eee fff", "* aaa bbb\n  ccc\n  ddd eee\n  fff"},
		"9 to 10": {
			12, nil, "9. aaa bbb ccc\n10. aaa bbb ccc",
			"9. aaa bbb\n   ccc\n10. aaa bbb\n    ccc",
		},
		"starts at 0": {12, nil, "0. a\n1. b", "0. a\n1. b"},
		"nested": {
			12, nil, "- aaa bbb ccc\n  - ddd eee fff\n- g",
			"* aaa bbb\n  ccc\n  * ddd eee\n    fff\n* g",
		},
		"nested keeps its column under a wide marker": {
			14, nil, "10. aaa bbb ccc\n    - ddd eee fff\n\n    ggg hhh iii",
			"10. aaa bbb\n    ccc\n  * ddd eee\n    fff\n\n    ggg hhh\n    iii",
		},
		"nested in an empty item": {12, nil, "- - a\n  - b", "*\n  * a\n  * b"},
		"empty items":             {12, nil, "-\n- a\n-", "*\n* a\n*"},
		"quote":                   {14, nil, "- a\n\n  > bbb ccc ddd eee", "* a\n  | bbb ccc\n  | ddd eee"},
		"list in a quote": {
			16, nil, "- a\n\n  > - bbb ccc ddd eee",
			"* a\n  |\n  |   * bbb ccc\n  |     ddd eee",
		},
		"code": {14, nil, "- a\n\n  ```\n  bbb ccc ddd eee\n  ```", "* a\n  bbb ccc ddd\n  eee"},
		"code with a margin": {
			14, func(o *Options) { o.Styles.CodeBlock.Margin = &two },
			"- a\n\n  ```\n  b\n  ```\n10. c\n\n    ```\n    d\n    ```",
			"* a\n  b\n\n\n10. c\n    d",
		},
		"table": {
			14, nil, "- a\n\n  |b|c|\n  |-|-|\n  |d|e|",
			"* a\n   b    │ c\n  ──────┼─────\n   d    │ e",
		},
		"long word":   {8, nil, "- abcdefghijklmn", "* abcdef\n  ghijkl\n  mn"},
		"wide text":   {9, nil, "- 日本語日本語", "* 日本語\n  日本語"},
		"hard breaks": {20, nil, "- a  \n  b\\\n  c", "* a\n  b\n  c"},
		"link":        {14, nil, "- [a](http://e.com) b", "* a http://e.\n  com b"},
		"kept newlines": {
			20, func(o *Options) { o.PreserveNewLines = true },
			"- a\n  b\n  - c\n    d", "* a\n  b\n  * c\n    d",
		},
		"indent token": {
			14, func(o *Options) { o.Styles.List.Indent, o.Styles.List.IndentToken = &two, &token },
			"- aaa bbb ccc ddd", "> > * aaa bbb\n> >   ccc ddd",
		},
		"nested without an indent": {
			12, func(o *Options) { o.Styles.List.LevelIndent = 0 },
			"- a\n  - bbb ccc ddd", "* a\n* bbb ccc\n  ddd",
		},
		"marker of two lines": {
			12, func(o *Options) { o.Styles.Item.BlockPrefix = "==\n- " },
			"- aaa bbb ccc ddd", "==\n- aaa bbb\n  ccc ddd",
		},
		"no room beside the marker": {4, nil, "- [x] ab cd", "[x]\nab\ncd"},
		"numbered tasks": {
			14, nil, "9. [x] aaa bbb ccc\n10. [ ] aaa bbb ccc\n\n    ddd eee",
			"9. [x] aaa bbb\n       ccc\n10. [ ] aaa\n        bbb\n        ccc\n        ddd\n        eee",
		},
		"nested numbered tasks": {
			14, nil, "- a\n\n  3. [x] b\n  4. [ ] ccc ddd",
			"* a\n  3. [x] b\n  4. [ ] ccc\n         ddd",
		},
		"HTML": {
			12, nil, "10. a\n\n    <p>bbb ccc ddd</p>\n\n    <p>e</p>\n\n    f",
			"10. a\n    bbb ccc\n    ddd\n    e\n    f",
		},
		"HTML first":      {12, nil, "- <p>aaa bbb ccc</p>\n- b", "* aaa bbb\n  ccc\n* b"},
		"nested HTML":     {12, nil, "- a\n  - b\n\n    <p>ccc ddd eee</p>", "* a\n  * b\n    ccc ddd\n    eee"},
		"HTML after list": {12, nil, "10. a\n    - b\n\n    <p>ccc ddd eee</p>", "10. a\n  * b\n    ccc ddd\n    eee"},
		"line break tags": {
			12, nil, "10. a<br>bbb ccc ddd\n    - e<br>fff ggg hhh",
			"10. a\n    bbb ccc\n    ddd\n  * e\n    fff ggg\n    hhh",
		},
		"line break tag in HTML": {12, nil, "- [x] a\n\n  <p>b<br>ccc ddd eee</p>", "[x] a\n    b\n    ccc ddd\n    eee"},
		"line break tag in a numbered task": {
			20, nil, "1. [x] a<br>b", "1. [x] a\n       b",
		},
		"quote with a margin": {
			16, func(o *Options) { o.Styles.BlockQuote.Margin = &two },
			"10. a\n\n    > bbb ccc ddd", "10. a\n      | bbb\n      | ccc\n      | ddd",
		},
		"heading with a margin": {
			16, func(o *Options) { o.Styles.Heading.Margin = &two },
			"- a\n\n  # bbb ccc ddd eee", "* a\n    bbb ccc\n    ddd eee",
		},
		"no wrapping": {
			0, nil, "10. aaa bbb ccc ddd eee  \n    b\n\n    > c\n\n    - d\n\n    e",
			"10. aaa bbb ccc ddd eee\n    b\n    | c\n\n  * d\n\n    e",
		},
	} {
		t.Run(name, func(t *testing.T) {
			options := Options{WordWrap: tt.width, Styles: listStyles()}
			if tt.change != nil {
				tt.change(&options)
			}
			if got := renderList(t, options, tt.markdown); got != tt.want {
				t.Fatalf("got\n%s\nwant\n%s", got, tt.want)
			}
		})
	}
}

// TestHangingIndentHasTheBackground checks each cell of a list on a document
// with a background.
func TestHangingIndentHasTheBackground(t *testing.T) {
	background := "52"
	styles := listStyles()
	styles.Document.BackgroundColor = &background
	const width = 14
	screen, rows := renderCells(t, Options{WordWrap: width, Styles: styles},
		"- aaa bbb ccc ddd\n\n  eee fff ggg\n  - hhh iii jjj kkk\n\n  lll mmm nnn")
	for y := range rows - 1 {
		for x := range width {
			if screen.CellAt(x, y).Style.Bg == nil {
				t.Errorf("no background at %d,%d: %q", x, y, screen.Line(y).String())
			}
		}
	}
}

// notText matches all that is not from the words of TestListsKeepTheirText.
var notText = regexp.MustCompile(`[^a-t日]+`)

// TestListsKeepTheirText renders random lists at many widths, with each word
// in them made of letters that no marker has.
func TestListsKeepTheirText(t *testing.T) {
	plain := listStyles()
	b, err := os.ReadFile("../styles/dark.json")
	if err != nil {
		t.Fatal(err)
	}
	var dark StyleConfig
	if err := json.Unmarshal(b, &dark); err != nil {
		t.Fatal(err)
	}

	rnd := rand.New(rand.NewPCG(1, 2)) //nolint:gosec
	for range 1500 {
		var doc strings.Builder
		var want string
		words := func(n int) string {
			var s []string
			for range n {
				word := "日"
				for range 1 + rnd.IntN(6) {
					word += string(rune('a' + rnd.IntN(20)))
				}
				want += word
				s = append(s, word)
			}
			return strings.Join(s, " ")
		}
		var list func(indent string, depth int)
		list = func(indent string, depth int) {
			marker := []string{"- ", "9. ", "- [x] ", "100. "}[rnd.IntN(4)]
			inner := indent + strings.Repeat(" ", len(strings.TrimSuffix(marker, "[x] ")))
			for range 1 + rnd.IntN(3) {
				doc.WriteString(indent + marker + words(1+rnd.IntN(8)) + "\n")
				for range rnd.IntN(3) {
					switch rnd.IntN(4) {
					case 0:
						doc.WriteString("\n" + inner + words(1+rnd.IntN(8)) + "\n")
					case 1:
						doc.WriteString("\n" + inner + "> " + words(1+rnd.IntN(8)) + "\n")
					case 2:
						doc.WriteString("\n" + inner + "```\n" + inner + words(1+rnd.IntN(8)) + "\n" + inner + "```\n")
					case 3:
						if depth < 5 {
							doc.WriteString("\n")
							list(inner, depth+1)
						}
					}
				}
			}
		}
		list("", 0)
		for _, styles := range []*StyleConfig{&plain, &dark} {
			options := Options{WordWrap: []int{0, 12, 20, 40, 80}[rnd.IntN(5)], Styles: *styles}
			out := renderList(t, options, doc.String())
			got := notText.ReplaceAllString(out, "")
			if got != want {
				t.Fatalf("at width %d, %q has the text %q, not %q", options.WordWrap, doc.String(), got, want)
			}
		}
	}
}

func TestDefinitionListInAnItemFits(t *testing.T) {
	// The dark style pads its lines, so one that is joined to another shows.
	for in, width := range map[string]int{
		"- xxxxx xxx xxxxxxxx xxxxxx x\n\n  T\n  : d": 20,
		"- 100. T\n       : aa":                       12,
		"- T\n  : aa":                                 4,
	} {
		out, _ := renderImage(t, Options{WordWrap: width}, in)
		for _, line := range strings.Split(out, "\n") {
			if got := xansi.StringWidth(line); got > width {
				t.Errorf("%q: %q is %d cells wide", in, xansi.Strip(line), got)
			}
		}
	}
}

// A definition list after the text of an item starts on the next line.
func TestDefinitionListInAnItemAddsNoBlankLine(t *testing.T) {
	// The style adds nothing between a term and its description.
	got := renderList(t, Options{WordWrap: 40, Styles: listStyles()}, "- a\n\n  T\n  : d")
	if want := "* a\n  Td"; got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

// TestDeepListsAreFast guards against wrapping a line again in each list around
// it, which took a minute for some documents. It compares a deep list with a
// flat one of the same text, as the time itself depends on the machine.
func TestDeepListsAreFast(t *testing.T) {
	const levels = 200
	render := func(indent string) time.Duration {
		var doc strings.Builder
		for i := range levels {
			doc.WriteString(strings.Repeat(indent, i) + "- " + strings.Repeat("some words that wrap ", 100) + "\n")
		}
		// The fastest of a few runs, as other processes can slow one down.
		var fastest time.Duration
		for i := range 3 {
			start := time.Now()
			out := renderList(t, Options{WordWrap: 500, Styles: listStyles()}, doc.String())
			if took := time.Since(start); i == 0 || took < fastest {
				fastest = took
			}
			if got := strings.Count(out, "*"); got != levels {
				t.Fatalf("got %d items", got)
			}
		}
		return fastest
	}
	flat, deep := render(""), render("  ")
	t.Logf("flat: %s, deep: %s", flat, deep)
	if deep > 20*flat {
		t.Fatalf("a deep list took %s, and a flat one %s", deep, flat)
	}
}
