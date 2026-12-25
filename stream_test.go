package glamour

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"charm.land/glamour/v2/ansi"
	"charm.land/glamour/v2/styles"
	"github.com/alecthomas/chroma/v3"
	"github.com/alecthomas/chroma/v3/lexers"
	xansi "github.com/charmbracelet/x/ansi"
)

// streamDocs are documents whose parts are easy to get wrong when they are
// rendered on their own.
var streamDocs = map[string]string{
	"blocks":                   "# Title\n\nSome *prose* that wraps around at the end of the line because it is long.\n\n> a quote\n> of two lines\n\n---\n\nSetext\n===\n\n    indented\n      code\n\n```go\nx := 1 // one\n```\n\n~~~\nplain\n~~~\nafter\n",
	"lists":                    "- a\n  - b\n    - c\n- d\n\n1. x\n   - y\n\n   more\n2. z\n\n5) five\n6) six\n\n- [ ] todo\n- [x] done\n  - sub\n\n* q\n\n  ```go\n  x := 1\n  ```\n* w\n\n  > quote\n\n* e\n\nend\n",
	"tables":                   "| a | b |\n|---|--:|\n| `one` | [two](https://example.com) |\n| three | a longer cell |\n\nend\n\n| only |\n|---|\n",
	"links":                    "A [ref] and [another][ref], ![pic](https://example.com/a.png).\n\n- in a [ref] list\n\n[ref]: https://example.com \"Title\"\n\nend [ref]\n",
	"visible html":             "<div>hello</div>\n\nworld\n\n<div>a</div>\n\n<div>b</div>\n\n- c\n\n<p>d</p>\n\n\te\n<div>f</div>\n",
	"hidden link":              "    m\n[b]: <x>\n\n<p>c\n",
	"html above list":          "<p>v</p>\n\n- - n\n- t\n\n<p>v</p>\n\n3. a\n4. b\n",
	"table before heading":     "[l](u) >\n[b]: <x> 't'\n|-|-|\n-\n\r [b]: <x> 't'\n\n",
	"html to code":             "<p>v</p>\n|-|-|     - m\n  more\n\n# h\n\n<!-- c -->\n[b]: <x> 't'\n    - m\n",
	"open style":               "- a\n  - \x1b[1mbold\n- c\n\n> \x1b[31mred\n\nnext\n\n- \x1b[31mred\n- x \x1b[0my\n- z\n",
	"open link":                "- a\n  - \x1b]8;;https://a.example\x1b\\link\n- c\n",
	"broken character in code": "日本\n\n\x1b[0m # h\n   *\n[a]\n\tcode\n\xc3 </div>\n\n[a]: https://a.example\n",
	"open sequence":            "~~~\n\x1b]8;;\n\x1b\\\n-\n\nx\n",
	"broken characters":        "|$x$|\xe6   -: |\n\nld|\xc3 -(\n\n>\xc3\n\n\x9b1mx\n",
	"summary":                  "<details>\n<summary>Click</summary>\n\nbody\n\n</details>\n\nend",
	"quoted code":              "> ```go\n> x := 1\n> ```\n\nafter\n\n- > ```\n  > y\n  > ```\n- b\n",
	"text above table":         "intro\n| a |\n|---|\n| b |\n\ne\n|\n-|\n-|\n",
	"html":                     "<details>\n\ntext\n\n<b>hi</b>\n\n<!-- note -->\n\n</details>\n\nend\n",
	"terms":                    "Term\n: what it means\n: also\n\nOther\n\n: loose\n\nend\n",
	"wide":                     "- 日本語のテキスト\n- emoji 👩‍👩‍👧 here\n\n日本語\n\nCRLF\r\n\r\n- one\r\n- two\r\n",
}

// newRenderers returns a TermRenderer and a StreamRenderer with the same
// options. They do without chroma's default formatter, which picks between
// equally close colors at random.
func newRenderers(tb testing.TB, options ...TermRendererOption) (*TermRenderer, *StreamRenderer) {
	tb.Helper()
	options = append([]TermRendererOption{WithStandardStyle("dark"), WithChromaFormatter("terminal16m")}, options...)
	r, err := NewTermRenderer(options...)
	if err != nil {
		tb.Fatal(err)
	}
	s, err := NewStreamRenderer(options...)
	if err != nil {
		tb.Fatal(err)
	}
	return r, s
}

