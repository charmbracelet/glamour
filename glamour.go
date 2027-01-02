// Package glamour lets you render markdown documents & templates on ANSI
// compatible terminals. You can create your own stylesheet or simply use one of
// the stylish defaults
package glamour

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"

	"github.com/yuin/goldmark"
	emoji "github.com/yuin/goldmark-emoji"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"

	"charm.land/glamour/v2/ansi"
	"charm.land/glamour/v2/internal/controls"
	styles "charm.land/glamour/v2/styles"
)

const (
	defaultWidth = 80
	highPriority = 1000
)

// linkifyEmailRegexp matches addresses whose last label starts with a letter,
// so that name@1.2.3 is not one. It is tried at every word, and without the ^
// each try would search the rest of the line.
var linkifyEmailRegexp = regexp.MustCompile(`^[-a-zA-Z0-9.!#$%&'*+/=?^_` + "`" + `{|}~]+@(?:[a-zA-Z0-9](?:[a-zA-Z0-9-]*[a-zA-Z0-9])?\.)+[a-zA-Z](?:[a-zA-Z0-9-]*[a-zA-Z0-9])?`)

// A TermRendererOption sets an option on a TermRenderer.
type TermRendererOption func(*TermRenderer) error

// TermRenderer can be used to render markdown content, posing a depth of
// customization and styles to fit your needs.
//
// Render and RenderBytes are safe for concurrent use. Write, Close and Read
// share one document, so only one goroutine at a time can use them.
type TermRenderer struct {
	md          goldmark.Markdown
	ansiOptions ansi.Options
	buf         bytes.Buffer
	renderBuf   bytes.Buffer
	ansi        *ansi.ANSIRenderer
	footnotes   bool
}

// Render initializes a new TermRenderer and renders a markdown with a specific
// style.
func Render(in string, stylePath string) (string, error) {
	b, err := RenderBytes([]byte(in), stylePath)
	return string(b), err
}

// RenderWithEnvironmentConfig initializes a new TermRenderer and renders a
// markdown with a specific style defined by the GLAMOUR_STYLE environment variable.
func RenderWithEnvironmentConfig(in string) (string, error) {
	b, err := RenderBytes([]byte(in), getEnvironmentStyle())
	return string(b), err
}

// RenderBytes initializes a new TermRenderer and renders a markdown with a
// specific style.
func RenderBytes(in []byte, stylePath string) ([]byte, error) {
	r, err := NewTermRenderer(
		WithStylePath(stylePath),
	)
	if err != nil {
		return nil, err
	}
	return r.RenderBytes(in)
}

// NewTermRenderer returns a new TermRenderer the given options.
func NewTermRenderer(options ...TermRendererOption) (*TermRenderer, error) {
	tr := &TermRenderer{
		md: goldmark.New(
			goldmark.WithExtensions(
				extension.NewLinkify(
					extension.WithLinkifyEmailRegexp(linkifyEmailRegexp),
				),
				extension.Table,
				extension.Strikethrough,
				extension.TaskList,
				extension.DefinitionList,
			),
			goldmark.WithParserOptions(
				parser.WithAutoHeadingID(),
				parser.WithASTTransformers(
					util.Prioritized(scpAddresses{}, highPriority),
					// It joins text that scpAddresses has to see first.
					util.Prioritized(splitCommands{}, highPriority+1),
				),
			),
		),
		ansiOptions: ansi.Options{
			WordWrap: defaultWidth,
		},
	}
	for _, o := range options {
		if err := o(tr); err != nil {
			return nil, err
		}
	}
	tr.ansi = ansi.NewRenderer(tr.ansiOptions)
	return tr, nil
}

// WithBaseURL sets a TermRenderer's base URL.
func WithBaseURL(baseURL string) TermRendererOption {
	return func(tr *TermRenderer) error {
		tr.ansiOptions.BaseURL = baseURL
		return nil
	}
}

