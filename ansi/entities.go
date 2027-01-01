package ansi

import (
	"html"

	"charm.land/glamour/v2/internal/controls"
)

// unescapeEntities decodes the entities in s, and removes terminal commands
// again, as &#27; could otherwise start one.
func unescapeEntities(s string) string {
	return controls.Remove(html.UnescapeString(s))
}
