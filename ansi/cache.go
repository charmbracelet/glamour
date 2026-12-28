package ansi

import (
	"bytes"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"

	"charm.land/lipgloss/v2"
	xansi "github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/ansi/parser"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/util"
)

// cache remembers the steps of rendering the last document by their input. A
// nil cache remembers nothing.
type cache struct {
	last, next map[cacheKey]cached

	// open is the code block that the document ends in, if any.
	open ast.Node
}

type cacheKey struct {
	// step is the kind of step, with everything besides input it depends on.
	step  string
	input string
}

type cached struct {
	output string
	// incomplete reports that the input must be rendered with what follows.
	incomplete bool
}

// NewCachedRenderer returns an ANSIRenderer that remembers how it rendered the
// last document, and only renders what is different in the next one. Documents
// that display images are always rendered whole.
//
// It renders every node itself, so renderers registered for other kinds of
// nodes, or with a higher priority, are not used.
func NewCachedRenderer(options Options) *ANSIRenderer {
	r := NewRenderer(options)
	if options.ImageProtocol == ImageProtocolNone {
		r.context.cache = &cache{}
	}
	return r
}

func (c *cache) do(key cacheKey, render func() (cached, error)) (cached, error) {
	result, ok := c.next[key]
	if !ok {
		result, ok = c.last[key]
	}
	if !ok {
		var err error
		if result, err = render(); err != nil {
			return cached{}, err
		}
	}
	c.next[key] = result
	return result, nil
}

// begin starts a document. What was not used for the last one is forgotten.
func (c *cache) begin(doc ast.Node, source []byte) {
	c.last, c.next = c.next, make(map[cacheKey]cached, len(c.next)+1)
	c.open = nil
	if code, ok := doc.LastChild().(*ast.FencedCodeBlock); ok && code.Lines().Len() > 0 {
		end := code.Lines().At(code.Lines().Len() - 1).Stop
		if len(bytes.TrimSpace(source[end:])) == 0 {
			c.open = code
		}
	}
}

// renderBlocks renders the children of a document, or of a list in one.
func (r *ANSIRenderer) renderBlocks(w util.BufWriter, source []byte, parent ast.Node) error {
	walk := func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		return r.renderNode(w, source, n, entering)
	}
	i := 0
	for n := parent.FirstChild(); n != nil; n = n.NextSibling() {
		i++
		if n.Kind() == ast.KindList && parent.Kind() == ast.KindDocument {
			// Lists can grow long, so their items are separate steps.
			if _, err := walk(n, true); err != nil {
				return err
			}
			if err := r.renderBlocks(w, source, n); err != nil {
				return err
			}
			if _, err := walk(n, false); err != nil {
				return err
			}
			continue
		}

		block := r.context.blockStack.Current().Block
		start := block.Len()
		render := func() (cached, error) {
			if err := ast.Walk(n, walk); err != nil {
				return cached{}, err //nolint:wrapcheck
			}
			output := string(block.Bytes()[start:])
			block.Truncate(start)
			return cached{output: output}, nil
		}

		var result cached
		var err error
		if key, ok := nodeKey(n, i, source); ok && n != r.context.cache.open {
			result, err = r.context.cache.do(cacheKey{"block", key}, render)
		} else {
			result, err = render()
		}
		if err != nil {
			return err
		}
		_, _ = block.WriteString(result.output)
	}
	return nil
}

