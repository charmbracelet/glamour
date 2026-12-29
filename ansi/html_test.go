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