func TestStreamRendererSameAsRender(t *testing.T) {
	t.Parallel()
	for _, style := range []string{"dark", "pink"} {
		for name, doc := range streamDocs {
			t.Run(style+"/"+name, func(t *testing.T) {
				r, s := newRenderers(t, WithStandardStyle(style), WithWordWrap(40))
				for end := range len(doc) + 1 {
					requireSame(t, r, s, doc[:end])
				}
			})
		}
	}
}

func TestStreamRendererOnFiles(t *testing.T) {
	files, err := filepath.Glob("testdata/issues/*.md")
	if err != nil {
		t.Fatal(err)
	}
	r, s := newRenderers(t)
	// Files follow each other in one renderer, as documents need not grow.
	for _, file := range append(files, "README.md") {
		doc, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		t.Run(filepath.Base(file), func(t *testing.T) {
			for part := range 20 {
				requireSame(t, r, s, string(doc[:len(doc)*(part+1)/20]))
			}
		})
	}
}

// requireSame checks that s renders doc as r does. Only the colors of a code
// block that is still open may differ.
func requireSame(t *testing.T, r *TermRenderer, s *StreamRenderer, doc string) {
	t.Helper()
	want, err := r.Render(doc)
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.Render(doc)
	if err != nil {
		t.Fatal(err)
	}
	if got != want && (len(doc) < 2<<10 || xansi.Strip(got) != xansi.Strip(want)) {
		t.Fatalf("after %q:\n got %q\nwant %q", doc[max(0, len(doc)-200):], got[max(0, len(got)-600):], want[max(0, len(want)-600):])
	}
}

func longCode(lang string) string {
	var b strings.Builder
	b.WriteString("Look:\n\n```" + lang + "\n")
	for i := range 120 {
		if lang == "" {
			fmt.Fprintf(&b, "line %d of a log that has no language\n", i)
			continue
		}
		fmt.Fprintf(&b, "func f%d() int {\n\treturn %d // number\n\n\t// more\n}\n\n", i, i)
	}
	return b.String()
}

func TestStreamRendererSplitsOpenCode(t *testing.T) {
	for _, lang := range []string{"go", ""} {
		t.Run("lang="+lang, func(t *testing.T) {
			r, s := newRenderers(t)
			doc := longCode(lang)
			for end := 0; end < len(doc); end += 211 {
				requireSame(t, r, s, doc[:end])
			}
			requireSame(t, r, s, doc+"```\n\nend")
		})
	}
}

func BenchmarkStream(b *testing.B) {
	const step = 24
	for name, doc := range map[string]string{
		"mixed": mixedDoc(60),
		"list":  strings.Repeat("- an item with `code` and **bold** words that explain a finding in detail\n", 130),
		"code":  longCode("go"),
		"table": "| file | why |\n|---|---|\n" + strings.Repeat("| `file.go` | it was **slow** |\n", 300),
	} {
		b.Run(name+"/full", func(b *testing.B) {
			r, _ := newRenderers(b, WithWordWrap(100))
			for b.Loop() {
				for end := len(doc) - 20*step; end < len(doc); end += step {
					_, _ = r.Render(doc[:end])
				}
			}
			b.ReportMetric(float64(b.Elapsed().Microseconds())/float64(b.N*20), "µs/update")
		})
		b.Run(name+"/stream", func(b *testing.B) {
			_, s := newRenderers(b, WithWordWrap(100))
			for b.Loop() {
				for end := len(doc) - 20*step; end < len(doc); end += step {
					_, _ = s.Render(doc[:end])
				}
			}
			b.ReportMetric(float64(b.Elapsed().Microseconds())/float64(b.N*20), "µs/update")
		})
	}
}

