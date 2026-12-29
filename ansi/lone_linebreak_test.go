package ansi

import (
	"strings"
	"testing"

	xansi "github.com/charmbracelet/x/ansi"
)

// A block with only a <br> shows nothing, so it must not add a line or count as
// the text of a list item.
func TestLoneLineBreakTagsShowNothing(t *testing.T) {
	for in, want := range map[string]string{
		"<div>a</div>\n\n<br>\n\n<div>b</div>":                    "\n  a\n  b\n",
		"<div>a</div>\n\n<div><br title='x>y'></div>\n\n<p>b</p>": "\n  a\n  b\n",
		"- <div><br></div>\n\n  <div>a</div>":                     "\n\n  • a\n\n",
		"- a\n\n  <div><br></div>\n\n  <div>b</div>":              "\n\n  • a\n    b\n\n",
	} {
		out, _ := renderImage(t, Options{WordWrap: 60}, in)
		lines := strings.Split(xansi.Strip(out), "\n")
		for i := range lines {
			lines[i] = strings.TrimRight(lines[i], " ")
		}
		if got := strings.Join(lines, "\n"); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}