// WithStandardStyle sets a TermRenderer's styles with a standard (builtin)
// style.
func WithStandardStyle(style string) TermRendererOption {
	return func(tr *TermRenderer) error {
		styles, err := getDefaultStyle(style)
		if err != nil {
			return err
		}
		tr.ansiOptions.Styles = *styles
		return nil
	}
}

// WithEnvironmentConfig sets a TermRenderer's styles based on the
// GLAMOUR_STYLE environment variable.
func WithEnvironmentConfig() TermRendererOption {
	return WithStylePath(getEnvironmentStyle())
}

// WithStylePath sets a TermRenderer's style from stylePath. stylePath is first
// interpreted as a filename. If no such file exists, it is re-interpreted as a
// standard style.
func WithStylePath(stylePath string) TermRendererOption {
	return func(tr *TermRenderer) error {
		styles, err := getDefaultStyle(stylePath)
		if err != nil {
			jsonBytes, err := os.ReadFile(stylePath)
			if err != nil {
				return fmt.Errorf("glamour: error reading file: %w", err)
			}

			return tr.addStyles(jsonBytes)
		}
		tr.ansiOptions.Styles = *styles
		return nil
	}
}

// WithStyles sets a TermRenderer's styles.
func WithStyles(styles ansi.StyleConfig) TermRendererOption {
	return func(tr *TermRenderer) error {
		tr.ansiOptions.Styles = styles
		return nil
	}
}

// WithStylesFromJSONBytes sets a TermRenderer's styles by parsing styles from
// jsonBytes.
func WithStylesFromJSONBytes(jsonBytes []byte) TermRendererOption {
	return func(tr *TermRenderer) error {
		return tr.addStyles(jsonBytes)
	}
}

// WithStylesFromJSONFile sets a TermRenderer's styles from a JSON file.
func WithStylesFromJSONFile(filename string) TermRendererOption {
	return func(tr *TermRenderer) error {
		jsonBytes, err := os.ReadFile(filename)
		if err != nil {
			return fmt.Errorf("glamour: error reading file: %w", err)
		}
		return tr.addStyles(jsonBytes)
	}
}

// addStyles sets the styles in jsonBytes and keeps the others. It works on a
// copy, as the pointers in the current ones can be those of a built-in style.
func (tr *TermRenderer) addStyles(jsonBytes []byte) error {
	current, err := json.Marshal(tr.ansiOptions.Styles)
	if err != nil {
		return fmt.Errorf("glamour: error copying styles: %w", err)
	}
	var styles ansi.StyleConfig
	if err := json.Unmarshal(current, &styles); err != nil {
		return fmt.Errorf("glamour: error copying styles: %w", err)
	}
	if err := json.Unmarshal(jsonBytes, &styles); err != nil {
		return fmt.Errorf("glamour: error parsing styles: %w", err)
	}
	tr.ansiOptions.Styles = styles
	return nil
}

// WithWordWrap sets a TermRenderer's word wrap.
func WithWordWrap(wordWrap int) TermRendererOption {
	return func(tr *TermRenderer) error {
		tr.ansiOptions.WordWrap = wordWrap
		return nil
	}
}

// WithTableWrap controls whether table content will wrap if too long.
// This is true by default. If false, table content will be truncated with an
// ellipsis if too long to fit.
func WithTableWrap(tableWrap bool) TermRendererOption {
	return func(tr *TermRenderer) error {
		tr.ansiOptions.TableWrap = &tableWrap
		return nil
	}
}

// WithInlineTableLinks forces tables to render links inline. By default,links
// are rendered as a list of links at the bottom of the table.
func WithInlineTableLinks(inlineTableLinks bool) TermRendererOption {
	return func(tr *TermRenderer) error {
		tr.ansiOptions.InlineTableLinks = inlineTableLinks
		return nil
	}
}

// WithPreservedNewLines preserves newlines from being replaced.
func WithPreservedNewLines() TermRendererOption {
	return func(tr *TermRenderer) error {
		tr.ansiOptions.PreserveNewLines = true
		return nil
	}
}

