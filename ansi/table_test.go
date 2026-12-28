package ansi

import (
	"bytes"
	"strings"
	"testing"

	xansi "github.com/charmbracelet/x/ansi"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/util"
)

func TestTableSeparatorsAreIndependent(t *testing.T) {
	row, column, center := "=", "!", "+"
	for name, tt := range map[string]struct {
		style StyleTable
		want  string
	}{
		"none":           {StyleTable{}, " a  │ b\n────┼───\n 1  │ 2"},
		"row":            {StyleTable{RowSeparator: &row}, " a  │ b\n====┼===\n 1  │ 2"},
		"column":         {StyleTable{ColumnSeparator: &column}, " a  ! b\n────┼───\n 1  ! 2"},
		"center":         {StyleTable{CenterSeparator: &center}, " a  │ b\n────+───\n 1  │ 2"},
		"row and column": {StyleTable{RowSeparator: &row, ColumnSeparator: &column}, " a  ! b\n====┼===\n 1  ! 2"},
		"all":            {StyleTable{RowSeparator: &row, ColumnSeparator: &column, CenterSeparator: &center}, " a  ! b\n====+===\n 1  ! 2"},
	} {
		t.Run(name, func(t *testing.T) {
			md := goldmark.New(goldmark.WithExtensions(extension.Table))
			md.SetRenderer(renderer.NewRenderer(renderer.WithNodeRenderers(
				util.Prioritized(NewRenderer(Options{WordWrap: 8, Styles: StyleConfig{Table: tt.style}}), 1000),
			)))
			var out bytes.Buffer
			if err := md.Convert([]byte("|a|b|\n|-|-|\n|1|2|"), &out); err != nil {
				t.Fatal(err)
			}
			var lines []string
			for line := range strings.Lines(xansi.Strip(out.String())) {
				if line = strings.TrimRight(line, " \n"); line != "" {
					lines = append(lines, line)
				}
			}
			if got := strings.Join(lines, "\n"); got != tt.want {
				t.Fatalf("got\n%s\nwant\n%s", got, tt.want)
			}
		})
	}
}
