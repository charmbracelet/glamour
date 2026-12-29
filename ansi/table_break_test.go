package ansi

import (
	"strings"
	"testing"

	xansi "github.com/charmbracelet/x/ansi"
)

func TestTableCellLineBreaks(t *testing.T) {
	for _, cell := range []string{"x<br>y", "x <br> y", "x <br>   y", "x<br/>y", "x<BR />y", "*x<br>y*", "**x *a<br>y***", "~~x<br>y~~"} {
		out, _ := renderImage(t, Options{WordWrap: 60}, "| h |\n|---|\n| "+cell+" |")
		var x, y int
		for i, line := range strings.Split(xansi.Strip(out), "\n") {
			if strings.Contains(line, "x") {
				x = i
			}
			if strings.Contains(line, "y") {
				y = i
			}
		}
		if x == 0 || y != x+1 || strings.Index(lineAt(out, x), "x") != strings.Index(lineAt(out, y), "y") {
			t.Errorf("%s: x is on line %d and y on line %d of %q", cell, x, y, xansi.Strip(out))
		}
	}
}

func TestTableLinkLineBreaks(t *testing.T) {
	out, _ := renderImage(t, Options{WordWrap: 60}, "| h |\n|---|\n| [x<br>y](http://e.com) |")
	if got := strings.Count(xansi.Strip(out), "x y"); got != 2 {
		t.Errorf("got the text %d times, want it in the table and below it: %q", got, xansi.Strip(out))
	}
}

func lineAt(out string, i int) string {
	return strings.ReplaceAll(strings.Split(xansi.Strip(out), "\n")[i], "*", "")
}
