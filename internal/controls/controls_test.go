package controls

import "testing"

func TestRemove(t *testing.T) {
	for name, tt := range map[string]struct{ in, want string }{
		"plain":                  {"a\tb\n日本語 ✓ é [31m", "a\tb\n日本語 ✓ é [31m"},
		"colors":                 {"\x1b[1;38;2;1;2;3mred\x1b[m!", "red!"},
		"clear":                  {"a\x1b[2J\x1b[Hb", "ab"},
		"clipboard":              {"a\x1b]52;c;Zm9v\x07b", "ab"},
		"clipboard with ST":      {"a\x1b]52;c;Zm9v\x1b\\b", "ab"},
		"link":                   {"\x1b]8;;http://a\x07text\x1b]8;;\x07", "text"},
		"device control":         {"a\x1bPq#0\x1b\\b\x1b_G\x1b\\c", "abc"},
		"reset":                  {"a\x1bcb\x1b(Bc", "abc"},
		"character set":          {"\x1b(Px\x1b)0y", "xy"},
		"C1":                     {"a\u009b2Jb\u009d52;c;Zm9v\u009cc", "a2Jb52;c;Zm9vc"},
		"quotes decoded wrongly": {"\u00e2\u0080\u009ca\u00e2\u0080\u009d b \u00e2\u0080\u009cc\u00e2\u0080\u009d", "\u00e2a\u00e2 b \u00e2c\u00e2"},
		"string without an end":  {"a\x1b]52;c;Zm9v and more\nnext", "a]52;c;Zm9v and more\nnext"},
		"string over two lines":  {"a\x1b]52;c;x\ny\x07b", "a]52;c;x\nyb"},
		"sequence in a sequence": {"\x1b\x1b[2J]52;c;x\x07a", "]52;c;xa"},
		"sequence cut short":     {"a\x1b[", "a["},
		"other controls":         {"a\bb\x7fc\rd\x07", "abcd"},
		"pages":                  {"a\fb\vc", "a b c"},
		"NUL":                    {"a\x00b", "a\uFFFDb"},
		"not UTF-8":              {"a\x9b2Jb", "a\uFFFD2Jb"},
	} {
		t.Run(name, func(t *testing.T) {
			got := Remove(tt.in)
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
			if again := Remove(got); again != got {
				t.Errorf("the second time it returns %q for %q", again, got)
			}
		})
	}
}
