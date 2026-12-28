package ansi

import (
	"bytes"
	"image"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func pixelKey(url string) imageCacheKey { return imageCacheKey{kind: cachedPixels, url: url} }

func TestImageCacheDropsWhatWasUsedLongestAgo(t *testing.T) {
	var cache ImageCache
	limit := cacheLimits[cachedPixels]
	third := image.NewRGBA(image.Rect(0, 0, limit/3/4, 1))
	cache.put(pixelKey("a"), third)
	cache.put(pixelKey("b"), third)
	cache.get(pixelKey("a"))
	cache.put(pixelKey("c"), third)

	for url, want := range map[string]bool{"a": true, "b": false, "c": true} {
		if _, ok := cache.get(pixelKey(url)); ok != want {
			t.Errorf("%s: cached is %v, want %v", url, ok, want)
		}
	}
	store := &cache.stores[cachedPixels]
	if store.size > limit || len(store.entries) != store.order.Len() {
		t.Errorf("%d bytes, %d entries, %d in order", store.size, len(store.entries), store.order.Len())
	}

	// Putting a value again replaces it, and one that is too large is left out.
	size := store.size
	cache.put(pixelKey("a"), third)
	if store.size != size {
		t.Errorf("got %d bytes after putting an image again, want %d", store.size, size)
	}
	cache.put(pixelKey("huge"), image.NewRGBA(image.Rect(0, 0, limit/4+1, 1)))
	if _, ok := cache.get(pixelKey("huge")); ok || store.size != size {
		t.Errorf("an image over the limit is cached, or pushed others out")
	}
}

func TestImageCacheKeepsDownloads(t *testing.T) {
	for name, cache := range map[string]*ImageCache{"shared": NewImageCache(), "private": {private: true}} {
		download := imageCacheKey{kind: cachedData, url: "https://example.com/a.png"}
		cache.put(download, []byte("x"))
		encoded := graphicsSequences{inline: strings.Repeat("x", cacheLimits[cachedSequences]/3)}
		for i := range 5 {
			cache.put(imageCacheKey{kind: cachedSequences, url: "a", cols: i}, encoded)
		}
		if _, ok := cache.get(download); !ok {
			t.Errorf("%s: encoded images pushed out a download", name)
		}
		if _, ok := cache.get(imageCacheKey{kind: cachedSequences, url: "a"}); ok != cache.private {
			t.Errorf("%s: the first of many encoded images is cached: %v", name, ok)
		}
	}
}

func TestImageCacheKeepsEachSize(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.png")
	writePNG(t, path, image.NewRGBA(image.Rect(0, 0, 2000, 500)))
	cache := NewImageCache()
	renderImage(t, Options{ImageProtocol: ImageProtocolKitty, ImageCache: cache, WordWrap: 40}, "![]("+path+")")
	renderImage(t, Options{ImageProtocol: ImageProtocolKitty, ImageCache: cache, WordWrap: 20}, "![]("+path+")")
	if got := len(cache.stores[cachedSequences].entries); got != 2 {
		t.Errorf("got %d sizes, want 2", got)
	}
}

func TestImageThatChangesWhileItIsEncoded(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.png")
	writePNG(t, path, image.NewRGBA(image.Rect(0, 0, 40, 40)))
	options := Options{ImageProtocol: ImageProtocolKitty, ImageCache: NewImageCache(), WordWrap: 80}
	ctx := NewRenderContext(options)
	config, err := loadImageConfig(ctx, path)
	if err != nil {
		t.Fatal(err)
	}

	// The file becomes a JPEG after its header was read.
	var data bytes.Buffer
	if err := jpeg.Encode(&data, image.NewRGBA(image.Rect(0, 0, 40, 40)), nil); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(path, later, later); err != nil {
		t.Fatal(err)
	}
	cols, rows := imageDisplaySize(40, 40, ctx)
	if _, err := (&ImageElement{}).cachedGraphics(ctx, path, config, cols, rows); err != nil {
		t.Fatal(err)
	}

	got, _ := renderImage(t, options, "![]("+path+")")
	options.ImageCache = nil
	if want, _ := renderImage(t, options, "![]("+path+")"); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestRendererKeepsNoDecodedFilesOfItsOwn(t *testing.T) {
	private := NewRenderContext(Options{}).options.ImageCache
	private.put(pixelKey("/a.png"), image.NewRGBA(image.Rect(0, 0, 1, 1)))
	if _, ok := private.get(pixelKey("/a.png")); ok {
		t.Error("a private cache keeps a decoded file")
	}
	private.put(pixelKey("https://example.com/a.png"), image.NewRGBA(image.Rect(0, 0, 1, 1)))
	if _, ok := private.get(pixelKey("https://example.com/a.png")); !ok {
		t.Error("a private cache does not keep a decoded download")
	}
}

func TestImageThatGrewIsNotDecoded(t *testing.T) {
	// The size of the header is checked first, and the file can change after.
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewGray(image.Rect(0, 0, 100, 100))); err != nil {
		t.Fatal(err)
	}
	for limit, want := range map[int]bool{100 * 100: true, 100*100 - 1: false} {
		ctx := NewRenderContext(Options{MaxImagePixels: limit})
		if _, err := decodeImage(ctx, "a.png", bytes.NewReader(data.Bytes()), 10, 10); (err == nil) != want {
			t.Errorf("with a limit of %d: got error %v", limit, err)
		}
	}
}
