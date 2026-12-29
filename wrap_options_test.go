package glamour

import (
	"strings"
	"testing"

	xansi "github.com/charmbracelet/x/ansi"
)

// A line does not break between the dashes of an option and its name.
func TestOptionsAreNotSplit(t *testing.T) {
	const in = "options like --option-one and `--option-two` or (--option-three)"
	for width := 20; width <= 80; width++ {
		r, err := NewTermRenderer(WithStandardStyle("dark"), WithWordWrap(width))
		if err != nil {
			t.Fatal(err)
		}
		out, err := r.Render(in)
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(xansi.Strip(out), "\n") {
			if line = strings.TrimRight(line, " \u00a0"); strings.HasSuffix(line, "--") {
				t.Errorf("width %d: an option is split after %q", width, line)
			}
		}
	}
}
