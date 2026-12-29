// Package controls removes terminal commands from Markdown.
package controls

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// sequence matches a whole command: a control sequence, a string such as the
// one that sets the clipboard, or a short escape sequence. A string has to end
// before the next control character, so that one without an end cannot hide
// the rest of the document.
//
// Commands that start with a C1 control character are not matched, so only that
// character is removed. Quotes in text that was decoded wrongly have the same
// characters, and what is between two quotes has to stay.
var sequence = regexp.MustCompile(`\x1b\[[0-?]*[ -/]*[@-~]` +
	`|\x1b[\]PX^_][^\p{Cc}]*(?:\x07|\x1b\\)` +
	"|\x1b(?:[ -/]+[0-~]|[0-OQ-WYZ\\\\`-~])")

// Remove removes terminal commands from s, and then the control characters that
// are left, other than tabs and line breaks. Bytes that are not UTF-8 become
// U+FFFD, as some terminals take those for control characters.
func Remove(s string) string {
	if !In(s) {
		return s
	}
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\f' || r == '\v':
			return ' ' // Text files have form feeds between their pages.
		case r == 0:
			return utf8.RuneError // As CommonMark asks for.
		case isUnsafe(r) && r != utf8.RuneError:
			return -1
		}
		return r // Bytes that are not UTF-8 are already utf8.RuneError.
	}, sequence.ReplaceAllString(s, ""))
}

// In reports whether s has a control character that [Remove] would remove.
func In(s string) bool {
	return strings.IndexFunc(s, isUnsafe) >= 0
}

func isUnsafe(r rune) bool {
	return r == utf8.RuneError || r != '\t' && r != '\n' && unicode.IsControl(r)
}
