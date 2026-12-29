package glamour

import (
	"math/rand/v2"
	"strings"
	"testing"
	"unicode/utf8"

	"charm.land/glamour/v2/ansi"
	xansi "github.com/charmbracelet/x/ansi"
)

// requireOnlyStylesAndLinks fails if out has a control sequence that Glamour
// does not write itself.
func requireOnlyStylesAndLinks(t *testing.T, markdown, out string) {
	t.Helper()
	p := xansi.NewParser()
	bad := ""
	p.SetHandler(xansi.Handler{
		Print: func(r rune) {
			if r >= 0x80 && r <= 0x9f {
				bad = "a control character"
			}
		},
		Execute: func(b byte) {
			if b != '\n' && b != '\t' {
				bad = "a control character"
			}
		},
		HandleCsi: func(cmd xansi.Cmd, _ xansi.Params) {
			if cmd != 'm' {
				bad = "a control sequence"
			}
		},
		HandleOsc: func(cmd int, _ []byte) {
			if cmd != 8 {
				bad = "an operating system command"
			}
		},
		HandleEsc: func(cmd xansi.Cmd) { bad = "an escape sequence" },
		HandleDcs: func(xansi.Cmd, xansi.Params, []byte) { bad = "a device control string" },
		HandlePm:  func([]byte) { bad = "a privacy message" },
		HandleApc: func([]byte) { bad = "an application command" },
		HandleSos: func([]byte) { bad = "a string" },
	})
	p.Parse([]byte(out))
	if bad == "" && strings.Contains(out, "\x1b[31;5m") {
		bad = "a style"
	}
	if bad != "" {
		t.Fatalf("%q renders as %q, with %s from the document", markdown, out, bad)
	}
}

// evils are commands as a document can contain them.
var evils = []string{
	"\x1b]52;c;evil\x07", "\x1b]2;evil\x1b\\", "\x1b[2J", "\x1b[31;5m", "\x1bc", "\x1bPevil\x1b\\", "\x1b_evil\x07",
	"\x9d52;c;evil\x9c", "\u009d52;c;evil\u009c", "\u009b2J", "\r", "\b", "\x7f", "\x00",
	"&#27;]52;c;evil&#7;", "&#x1b;[2J", "&#x9d;52;c;evil&#x9c;", "&#155;2J", "&#13;", "&#8;",
}

func TestDocumentsCannotSendTerminalCommands(t *testing.T) {
	documents := map[string]string{
		"text": "a @ b", "bold": "**a @ b**", "nested": "~~&**#27;**[2J @~~", "code": "`a @ b`",
		"code block": "```go\nx := 1 // @\n```", "plain block": "```\n@\n```", "language": "```@\nx\n```", "indented block": "    a @",
		"heading": "# a @", "list": "- a @\n  - @", "list blocks": "10. a @\n\n    @\n    > @\n\n    - @\n\n    ```\n    @\n    ```", "task": "- [ ] @", "quote": "> @", "strikethrough": "~~a @~~",
		"table": "|a @|\n|-|\n|@|", "table link": "|a|\n|-|\n|[a @](http://e.com/@ \"@\")|", "table image": "|a|\n|-|\n|![a @](http://e.com/@)|",
		"link": "[a @](http://e.com)", "URL": "[a](<http://e.com/@>)", "reference": "[a][b @]\n\n[b @]: <http://e.com/@> \"@\"", "autolink": "<http://e.com/@>", "bare URL": "http://e.com/@",
		"image": "![a @](<http://e.com/@>)", "HTML": "<p title=\"@\">@</p>", "inline HTML": "a <b title=\"@\">@</b>", "HTML image": "<img src=\"@\" alt=\"@\">",
		"definition": "a @\n: b @", "emoji": ":@: :smile:",
	}
	for name, r := range controlsRenderers(t) {
		for _, document := range documents {
			for _, evil := range evils {
				markdown := strings.ReplaceAll(document, "@", evil)
				out, err := r.Render(markdown)
				if err != nil {
					t.Fatal(err)
				}
				requireOnlyStylesAndLinks(t, name+": "+markdown, out)
			}
		}
	}
}

// controlsRenderers returns renderers whose output has no commands of their own.
// The documents have no images that can be loaded.
func controlsRenderers(t *testing.T) map[string]*TermRenderer {
	t.Helper()
	renderers := map[string]*TermRenderer{}
	for name, options := range map[string][]TermRendererOption{
		"dark":         {WithStandardStyle("dark"), WithEmoji()},
		"notty":        {WithStandardStyle("notty")},
		"narrow":       {WithStandardStyle("ascii"), WithWordWrap(12)},
		"templates":    {WithStylesFromJSONBytes([]byte(`{"text": {"format": "{{Right .text 3}}"}, "code": {"format": "{{Left .text 3}}"}}`))},
		"kitty":        {WithStandardStyle("dark"), WithImageProtocol(ansi.ImageProtocolKitty)},
		"sixel":        {WithStandardStyle("notty"), WithImageProtocol(ansi.ImageProtocolSixel)},
		"placeholders": {WithStandardStyle("dark"), WithImageProtocol(ansi.ImageProtocolKittyPlaceholders)},
	} {
		r, err := NewTermRenderer(options...)
		if err != nil {
			t.Fatal(err)
		}
		renderers[name] = r
	}
	return renderers
}

