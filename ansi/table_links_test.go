package ansi

import (
	"fmt"
	"strings"
	"testing"

	xansi "github.com/charmbracelet/x/ansi"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	astext "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
)

func TestTableLinkNumbering(t *testing.T) {
	const input = "| refs |\n|---|\n| [a](x) [b](x) [a](x) ![pic](x) |\n\n| refs |\n|---|\n| [b](x) |"
	out, _ := renderImage(t, Options{WordWrap: 80}, input)
	plain := xansi.Strip(out)
	for want, count := range map[string]int{"a[1]": 2, "b[2]": 1, "pic[1]": 1, "b[1]": 1, "[1]: a": 1} {
		if got := strings.Count(plain, want); got != count {
			t.Errorf("got %d occurrences of %q, want %d in %q", got, want, count, plain)
		}
	}
}

func BenchmarkTableLinkNumbering(b *testing.B) {
	for _, size := range []int{128, 1024, 4096} {
		b.Run(fmt.Sprint(size), func(b *testing.B) {
			var md strings.Builder
			md.WriteString("| refs |\n|---|\n")
			for i := range size {
				fmt.Fprintf(&md, "| [row](https://example.com/%06d) |\n", i)
			}
			source := []byte(md.String())
			parser := goldmark.New(goldmark.WithExtensions(extension.Table)).Parser()
			table := parser.Parse(text.NewReader(source)).FirstChild().(*astext.Table)
			el := TableElement{table: table, source: source}
			r := NewRenderer(Options{})
			// Include both the footer collection pass and the cell lookups.
			b.ReportAllocs()
			for b.Loop() {
				if err := el.collectLinksAndImages(r.context); err != nil {
					b.Fatal(err)
				}
				for row := table.FirstChild().NextSibling(); row != nil; row = row.NextSibling() {
					r.NewElement(row.FirstChild().FirstChild(), source)
				}
			}
		})
	}
}