// WithHyperlinkMode sets how hyperlinks are rendered. Use
// [ansi.HyperlinkModeInline] when the terminal supports OSC 8 hyperlinks: the
// link text will be underlined and the URL hidden.
func WithHyperlinkMode(mode ansi.HyperlinkMode) TermRendererOption {
	return func(tr *TermRenderer) error {
		tr.ansiOptions.HyperlinkMode = mode
		return nil
	}
}

// WithFootnotes renders Markdown footnote references as numbered markers and
// collects their definitions at the end of the document in reference order.
// Without this option, [^label] can be an ordinary reference link.
func WithFootnotes() TermRendererOption {
	return func(tr *TermRenderer) error {
		if tr.footnotes {
			return nil
		}
		tr.footnotes = true
		extension.Footnote.Extend(tr.md)
		tr.md.Parser().AddOptions(parser.WithASTTransformers(
			util.Prioritized(footnoteTransformer{}, highPriority),
		))
		return nil
	}
}

// WithEmoji sets a TermRenderer's emoji rendering.
func WithEmoji() TermRendererOption {
	return func(tr *TermRenderer) error {
		emoji.New().Extend(tr.md)
		return nil
	}
}

// WithChromaFormatter sets a TermRenderer's chroma formatter used for code blocks.
func WithChromaFormatter(formatter string) TermRendererOption {
	return func(tr *TermRenderer) error {
		tr.ansiOptions.ChromaFormatter = formatter
		return nil
	}
}

// WithImageProtocol sets the graphics protocol used to render images inline.
// Supported protocols are [ansi.ImageProtocolKitty], [ansi.ImageProtocolSixel],
// and [ansi.ImageProtocolKittyPlaceholders]. By default, images are rendered
// as styled text and links only.
//
// When [ansi.ImageProtocolKittyPlaceholders] is used, the rendered document
// contains Unicode placeholders instead of raw graphics sequences, so it can
// be displayed by cell-based TUI renderers. The image transmission and
// placement commands must be written to the terminal before displaying the
// document; retrieve them with [TermRenderer.GraphicsCommands] after
// rendering.
func WithImageProtocol(protocol ansi.ImageProtocol) TermRendererOption {
	return func(tr *TermRenderer) error {
		tr.ansiOptions.ImageProtocol = protocol
		return nil
	}
}

// WithMaxImageSize limits the size of rendered images to the given number of
// terminal columns and rows, in addition to the constraints of the
// surrounding blocks. Zero means no limit. Regardless of this limit, images
// are never transmitted with more pixels than the terminal can display.
func WithMaxImageSize(columns, rows int) TermRendererOption {
	return func(tr *TermRenderer) error {
		tr.ansiOptions.MaxImageColumns = columns
		tr.ansiOptions.MaxImageRows = rows
		return nil
	}
}

// WithMaxImagePixels limits the number of pixels of images that are decoded
// and displayed. Images exceeding the limit are skipped, since decoding them
// can exhaust memory. The limit is checked against the image header before
// any decoding. Zero applies glamour's default limit; a negative value
// disables the limit.
func WithMaxImagePixels(pixels int) TermRendererOption {
	return func(tr *TermRenderer) error {
		tr.ansiOptions.MaxImagePixels = pixels
		return nil
	}
}

// WithRemoteImages enables loading images referenced by http(s) URLs.
// Remote images are disabled by default: fetching them reveals the reader's
// IP address to the image's host and uses bandwidth, much like a tracking
// pixel would.
func WithRemoteImages() TermRendererOption {
	return func(tr *TermRenderer) error {
		tr.ansiOptions.LoadRemoteImages = true
		return nil
	}
}

// WithRemoteImageNotLoadedNote sets the note appended right after the URL of
// a remote image that wasn't loaded because remote image loading is disabled
// (see [WithRemoteImages]). By default the note says that the image was not
// loaded and that remote image loading is disabled; applications can point at
// their own setting instead. Pass an empty string to render no note, e.g. when
// the text is rendered first and the remote images are fetched right after.
func WithRemoteImageNotLoadedNote(note string) TermRendererOption {
	return func(tr *TermRenderer) error {
		tr.ansiOptions.RemoteImageNotLoadedNote = &note
		return nil
	}
}