func TestTemplatesCannotSplitCharacters(t *testing.T) {
	// The second byte of this letter starts a control sequence.
	const markdown = "\u011b2J"
	for _, format := range []string{"{{slice .text 1}}", "{{Right .text 3}}", "{{Mid .text 1}}"} {
		r, err := NewTermRenderer(WithStylesFromJSONBytes([]byte(`{"text": {"format": "` + format + `"}}`)))
		if err != nil {
			t.Fatal(err)
		}
		out, err := r.Render(markdown)
		if err != nil {
			t.Fatal(err)
		}
		if !utf8.ValidString(out) {
			t.Errorf("%s: %q renders as %q", format, markdown, out)
		}
	}
}

func TestLineBreaksInImageURLs(t *testing.T) {
	r := controlsRenderers(t)["kitty"]
	const markdown = "</p><img src=\"a#b\nc\">"
	out, err := r.Render(markdown)
	if err != nil {
		t.Fatal(err)
	}
	requireOnlyStylesAndLinks(t, markdown, out)
	if !strings.Contains(xansi.Strip(out), "a#bc") {
		t.Fatalf("no URL in %q", out)
	}
}

func TestRandomDocumentsCannotSendTerminalCommands(t *testing.T) {
	parts := append([]string{
		"a", " ", "\n", "\n\n", "*", "**", "`", "```\n", "~~", "[", "](", ")", "<", ">", "|", "|-|\n", "- ", "> ", "# ", "&", "#27;", "&#", "27", ";", "\\", "\x1b", "\u009b", "\x9b", "\x07", "http://e.com/", "!", "<p>", "</p>", "\t", "é", "\xc2",
	}, evils...)
	for name, r := range controlsRenderers(t) {
		rnd := rand.New(rand.NewPCG(1, 2)) //nolint:gosec
		for range 2000 {
			var b strings.Builder
			for range 1 + rnd.IntN(25) {
				b.WriteString(parts[rnd.IntN(len(parts))])
			}
			out, err := r.Render(b.String())
			if err != nil {
				t.Fatal(err)
			}
			requireOnlyStylesAndLinks(t, name+": "+b.String(), out)
		}
	}
}

func TestTerminalCommandsAreNotShown(t *testing.T) {
	r, err := NewTermRenderer(WithStandardStyle("notty"))
	if err != nil {
		t.Fatal(err)
	}
	want, err := r.Render("Install it.\n\nAnd **run** it.")
	if err != nil {
		t.Fatal(err)
	}
	for _, evil := range []string{"\x1b]52;c;Zm9v\x07", "\x1b[31m", "&#27;]52;c;Zm9v&#7;", "&#27;[2J"} {
		got, err := r.Render("Install" + evil + " it.\n\nAnd **run" + evil + "** it.")
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("%q: got %q, want %q", evil, got, want)
		}
	}
}

func TestCommandsWrittenWithEntitiesAreNotShown(t *testing.T) {
	r, err := NewTermRenderer(WithStandardStyle("notty"))
	if err != nil {
		t.Fatal(err)
	}
	for markdown, want := range map[string]string{
		"a&#27;[2Jb":                    "ab",
		"a&#27;[31mred&#27;[0mb":        "aredb",
		"Install&#27;]52;c;Zm9v&#7;it.": "Installit.",
		"# a&#x1b;[2Jb":                 "# ab",
		"- a&#27;[2Jb\n  c":             "• ab c",
		"|a&#27;[2Jb|\n|-|":             "ab",
		"a&#27;[2Jb [c](http://e.com)":  "ab c http://e.com",
	} {
		out, err := r.Render(markdown)
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(strings.Fields(strings.Trim(xansi.Strip(out), "\n -─")), " "); got != want {
			t.Errorf("%q: got %q, want %q", markdown, got, want)
		}
	}
}

func TestLineBreaksAreKept(t *testing.T) {
	r, err := NewTermRenderer(WithStandardStyle("notty"))
	if err != nil {
		t.Fatal(err)
	}
	const markdown = "# a\n\nb\n\n```\nc\n\td\n```\n"
	want, err := r.Render(markdown)
	if err != nil {
		t.Fatal(err)
	}
	for _, end := range []string{"\r\n", "\r"} {
		got, err := r.Render(strings.ReplaceAll(markdown, "\n", end))
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("with %q: got %q, want %q", end, got, want)
		}
	}
}