// writeWithMargin wraps s and writes it to w with the margin and the padding
// that rules gives the current block, followed by a newline if asked.
func writeWithMargin(w io.Writer, ctx RenderContext, rules StyleBlock, s, breakpoints string, newline bool) error {
	width := int(ctx.blockStack.Width(ctx))
	render := func(w io.Writer, s string, newline bool) error {
		mw := NewMarginWriter(ctx, w, rules)
		// Wrapping reopens styles after a newline, so add the last one later.
		s = lipgloss.Wrap(s, width, breakpoints)
		if newline {
			s += "\n"
		}
		if _, err := io.WriteString(mw, s); err != nil {
			return fmt.Errorf("glamour: error writing to writer: %w", err)
		}
		return mw.Close()
	}
	if ctx.cache == nil {
		return render(w, s, newline)
	}

	indent, padding, depth := marginCells(ctx, rules)
	step := fmt.Sprintf("margin %q %d %q %q %d", breakpoints, width, indent, styleText(padding, " "), depth)
	if newline {
		s += "\n"
	}
	for len(s) > 0 {
		n := strings.IndexByte(s, '\n') + 1
		if n == 0 {
			n = len(s)
		}
		result, err := ctx.cache.do(cacheKey{step, s[:n]}, func() (cached, error) {
			if independentLines(s[:n]) == 0 {
				return cached{incomplete: true}, nil
			}
			var out strings.Builder
			err := render(&out, s[:n], false)
			return cached{output: out.String()}, err
		})
		if err != nil {
			return err
		}
		if result.incomplete {
			if n = independentLines(s); n == 0 {
				if newline {
					s = strings.TrimSuffix(s, "\n")
				}
				return render(w, s, newline)
			}
			// Remembered as well, as these lines are the slowest.
			result, err = ctx.cache.do(cacheKey{step + " joined", s[:n]}, func() (cached, error) {
				var out strings.Builder
				err := render(&out, s[:n], false)
				return cached{output: out.String()}, err
			})
			if err != nil {
				return err
			}
		}
		_, _ = io.WriteString(w, result.output)
		s = s[n:]
	}
	return nil
}

// independentLines returns the length of the first lines of s that leave no
// style or link open for the next one. It returns 0 if there are none, or if
// they have a broken character or an unfinished escape sequence.
func independentLines(s string) int {
	pen := lipgloss.NewWrapWriter(io.Discard)
	defer pen.Close() //nolint:errcheck
	p := xansi.GetParser()
	defer xansi.PutParser(p)
	p.Reset()
	for end := 0; end < len(s); {
		start := end
		if i := strings.IndexByte(s[start:], '\n'); i >= 0 {
			end += i + 1
		} else {
			end = len(s)
		}
		_, _ = io.WriteString(pen, s[start:end])
		for i := start; i < end; i++ {
			p.Advance(s[i])
		}
		if !utf8.ValidString(s[start:end]) {
			return 0 // A broken character can swallow the line break after it.
		}
		if p.State() != parser.GroundState {
			return 0 // An escape sequence goes on, and can swallow anything.
		}
		style, link := pen.Style(), pen.Link()
		if style.IsZero() && link.IsZero() {
			return end
		}
	}
	return 0
}

// minCodeChunk is how much of an open code block is highlighted together, at
// least.
const minCodeChunk = 2 << 10

// codeChunks splits the code of a block that is still open, so that only the
// end is highlighted again as it grows. Code in a known language is split at
// unindented lines that follow a blank one, where a comment or string is least
// likely to be open.
func codeChunks(code, language string) []string {
	if joinsCharacters(code) {
		return []string{code}
	}
	var chunks []string
	start := 0
	for i := minCodeChunk; i < len(code); i++ {
		if i-start < minCodeChunk || code[i-1] != '\n' {
			continue
		}
		if language != "" {
			above := strings.TrimRight(code[:i-1], " \t\r")
			if !strings.HasSuffix(above, "\n") || strings.IndexByte(" \t\r\n", code[i]) >= 0 {
				continue
			}
		}
		chunks = append(chunks, code[start:i])
		start = i
	}
	return append(chunks, code[start:])
}

// joinsCharacters reports whether code has several runes drawn as one. Colors
// between them change their width, and splitting code can change the colors.
func joinsCharacters(code string) bool {
	for len(code) > 0 {
		if code[0] < utf8.RuneSelf && (len(code) == 1 || code[1] < utf8.RuneSelf) {
			code = code[1:]
			continue
		}
		cluster, _ := xansi.FirstGraphemeCluster(code, xansi.GraphemeWidth)
		if utf8.RuneCountInString(cluster) > 1 {
			return true
		}
		code = code[max(1, len(cluster)):]
	}
	return false
}