func TestStreamRendererSeesEdits(t *testing.T) {
	for name, docs := range map[string][2]string{
		"break in strikethrough": {"q\n\n~~a\nb~~\n\n~~a  \nb~~\n\nend", "q\n\n~~a  \nb~~\n\nend"},
		"break in image":         {"q\n\n![a\nb](u)\n\n![a  \nb](u)\n\nend", "q\n\n![a  \nb](u)\n\nend"},
		"label of a struck link": {"q\n\n~~www.a.com~~\n\n~~http://www.a.com~~\n\nend", "- q\n- ~~www.a.com~~\n- ~~http://www.a.com~~\n- end"},
		"list number":            {"1. a\n2. b", "5. a\n2. b"},
		"heading level":          {"# a\n\nb", "## a\n\nb"},
		"emphasis level":         {"*a*\n\nb", "**a**\n\nb"},
		"hard break":             {"a  \nb\n\nc", "a\nb\n\nc"},
		"link":                   {"[a](b)\n\nc", "[a](d)\n\nc"},
		"image":                  {"![a](b)\n\nc", "![a](d)\n\nc"},
		"link to image":          {"[a](b)\n\nc", "![a](b)\n\nc"},
		"autolink":               {"https://a.example\n\nc", "https://b.example\n\nc"},
		"language":               {"```go\nfunc a()\n```\n\nc", "```text\nfunc a()\n```\n\nc"},
		"code":                   {"\ta\n\nc", "\tb\n\nc"},
		"html":                   {"<p>a</p>\n\nc", "<p>b</p>\n\nc"},
		"inline html":            {"a<b>b</b>\n\nc", "a<b>d</b>\n\nc"},
		"alignment":              {"|aaa|\n|:--|\n|b|\n\nc", "|aaa|\n|--:|\n|b|\n\nc"},
		"link title":             {"|a|\n|-|\n|[b](c 'd')|\n\ne", "|a|\n|-|\n|[b](c 'f')|\n\ne"},
		"checkbox":               {"- [ ] a\n- b", "- [x] a\n- b"},
		"list kind":              {"- a\n- b", "1. a\n2. b"},
		"first block":            {"a\n\nb", "[c]: d\n\na\n\nb"},
		"last item":              {"- a\n- b", "- a"},
		"nested number":          {"- a\n\n  1. b\n- c", "- a\n\n  4. b\n- c"},
		"zero":                   {"- a\n- b", "0. a\n0. b"},
		"nested zero":            {"- a\n\n  - b\n- c", "- a\n\n  0. b\n- c"},
		"fenced code":            {"```\na\n```\n\nc", "```\nb\n```\n\nc"},
		"emoji":                  {":+1:\n\nc", ":-1:\n\nc"},
		"indentation":            {"a\n\n    x", "a\n\n      x"},
		"loose list":             {"- a\n- b\n", "- a\n- b\n\n- c"},
		"shorter":                {"a\n\nb\n\nc", "a"},
		"table":                  {"\ne\n|\n|-", "\n:\n|\n|-"},
		"number above html":      {"1. a\n2. b\n3. c\n<br>", "1. a\n\nb\n3. c\n<br>"},
		"item above html":        {"1. o\n1. o\n1. o\n<br>", "1. o\ntext\n1. o\n<br>"},
		"block above code":       {"# h\n    - m\n", "[b]: <x> 't'\n    - m\n"},
		"block order":            {"a\nb\n|-|-|\n-\n\nc", "a\n\n|-|-|\n-\n\nc"},
		"heading":                {"\ne\n|\n|-", "\ne\n|\n-|\n-"},
		"reference":              {"[a]\n\n[a]: https://example.com", "[a]\n\n[a]: https://example.org"},
	} {
		t.Run(name, func(t *testing.T) {
			r, s := newRenderers(t, WithEmoji())
			requireSame(t, r, s, docs[0])
			requireSame(t, r, s, docs[1])
		})
	}
}

func TestStreamRendererKeepsJSONTogether(t *testing.T) {
	r, s := newRenderers(t)
	// The commas would be errors in a chunk of their own.
	requireSame(t, r, s, "```json\n[\n"+strings.Repeat("  {\"key\": 1},\n", 1000))
}

