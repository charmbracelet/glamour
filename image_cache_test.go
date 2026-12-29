package glamour

import (
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"charm.land/glamour/v2/ansi"
)

func writeImage(t *testing.T, path string, width, height int, c color.Color) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			img.Set(x, y, c)
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func renderWithCache(t *testing.T, cache *ansi.ImageCache, width int, markdown string, options ...TermRendererOption) string {
	t.Helper()
	r, err := NewTermRenderer(append([]TermRendererOption{
		WithStandardStyle("notty"), WithWordWrap(width), WithImageProtocol(ansi.ImageProtocolKitty), WithImageCache(cache),
	}, options...)...)
	if err != nil {
		t.Fatal(err)
	}
	out, err := r.Render(markdown)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func columns(out string) string {
	return strings.Join(regexp.MustCompile(`\bc=\d+`).FindAllString(out, -1), " ")
}

var red, blue = color.RGBA{255, 0, 0, 255}, color.RGBA{0, 0, 255, 255}

func TestImageCacheIsShared(t *testing.T) {
	// It is too large to be sent by its path, so it has to be decoded.
	path := filepath.Join(t.TempDir(), "a.png")
	writeImage(t, path, 2000, 500, red)
	markdown := "![](" + path + ")"
	var cache ansi.ImageCache // The zero value is ready to use.

	wide := columns(renderWithCache(t, &cache, 60, markdown))
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	narrow := columns(renderWithCache(t, &cache, 30, markdown))
	if wide == "" || narrow == "" || wide == narrow {
		t.Errorf("got sizes %q and %q", wide, narrow)
	}
	if got := columns(renderWithCache(t, nil, 30, markdown)); got != "" {
		t.Errorf("a renderer with its own cache shows %q", got)
	}
}

func TestImageCacheSeesChangedFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.png")
	markdown := "![](" + path + ")"
	cache := ansi.NewImageCache()
	writeImage(t, path, 2000, 500, red)
	before := renderWithCache(t, cache, 40, markdown)

	writeImage(t, path, 2000, 500, blue)
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(path, later, later); err != nil {
		t.Fatal(err)
	}
	got := renderWithCache(t, cache, 40, markdown)
	if got == before || got != renderWithCache(t, nil, 40, markdown) {
		t.Error("the image from before the change is shown")
	}
}

func TestImageCacheKeepsThePixelLimit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.png")
	markdown := "![](" + path + ")"
	cache := ansi.NewImageCache()
	writeImage(t, path, 300, 300, red)
	if columns(renderWithCache(t, cache, 40, markdown, WithMaxImagePixels(100_000))) == "" {
		t.Fatal("the small image is not shown")
	}
	writeImage(t, path, 900, 900, red)
	if got := columns(renderWithCache(t, cache, 10, markdown, WithMaxImagePixels(100_000))); got != "" {
		t.Errorf("an image over the limit is shown with size %s", got)
	}
}

func TestImageCacheAndRemoteImages(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.png")
	writeImage(t, path, 200, 50, red)
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		http.ServeFile(w, r, path)
	}))
	defer server.Close()
	markdown := "![](" + server.URL + "/a.png)"
	cache := ansi.NewImageCache()

	for _, width := range []int{60, 30, 20} {
		if columns(renderWithCache(t, cache, width, markdown, WithRemoteImages())) == "" {
			t.Fatalf("no image at width %d", width)
		}
	}
	if got := requests.Load(); got != 1 {
		t.Errorf("got %d requests, want 1", got)
	}
	if got := columns(renderWithCache(t, cache, 60, markdown)); got != "" {
		t.Errorf("a renderer without remote images shows one from the cache")
	}
}

func TestImageCacheConcurrently(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.png")
	writeImage(t, path, 2000, 500, red)
	cache := ansi.NewImageCache()
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			if columns(renderWithCache(t, cache, 20+i%3*10, "![]("+path+")")) == "" {
				t.Error("no image")
			}
		})
	}
	wg.Wait()
}