// WithImageCache shares the given image cache with the renderer. Renderers
// created for the same document, e.g. to re-render it at a new width when
// the terminal is resized, can share a cache so the document's images aren't
// read, fetched, decoded, and encoded all over again.
func WithImageCache(cache *ansi.ImageCache) TermRendererOption {
	return func(tr *TermRenderer) error {
		tr.ansiOptions.ImageCache = cache
		return nil
	}
}

// WithOptions sets multiple TermRenderer options within a single TermRendererOption.
func WithOptions(options ...TermRendererOption) TermRendererOption {
	return func(tr *TermRenderer) error {
		for _, o := range options {
			if err := o(tr); err != nil {
				return err
			}
		}
		return nil
	}
}

func (tr *TermRenderer) Read(b []byte) (int, error) {
	n, err := tr.renderBuf.Read(b)
	if err == io.EOF {
		return n, io.EOF
	}
	if err != nil {
		return 0, fmt.Errorf("glamour: error reading from buffer: %w", err)
	}
	return n, nil
}

func (tr *TermRenderer) Write(b []byte) (int, error) {
	n, err := tr.buf.Write(b)
	if err != nil {
		return 0, fmt.Errorf("glamour: error writing bytes: %w", err)
	}
	return n, nil
}

// Close must be called after writing to TermRenderer. You can then retrieve
// the rendered markdown by calling Read.
func (tr *TermRenderer) Close() error {
	err := tr.convert(tr.buf.Bytes(), &tr.renderBuf)
	if err != nil {
		return fmt.Errorf("glamour: error converting markdown: %w", err)
	}

	tr.buf.Reset()
	return nil
}

// Render returns the markdown rendered into a string.
func (tr *TermRenderer) Render(in string) (string, error) {
	b, err := tr.RenderBytes([]byte(in))
	return string(b), err
}

// RenderBytes returns the markdown rendered into a byte slice.
func (tr *TermRenderer) RenderBytes(in []byte) ([]byte, error) {
	var buf bytes.Buffer
	// Styled output runs a few times the size of its markdown source, so
	// size the buffer up front rather than letting it double its way
	// there and recopy the document at every step.
	buf.Grow(len(in) * 3)
	err := tr.convert(in, &buf)
	return buf.Bytes(), err
}

// convert renders in to w. It makes a renderer for each document, as that holds
// the state of the render.
func (tr *TermRenderer) convert(in []byte, w io.Writer) error {
	source := withoutControls(in)
	r := renderer.NewRenderer(
		renderer.WithNodeRenderers(
			util.Prioritized(tr.ansi, highPriority),
		),
	)
	return r.Render(w, source, tr.md.Parser().Parse(text.NewReader(source))) //nolint:wrapcheck
}

// withoutControls returns the source without the commands and control
// characters that the terminal would act on.
func withoutControls(source []byte) []byte {
	// A carriage return is a line break in Markdown.
	s := strings.ReplaceAll(string(source), "\r\n", "\n")
	return []byte(controls.Remove(strings.ReplaceAll(s, "\r", "\n")))
}

// GraphicsCommands returns the out-of-band graphics protocol sequences
// (image transmission and placement commands) collected during all renders so
// far. It is only populated when rendering with
// [WithImageProtocol] and [ansi.ImageProtocolKittyPlaceholders]; callers
// must write these sequences to the terminal before displaying the rendered
// document.
func (tr *TermRenderer) GraphicsCommands() []string {
	if tr.ansi == nil {
		return nil
	}
	return tr.ansi.GraphicsCommands()
}

func getEnvironmentStyle() string {
	glamourStyle := os.Getenv("GLAMOUR_STYLE")
	if len(glamourStyle) == 0 {
		glamourStyle = styles.DarkStyle
	}

	return glamourStyle
}

func getDefaultStyle(style string) (*ansi.StyleConfig, error) {
	styles, ok := styles.DefaultStyles[style]
	if !ok {
		return nil, fmt.Errorf("%s: style not found", style)
	}
	return styles, nil
}
