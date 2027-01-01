package glamour

import (
	"strings"
	"testing"

	"charm.land/glamour/v2/styles"
	xansi "github.com/charmbracelet/x/ansi"
)

func TestNestedEmphasisDelimiters(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct{ input, want string }{
		{"***hello***", "***hello***"},
		{"**_hello_**", "***hello***"},
		{"_*hello*_", "**hello**"},
	} {
		out, err := Render(tc.input, styles.NoTTYStyle)
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.TrimSpace(xansi.Strip(out)); got != tc.want {
			t.Errorf("%q: got %q, want %q", tc.input, got, tc.want)
		}
	}

	// Verify SGR attributes (bold + italic) are still merged in styled themes.
	out, err := Render("***hello***", styles.DarkStyle)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, ";1;3mhello") {
		t.Errorf("expected bold+italic SGR for ***hello*** in dark style, got %q", out)
	}
}
