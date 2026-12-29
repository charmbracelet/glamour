package ansi

import (
	"regexp"
	"strings"
	"text/template"
	"unicode/utf8"

	"golang.org/x/text/cases"
	"golang.org/x/text/language"
)

// TemplateFuncMap contains a few useful template helpers.
var (
	TemplateFuncMap = template.FuncMap{
		"Left": func(values ...interface{}) string {
			s := values[0].(string)
			return s[:cutBefore(s, values[1].(int))]
		},
		"Matches": func(values ...interface{}) bool {
			ok, _ := regexp.MatchString(values[1].(string), values[0].(string))
			return ok
		},
		"Mid": func(values ...interface{}) string {
			s := values[0].(string)
			l := cutAfter(s, values[1].(int))

			if len(values) > 2 { //nolint:mnd
				r := cutBefore(s, values[2].(int))
				if r < l {
					return ""
				}
				return s[l:r]
			}
			return s[l:]
		},
		"Right": func(values ...interface{}) string {
			s := values[0].(string)
			return s[cutAfter(s, len(s)-max(0, values[1].(int))):]
		},
		"Last": func(values ...interface{}) string {
			list := values[0].([]string)
			if len(list) == 0 {
				return ""
			}
			return list[len(list)-1]
		},
		// strings functions
		"Compare":      strings.Compare, // 1.5+ only
		"Contains":     strings.Contains,
		"ContainsAny":  strings.ContainsAny,
		"Count":        strings.Count,
		"EqualFold":    strings.EqualFold,
		"HasPrefix":    strings.HasPrefix,
		"HasSuffix":    strings.HasSuffix,
		"Index":        strings.Index,
		"IndexAny":     strings.IndexAny,
		"Join":         strings.Join,
		"LastIndex":    strings.LastIndex,
		"LastIndexAny": strings.LastIndexAny,
		"Repeat":       strings.Repeat,
		"Replace":      strings.Replace,
		"Split":        strings.Split,
		"SplitAfter":   strings.SplitAfter,
		"SplitAfterN":  strings.SplitAfterN,
		"SplitN":       strings.SplitN,
		// A Caser can have state, so renders must not share one.
		"Title":      func(s string) string { return cases.Title(language.English).String(s) },
		"ToLower":    func(s string) string { return cases.Lower(language.English).String(s) },
		"ToTitle":    func(s string) string { return cases.Upper(language.English).String(s) },
		"ToUpper":    strings.ToUpper,
		"Trim":       strings.Trim,
		"TrimLeft":   strings.TrimLeft,
		"TrimPrefix": strings.TrimPrefix,
		"TrimRight":  strings.TrimRight,
		"TrimSpace":  strings.TrimSpace,
		"TrimSuffix": strings.TrimSuffix,
	}
)

// cutBefore returns the last index up to i where s can be cut, which is never
// outside of it or inside a character. Half of a character can be a byte that
// some terminals take for the start of a command.
func cutBefore(s string, i int) int {
	i = max(0, min(i, len(s)))
	for i > 0 && i < len(s) && !utf8.RuneStart(s[i]) {
		i--
	}
	return i
}

// cutAfter is like cutBefore, but returns the first index from i.
func cutAfter(s string, i int) int {
	i = max(0, min(i, len(s)))
	for i < len(s) && !utf8.RuneStart(s[i]) {
		i++
	}
	return i
}
