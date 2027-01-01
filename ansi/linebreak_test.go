package ansi

import (
	"strings"
	"testing"

	xansi "github.com/charmbracelet/x/ansi"
)

func TestLineBreakTags(t *testing.T) {
	for in, want := range map[string]string{
		"one<br>two":                            "one\ntwo",
		"one<br/>two<br />three":                "one\ntwo\nthree",
		"one<BR>two<br clear=\"all\">three":     "one\ntwo\nthree",
		"one <br> two":                          "one\ntwo",
		"one<br>\ntwo\nthree":                   "one\ntwo three",
		"one<br><br>two":                        "one\n\ntwo",
		"<br>one":                               "one",
		"one<br>":                               "one",
		"one<br>\n\ntwo":                        "one\n\ntwo",
		"**one<br>**\n\ntwo":                    "one\n\ntwo",
		"# one<br>two":                          "one\ntwo",
		"- one<br>two\n- three<br>\n- four":     "• one\ntwo\n• three\n• four",
		"> one<br>two":                          "│ one\n│ two",
		"*one<br>two*":                          "one\ntwo",
		"**one *two<br>three***":                "one two\nthree",
		"~~one<br>two~~":                        "one\ntwo",
		"[one<br>two](http://e.com)":            "one\ntwo http://e.com",
		"<div>one<br>two<BR />\nthree</div>":    "one\ntwo\nthree",
		"<div>one\n<br>\ntwo</div>":             "one\ntwo",
		"<div>one<br>\n<br>\ntwo</div>":         "one\n\ntwo",
		"<div>one<br><br>two<br></div>":         "one\n\ntwo",
		"`one<br>two`":                          "one<br>two",
		"```\none<br>two\n```":                  "one<br>two",
		"    one<br>two":                        "one<br>two",
		"one&lt;br&gt;two \\<br>":               "one<br>two <br>",
		"<div>one&lt;br&gt;two</div>":           "one<br>two",
		"one <!-- <br> --> two <brand>three":    "one  two three",
		"x<br title='a>b'>y":                    "x\ny",
		"x<br title='a\nb>c'>y":                 "x\ny",
		"x<br >y<b>z</b>":                       "x\nyz",
		"<div>x<br title=\"a>b\">y</div>":       "x\ny",
		"<div>x<br title='<br>'>y</div>":        "x\ny",
		"<img src=\"http://e.com/a<br>b.png\">": "http://e.com/a<br>b.png",
	} {
		out, _ := renderImage(t, Options{WordWrap: 60}, in)
		lines := strings.Split(xansi.Strip(out), "\n")
		for i := range lines {
			lines[i] = strings.TrimSpace(lines[i])
		}
		if got := strings.TrimSpace(strings.Join(lines, "\n")); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

func TestLineBreakTagsWithAttributesInTables(t *testing.T) {
	out, _ := renderImage(t, Options{WordWrap: 60}, "| h |\n|---|\n| x<br title='a>b'>y |")
	if got := strings.Fields(xansi.Strip(out)); len(got) != 4 || got[2] != "x" || got[3] != "y" {
		t.Errorf("got %q", got)
	}
}

func TestLineBreakTagsKeepIndentedCode(t *testing.T) {
	out, _ := renderImage(t, Options{WordWrap: 60}, "<pre>one<br>  two</pre>")
	// The document has a margin of two.
	if !strings.Contains(xansi.Strip(out), "\n    two") {
		t.Errorf("the indentation is lost in %q", xansi.Strip(out))
	}
}

func TestLineBreakTagsWithPreservedNewLines(t *testing.T) {
	out, _ := renderImage(t, Options{WordWrap: 60, PreserveNewLines: true}, "one<br>\ntwo<br>three\nfour")
	text := strings.ReplaceAll(strings.TrimSpace(xansi.Strip(out)), " ", "")
	if want := "one\ntwo\nthree\nfour"; text != want {
		t.Errorf("got %q, want %q", text, want)
	}
}
