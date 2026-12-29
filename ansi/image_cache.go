package ansi

import (
	"container/list"
	"image"
	"math"
	"os"
	"sync"
	"time"
)

// cacheEntryBytes is about what an entry takes besides its value.
const cacheEntryBytes = 256

// ImageCache keeps the images that renderers load, so that they are not read,
// downloaded, decoded and encoded again for each render. Apps that make a new
// renderer for each render of a document, for example when the terminal is
// resized, can share one between them with [Options.ImageCache].
//
// It keeps up to 128 MiB of decoded images, 128 MiB of downloads and 256 MiB of
// encoded images, and drops what was used the longest ago. To free it, drop it
// along with the renderers that use it.
//
// The zero value is ready to use. An ImageCache is safe for concurrent use,
// and must not be copied.
type ImageCache struct {
	mu     sync.Mutex
	stores [cachedKinds]cacheStore

	// private reports that only one renderer uses the cache. It has no limits,
	// as it lives no longer than the renderer. With them, a document with more
	// images than fit would download them all again for each render.
	private bool
}

// NewImageCache returns an empty image cache.
func NewImageCache() *ImageCache {
	return &ImageCache{}
}

type cacheKind int

const (
	cachedVersion cacheKind = iota
	cachedConfig
	cachedPixels
	cachedData
	cachedSequences
	cachedKinds
)

// cacheLimits is how many bytes a shared cache keeps of each kind. They have
// limits of their own, so that none pushes out what is slower to get again.
var cacheLimits = [cachedKinds]int{
	cachedVersion:   1 << 20,
	cachedConfig:    8 << 20,
	cachedPixels:    128 << 20,
	cachedData:      128 << 20,
	cachedSequences: 256 << 20,
}

// fileVersion tells whether a local file has changed.
type fileVersion struct {
	modified time.Time
	size     int64
}

// imageCacheKey identifies a cached value. Only values from local files have a
// version, and only sequences have a protocol and a size.
type imageCacheKey struct {
	kind       cacheKind
	url        string
	version    fileVersion
	protocol   ImageProtocol
	cols, rows int
}

// cachedImage returns the value for key from the cache of ctx, or loads it and puts
// it there.
func cachedImage[T any](ctx RenderContext, key imageCacheKey, load func() (T, error)) (T, error) {
	cache := ctx.options.ImageCache
	if cache == nil {
		return load() // The context was not made with NewRenderContext.
	}
	if value, ok := cache.get(key); ok {
		return value.(T), nil
	}
	value, err := load()
	if err == nil {
		cache.put(key, value)
	}
	return value, err
}

// imageVersion returns the version of the image at url. If a local file cannot be
// read anymore it is the last one seen, whose image can still be shown.
func imageVersion(ctx RenderContext, url string) fileVersion {
	cache := ctx.options.ImageCache
	if cache == nil || !isLocalImage(url) {
		return fileVersion{}
	}
	key := imageCacheKey{kind: cachedVersion, url: url}
	info, err := os.Stat(localImagePath(url))
	if err != nil {
		last, _ := cache.get(key)
		version, _ := last.(fileVersion)
		return version
	}
	version := fileVersion{modified: info.ModTime(), size: info.Size()}
	cache.put(key, version)
	return version
}

func (c *ImageCache) get(key imageCacheKey) (any, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.stores[key.kind].get(key)
}

func (c *ImageCache) put(key imageCacheKey, value any) {
	if c.private && key.kind == cachedPixels && isLocalImage(key.url) {
		// The renderer keeps the encoded image, and can read the file again
		// if it ever needs another size.
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	limit := cacheLimits[key.kind]
	if c.private {
		limit = math.MaxInt
	}
	c.stores[key.kind].put(key, value, limit)
}

// cacheStore keeps values up to a total size. The front of the list is what was
// used last.
type cacheStore struct {
	entries map[imageCacheKey]*list.Element
	order   list.List
	size    int
}

type cacheEntry struct {
	key   imageCacheKey
	value any
	size  int
}

func (s *cacheStore) get(key imageCacheKey) (any, bool) {
	element, ok := s.entries[key]
	if !ok {
		return nil, false
	}
	s.order.MoveToFront(element)
	return element.Value.(*cacheEntry).value, true
}

func (s *cacheStore) put(key imageCacheKey, value any, limit int) {
	if element, ok := s.entries[key]; ok {
		s.remove(element)
	}
	size := cacheEntryBytes + len(key.url) + valueSize(value)
	if size > limit {
		return
	}
	if s.entries == nil {
		s.entries = make(map[imageCacheKey]*list.Element)
	}
	s.entries[key] = s.order.PushFront(&cacheEntry{key: key, value: value, size: size})
	s.size += size
	for s.size > limit {
		s.remove(s.order.Back())
	}
}

func (s *cacheStore) remove(element *list.Element) {
	entry := s.order.Remove(element).(*cacheEntry)
	delete(s.entries, entry.key)
	s.size -= entry.size
}

// valueSize returns about how many bytes a cached value takes.
func valueSize(value any) int {
	switch v := value.(type) {
	case []byte:
		return len(v)
	case graphicsSequences:
		size := len(v.inline)
		for _, command := range v.commands {
			size += len(command)
		}
		return size
	case *image.YCbCr:
		return len(v.Y) + len(v.Cb) + len(v.Cr)
	case *image.NYCbCrA:
		return len(v.Y) + len(v.Cb) + len(v.Cr) + len(v.A)
	case *image.RGBA:
		return len(v.Pix)
	case *image.NRGBA:
		return len(v.Pix)
	case *image.Gray:
		return len(v.Pix)
	case *image.Paletted:
		return len(v.Pix)
	case image.Image:
		// The largest that any other kind takes for each pixel.
		return v.Bounds().Dx() * v.Bounds().Dy() * 8
	}
	return 0
}
