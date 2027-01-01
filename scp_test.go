package glamour

import (
	"strings"
	"testing"

	xansi "github.com/charmbracelet/x/ansi"
)

func TestSCPAddressesAreNotEmailLinks(t *testing.T) {
	for name, tt := range map[string]struct {
		markdown, want string
		links          []string
	}{
		"address":            {"clone git@gitea.com:gitea/tea now", "clone git@gitea.com:gitea/tea now", nil},
		"in a table":         {"|a|\n|-|\n|git@gitea.com:gitea/tea|", "git@gitea.com:gitea/tea", nil},
		"in a list":          {"- git@gitea.com:gitea/tea", "• git@gitea.com:gitea/tea", nil},
		"in bold":            {"**git@gitea.com:gitea/tea**", "git@gitea.com:gitea/tea", nil},
		"at a line's end":    {"git@gitea.com:gitea/tea\nnext", "git@gitea.com:gitea/tea next", nil},
		"two":                {"a@b.co:c d@e.co:f", "a@b.co:c d@e.co:f", nil},
		"before an email":    {"a@b.co:c me@example.com", "a@b.co:c me@example.com", []string{"me@example.com"}},
		"email":              {"mail me@example.com.", "mail me@example.com.", []string{"me@example.com"}},
		"email and a colon":  {"me@example.com: hello", "me@example.com: hello", []string{"me@example.com"}},
		"email, colon, bold": {"me@example.com:**hello**", "me@example.com:hello", []string{"me@example.com"}},
		"bold email, colon":  {"**me@example.com:** hello", "me@example.com: hello", []string{"me@example.com"}},
		"email in parens":    {"(me@example.com:)", "(me@example.com:)", []string{"me@example.com"}},
		"home directory":     {"git@gitea.com:~/tea", "git@gitea.com:~/tea", nil},
		"absolute path":      {"git@gitea.com:/srv/tea", "git@gitea.com:/srv/tea", nil},
		"email, colon, dots": {"me@example.com:...", "me@example.com:...", []string{"me@example.com"}},
		"accented path":      {"git@gitea.com:équipe/site", "git@gitea.com:équipe/site", nil},
		"hidden directory":   {"git@gitea.com:.config/tea", "git@gitea.com:.config/tea", nil},
		"email in brackets":  {"<me@example.com>:x", "me@example.com:x", []string{"me@example.com"}},
	} {
		t.Run(name, func(t *testing.T) {
			r, err := NewTermRenderer(WithStandardStyle("dark"))
			if err != nil {
				t.Fatal(err)
			}
			out, err := r.Render(tt.markdown)
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.Join(strings.Fields(xansi.Strip(out)), " "); !strings.HasSuffix(got, tt.want) {
				t.Errorf("got %q, want %q", got, tt.want)
			}
			if got := strings.Count(out, "mailto:"); got != len(tt.links) {
				t.Errorf("got %d email links, want %d in %q", got, len(tt.links), out)
			}
			for _, link := range tt.links {
				if !strings.Contains(out, "mailto:"+link) {
					t.Errorf("no link to %s in %q", link, out)
				}
			}
		})
	}
}