func TestStreamRendererCustomStyles(t *testing.T) {
	const doc = "# Title\n\ntext\n\n- a\n- b\n  - c\n\n1. d\n2. e\n\n```\n"
	list := func(p ansi.StylePrimitive) *ansi.StyleConfig {
		return &ansi.StyleConfig{List: ansi.StyleList{StyleBlock: ansi.StyleBlock{StylePrimitive: p}}}
	}
	code := func(p ansi.StylePrimitive) *ansi.StyleConfig {
		return &ansi.StyleConfig{CodeBlock: ansi.StyleCodeBlock{StyleBlock: ansi.StyleBlock{StylePrimitive: p}}}
	}
	for name, style := range map[string]*ansi.StyleConfig{
		"empty":             {},
		"list block prefix": list(ansi.StylePrimitive{BlockPrefix: "LP"}),
		"list block suffix": list(ansi.StylePrimitive{BlockSuffix: "\n"}),
		"list prefix":       list(ansi.StylePrimitive{Prefix: "P"}),
		"list suffix":       list(ansi.StylePrimitive{Suffix: "S"}),
		"code prefix":       code(ansi.StylePrimitive{Prefix: "P"}),
		"code format":       code(ansi.StylePrimitive{Format: "<{{.text}}>"}),
		"document prefix":   {Document: ansi.StyleBlock{StylePrimitive: ansi.StylePrimitive{Prefix: "P"}}},
	} {
		t.Run(name, func(t *testing.T) {
			r, s := newRenderers(t, WithStyles(*style), WithWordWrap(40))
			for end := range len(doc) + 1 {
				requireSame(t, r, s, doc[:end])
			}
			requireSame(t, r, s, doc+strings.Repeat("some code\n\n", 500))
		})
	}
}

// TestStreamRendererOnRandomDocuments streams and edits documents made of
// parts that affect each other.
func TestStreamRendererOnRandomDocuments(t *testing.T) {
	parts := []string{
		"text", "*", "**b**", "~~s", "s~~", "~~www.a.com~~", "~~http://www.a.com~~", "![p", "q](u)", "`c`", "[a]", "[a]: https://a.example", "[b]: <x> 't'", "[l](u)", "# h", "===", "---", "-", ">", "> q",
		"- i", "  - n", "    - m", "* s", "1. o", "7) p", "- [ ] t", "  more", "\tcode", "```go", "```", "~~~", "x := 1", "> ```", "- > ```",
		"|", "|-", "|a|b|", "|-|-|", "<div>", "</div>", "<p>v</p>", "<!-- c -->", "<br>", ": d", "\\", "  ", "\t", "日本", "\x1b[31mr", "\x1b[0m", "\x1b]8;;u\x1b\\l", "\xc3", "👩‍👩‍👧", "\r",
	}
	rounds := 150
	if n, err := strconv.Atoi(os.Getenv("STREAM_ROUNDS")); err == nil {
		rounds = n
	}
	rnd := rand.New(rand.NewPCG(1, 1))
	for range rounds {
		style := []string{"dark", "pink", "notty", "dracula"}[rnd.IntN(4)]
		options := []TermRendererOption{WithStandardStyle(style), WithWordWrap([]int{0, 7, 12, 40}[rnd.IntN(4)])}
		if rnd.IntN(3) == 0 {
			options = append(options, WithPreservedNewLines())
		}
		r, s := newRenderers(t, options...)
		var doc strings.Builder
		for range 2 + rnd.IntN(14) {
			doc.WriteString(parts[rnd.IntN(len(parts))])
			doc.WriteString([]string{"\n", "\n", "\n\n", " "}[rnd.IntN(4)])
			requireSame(t, r, s, doc.String())
		}
		lines := strings.SplitAfter(doc.String(), "\n")
		lines[rnd.IntN(len(lines))] = parts[rnd.IntN(len(parts))] + "\n"
		requireSame(t, r, s, strings.Join(lines, ""))
	}
}

