package ansi

import (
	"strings"
	"testing"

	xansi "github.com/charmbracelet/x/ansi"
)

func TestHTMLImagesAreShownAsLinks(t *testing.T) {
	for in, want := range map[string]string{
		`<img src="http://x.y/a.png" alt="pic">`:                                     "Image: pic → http://x.y/a.png",
		`<IMG alt="a > b" SRC=a.png>`:                                                "Image: a > b → a.png",
		`<img alt="only alt">`:                                                       "Image: only alt",
		`<img src="http://e.com/?a=1&amp;copy=2" alt="&amp;lt;b">`:                   "Image: &lt;b → http://e.com/?a=1&copy=2",
		`<div><object><img src="a.png" alt="p"></object><iframe></iframe>text</div>`: "text",
		`<div><script>hidden</script>shown &amp;amp; <b>bold</b></div>`:              "shown &amp; bold",
		`<img>`: "",
		`before <img src="a.png" alt="pic"> after`:                   "before Image: pic → a.png after",
		`<a href="http://e.com"><img src="a.png" alt="badge"></a> b`: "Image: badge → a.png b",
		"<p>\n<img src='a.png' alt='one'>\n<b>Some text</b>\n</p>":   "Image: one → a.png Some text",
		`<!-- <img src="hidden.png"> -->`:                            "",
		`<img src="a.png" alt="x &amp; &#27;[2Jy">`:                  "Image: x & y → a.png",
		`<img src="a&#27;]52;c;Zm9v&#7;b.png">`:                      "ab.png",
		"`<img src=\"a.png\">`":                                      `<img src="a.png">`,
		"| h |\n|---|\n| <img src=\"a.png\" alt=\"pic\"> |":          "h Image: pic → a.png",
	} {
		out, _ := renderImage(t, Options{WordWrap: 80}, in)
		if strings.Contains(out, "\x1b[2J") || strings.Contains(out, "\x1b]52") {
			t.Errorf("%s: a command reaches the terminal: %q", in, out)
		}
		text := strings.ReplaceAll(strings.ReplaceAll(xansi.Strip(out), "─", " "), "\u00a0", " ")
		if got := strings.Join(strings.Fields(text), " "); got != want {
			t.Errorf("%s: got %q, want %q", in, got, want)
		}
	}
}

func TestHTMLBlocksAreOnTheirOwnLines(t *testing.T) {
	for in, want := range map[string]string{
		"<div>\na\n</div>\n\n<div>\nb\n</div>":             "a\nb",
		"<div>a</div>\n\n<!-- c -->\n\n<div>b</div>":       "a\nb",
		"<!-- c -->\n\n<div>a</div>":                       "a",
		"a\n\n<div>b</div>\n\nc":                           "a\nb\nc",
		"> <div>a</div>\n>\n> <div>b</div>":                "│ a\n│ b",
		"- a\n  <pre>b</pre>\n  c":                         "• a\n  b\n  c",
		"- a\n\n  <div>b</div>\n\n  <div>c</div>\n\n  d":   "• a\n  b\n  c\n  d",
		"- a\n  <!-- c -->\n  b":                           "• a\n  b",
		"- a\n\n  - n\n\n  <p>x</p>\n\n  <p>y</p>\n\n  z":  "• a\n  • n\n  x\n  y\n  z",
		"- a\n\n  <div>\n  x\n  y\n  </div>\n\n  b":        "• a\n  x\n  y\n  b",
		"- <div>\n  x\n  y\n  </div>":                      "• x\n  y",
		"10. a\n\n    ```\n    c\n    ```\n\n    <p>x</p>": "10. a\n    c\n    x",
		"- <!-- c -->\n\n  <div>a</div>":                   "• a",
		"- <div>a</div>\n- b":                              "• a\n• b",
	} {
		out, _ := renderImage(t, Options{WordWrap: 60}, in)
		var lines []string
		for _, line := range strings.Split(xansi.Strip(out), "\n") {
			// The document has a margin of two.
			if line = strings.TrimPrefix(strings.TrimRight(line, " "), "  "); line != "" {
				lines = append(lines, line)
			}
		}
		if got := strings.Join(lines, "\n"); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

func TestHTMLBlocksWithoutOutputAddNoLines(t *testing.T) {
	want, _ := renderImage(t, Options{WordWrap: 60}, "<div>a</div>\n\n<div>b</div>")
	got, _ := renderImage(t, Options{WordWrap: 60}, "<div>a</div>\n\n<!-- c -->\n\n<div></div>\n\n<div>b</div>\n\n<!-- d -->")
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestHTMLBlockElementsBreakLines(t *testing.T) {
	for in, want := range map[string]string{
		"<p>one</p><p>two</p>":                                                         "one\ntwo",
		"<div>one</div><div>two</div>":                                                 "one\ntwo",
		"<h1>Title</h1><p>body</p>":                                                    "Title\nbody",
		"<ul><li>one</li><li>two</li></ul>":                                            "one\ntwo",
		"<dl><dt>Term</dt><dd>Def</dd></dl>":                                           "Term\nDef",
		"<section><h2>Head</h2><p>Para</p></section>":                                  "Head\nPara",
		"<div>\n<p>one</p>\n<p>two</p>\n</div>":                                        "one\ntwo",
		"<table><tr><td>a</td><td>b</td></tr><tr><td>c</td><td>d</td></tr></table>":    "a b\nc d",
		`<figure><img src="a.png" alt="pic"><figcaption>Caption</figcaption></figure>`: "Image: pic → a.png\nCaption",
		"<p>only</p>": "only",
	} {
		out, _ := renderImage(t, Options{WordWrap: 60}, in)
		var lines []string
		for _, line := range strings.Split(xansi.Strip(out), "\n") {
			// The document has a margin of two.
			if line = strings.TrimPrefix(strings.TrimRight(line, " "), "  "); line != "" {
				lines = append(lines, line)
			}
		}
		if got := strings.Join(lines, "\n"); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}
