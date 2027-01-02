package glamour

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestFootnotes(t *testing.T) {
	const base = "https://example.org/docs/"
	r, err := NewTermRenderer(WithFootnotes(), WithBaseURL(base), WithWordWrap(0))
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name, input, want string
	}{
		{
			"one word definition",
			"Foo[^a] bar.\n\n[^a]: baz",
			"Foo[^1] bar.\n\n[^1] baz",
		},
		{
			"first reference determines order",
			"A[^b] then B[^a] and A[^b].\n\n[^a]: second note\n\n[^unused]: ignored\n\n[^b]: first",
			"A[^1] then B[^2] and A[^1].\n\n[^1] first\n[^2] second note",
		},
		{
			"inline formatting and multiple paragraphs",
			"**Read[^more]**\n\n[^more]: A *longer* note.\n\n    Another paragraph.",
			"Read[^1]\n\n[^1] A longer note.\n\nAnother paragraph.",
		},
		{
			"actual links still resolve",
			"See [guide][g][^n].\n\n[g]: guide\n\n[^n]: [source](src)",
			"See guide " + base + "guide[^1].\n\n[^1] source " + base + "src",
		},
		{
			"empty definition",
			"Hi[^e] and you[^t].\n\n[^e]:\n\n[^t]: second",
			"Hi[^1] and you[^2].\n\n[^1]\n[^2] second",
		},
		{
			"definition starting with a list",
			"Foo[^x], bar[^y].\n\n[^x]: - yes\n    - no\n\n[^y]: after",
			"Foo[^1], bar[^2].\n\n[^1]\n\nyes\nno\n[^2] after",
		},
		{
			"strikethrough",
			"~~bar[^one]~~ ends\n\n[^one]: first",
			"bar[^1] ends\n\n[^1] first",
		},
		{
			"undefined and literal references",
			"Missing[^unknown] and `[^literal]`.",
			"Missing[^unknown] and [^literal].",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, err := r.Render(tc.input)
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.TrimSpace(ansi.Strip(out)); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestTableFootnotes(t *testing.T) {
	r, err := NewTermRenderer(WithFootnotes(), WithWordWrap(0))
	if err != nil {
		t.Fatal(err)
	}
	out, err := r.Render("T|C\n---|---\n[foo[^note]](url) | second\n\n[^note]: first")
	if err != nil {
		t.Fatal(err)
	}
	got := ansi.Strip(out)
	for _, want := range []string{"foo[^1][1]", "[1]: foo[^1]", "[^1] first"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %q", want, got)
		}
	}
}

func TestFootnotesAreOptIn(t *testing.T) {
	r, err := NewTermRenderer(WithBaseURL("https://example.org/"))
	if err != nil {
		t.Fatal(err)
	}
	out, err := r.Render("foo[^ref]\n\n[^ref]: path")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(ansi.Strip(out), "https://example.org/path") {
		t.Errorf("expected the reference link to be preserved, got %q", out)
	}
}

func TestFootnoteWrapping(t *testing.T) {
	// An option bundle can also enable footnotes. Include the label only once.
	r, err := NewTermRenderer(WithFootnotes(), WithOptions(WithFootnotes()), WithWordWrap(20))
	if err != nil {
		t.Fatal(err)
	}
	out, err := r.Render("Hi[^test] there.\n\n[^test]: The quick brown fox jumps over the lazy dog.")
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(ansi.Strip(out)), "\n")
	for i := range lines {
		lines[i] = strings.TrimSpace(lines[i])
	}
	const want = "Hi[^1] there.\n\n[^1] The quick brown\nfox jumps over the\nlazy dog."
	if got := strings.Join(lines, "\n"); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