func TestStreamRendererKeepsWideCharactersInOpenCode(t *testing.T) {
	for _, emoji := range []string{"👩‍👩‍👧", "⚠️", "🇺🇸", "👍🏽", "é"} {
		r, s := newRenderers(t, WithWordWrap(80))
		requireSame(t, r, s, "```go\nvar s = `\n"+
			strings.Repeat("some raw text here\n", 120)+"\n"+strings.Repeat(emoji, 30)+"\n`\n")
	}
}

func TestStreamRendererRecoversFromErrors(t *testing.T) {
	style := styles.DarkStyleConfig
	style.Text.Format = `{{if eq .text "x"}}{{template "nope"}}{{end}}{{.text}}`
	r, s := newRenderers(t, WithStyles(style))
	fresh, err := NewTermRenderer(WithStyles(style), WithChromaFormatter("terminal16m"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Render("a\n\n- b\n\n> x"); err == nil {
		t.Fatal("want an error")
	}
	if _, err := r.Render("a\n\n- b\n\n> x"); err == nil {
		t.Fatal("want an error")
	}
	requireSame(t, fresh, s, "zz\n\n- q\n\nnew")
	requireSame(t, r, s, "zz\n\n- q\n\nnew")
}

func TestImagesOfTheLastDocumentAreForgotten(t *testing.T) {
	style := styles.DarkStyleConfig
	style.Text.Format = `{{if eq .text "x"}}{{template "nope"}}{{end}}{{.text}}`
	image, err := filepath.Abs("ansi/testdata/TestImageProtocol/test.png")
	if err != nil {
		t.Fatal(err)
	}
	options := []TermRendererOption{WithStyles(style), WithImageProtocol(ansi.ImageProtocolKittyPlaceholders)}
	r, s := newRenderers(t, options...)
	fresh, _ := newRenderers(t, options...)
	want, err := fresh.Render("clean")
	if err != nil {
		t.Fatal(err)
	}
	for name, r := range map[string]interface {
		Render(markdown string) (string, error)
		GraphicsCommands() []string
	}{"TermRenderer": r, "StreamRenderer": s} {
		t.Run(name, func(t *testing.T) {
			for range 3 {
				if _, err := r.Render("![i](" + image + ")"); err != nil {
					t.Fatal(err)
				}
				if n := len(r.GraphicsCommands()); n == 0 || n > 2 {
					t.Fatalf("got %d commands for one image", n)
				}
			}
			if _, err := r.Render("![i](" + image + ")\nx"); err == nil {
				t.Fatal("want an error")
			}
			if got, err := r.Render("clean"); err != nil || got != want {
				t.Fatalf("got %q, %v", got, err)
			}
			if n := len(r.GraphicsCommands()); n != 0 {
				t.Fatalf("got %d commands without an image", n)
			}
		})
	}
}

// TestStreamRendererWithCodeThatFails has a lexer fail in one part of a long
// code block. While it is open the other parts keep their colors.
func TestStreamRendererWithCodeThatFails(t *testing.T) {
	const name = "fails-on-bang"
	lexers.Register(chroma.MustNewLexer(&chroma.Config{Name: name}, func() chroma.Rules {
		return chroma.Rules{"root": {
			{Pattern: `!`, Type: chroma.Text, Mutator: chroma.MutatorFunc(func(*chroma.LexerState) error {
				return errors.New("cannot go on")
			})},
			{Pattern: `[a-z]+`, Type: chroma.Keyword},
			{Pattern: `[^a-z!]+`, Type: chroma.Text},
		}}
	}))
	part := strings.Repeat("some code\n", 250) + "\n"
	doc := "```" + name + "\n" + part + "a ! here\n" + part + part

	r, s := newRenderers(t)
	for end := 0; end < len(doc); end += 97 {
		requireSame(t, r, s, doc[:end])
	}
	doc += "```\n\nafter\n"
	want, err := r.Render(doc)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := s.Render(doc); err != nil || got != want {
		t.Fatalf("the closed block is not the same, error %v", err)
	}
}
