package glamour

import (
	"io"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"charm.land/glamour/v2/ansi"
	xansi "github.com/charmbracelet/x/ansi"
)

func TestConcurrentRenders(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.png")
	writeImage(t, path, 200, 50, red)
	documents := []string{
		"# a\n\n- b\n  - c\n\n> d",
		"| a |\n|---|\n| [b](http://e.com) ![c](d.png) |",
		"```go\nfunc a() {}\n```\n\n~~a *b*~~\n\n<div>c</div>",
		"a\n\n![](" + path + ")\n\nb",
		"8. a\n   3. b\n   4. [x] c\n      - d\n   5. e\n9. f\n\n   <p>g</p>\n10. h<br>i\n    1. j\n11. k",
	}
	for name, options := range map[string][]TermRendererOption{
		"dark":         {WithStandardStyle("dark")},
		"template":     {WithStylesFromJSONBytes([]byte(`{"text": {"format": "{{Title .text}}"}}`))},
		"kitty":        {WithStandardStyle("dark"), WithImageProtocol(ansi.ImageProtocolKitty)},
		"placeholders": {WithStandardStyle("dark"), WithImageProtocol(ansi.ImageProtocolKittyPlaceholders)},
		"shared cache": {WithStandardStyle("dark"), WithImageProtocol(ansi.ImageProtocolSixel), WithImageCache(ansi.NewImageCache())},
	} {
		t.Run(name, func(t *testing.T) {
			var want []string
			for _, document := range documents {
				r, err := NewTermRenderer(options...)
				if err != nil {
					t.Fatal(err)
				}
				out, err := r.Render(document)
				if err != nil {
					t.Fatal(err)
				}
				want = append(want, out)
			}

			r, err := NewTermRenderer(options...)
			if err != nil {
				t.Fatal(err)
			}
			var wg sync.WaitGroup
			for i := range 8 {
				wg.Go(func() {
					for j := range 20 {
						n := (i + j) % len(documents)
						out, err := r.Render(documents[n])
						if err != nil || out != want[n] {
							t.Errorf("%q: got %q and error %v, want %q", documents[n], out, err, want[n])
						}
						r.GraphicsCommands()
					}
				})
			}
			wg.Wait()
		})
	}
}

func TestRenderDuringWrite(t *testing.T) {
	r, err := NewTermRenderer(WithStandardStyle("dark"))
	if err != nil {
		t.Fatal(err)
	}
	const document = "# a\n\n- b\n  - c"
	want, err := r.Render(document)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	wg.Go(func() {
		for range 20 {
			if out, err := r.Render("> d"); err != nil || out == "" {
				t.Errorf("got %q and error %v", out, err)
			}
		}
	})
	for range 20 {
		if _, err := io.WriteString(r, document); err != nil {
			t.Fatal(err)
		}
		if err := r.Close(); err != nil {
			t.Fatal(err)
		}
		if got, err := io.ReadAll(r); err != nil || string(got) != want {
			t.Errorf("got %q and error %v, want %q", got, err, want)
		}
	}
	wg.Wait()
}

// A template function can render as well, which must not wait for the render
// that it is called from.
func TestRenderWithinRender(t *testing.T) {
	var r *TermRenderer
	ansi.TemplateFuncMap["render"] = func(s string) (string, error) {
		if s != "outer" {
			return s, nil
		}
		return r.Render("- inner")
	}
	defer delete(ansi.TemplateFuncMap, "render")
	r, err := NewTermRenderer(WithStylesFromJSONBytes([]byte(`{"text": {"format": "{{render .text}}"}}`)))
	if err != nil {
		t.Fatal(err)
	}
	out, err := r.Render("> outer\n\nafter")
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Fields(xansi.Strip(out)); !slices.Equal(got, []string{"inner", "after"}) {
		t.Errorf("got %q", got)
	}
}

func TestGraphicsCommandsCanBeAppendedTo(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.png")
	writeImage(t, path, 200, 50, red)
	r, err := NewTermRenderer(WithStandardStyle("dark"), WithImageProtocol(ansi.ImageProtocolKittyPlaceholders))
	if err != nil {
		t.Fatal(err)
	}
	// Each render adds two commands, so three leave room for more.
	for range 3 {
		if _, err := r.Render("![](" + path + ")"); err != nil {
			t.Fatal(err)
		}
	}
	commands := r.GraphicsCommands()
	if len(commands) != 6 || cap(commands) != len(commands) {
		t.Errorf("got %d commands with room for %d, want 6 without room for more", len(commands), cap(commands))
	}
}
