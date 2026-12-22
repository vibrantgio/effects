package blur

import (
	"image"
	"sync"

	"gioui.org/op/paint"
	xdraw "golang.org/x/image/draw"
)

// Static imagery is small-N: a hero image, a dialog backdrop, a handful
// of cards. An unbounded cache of image-sized entries would be a leak.
const maxEntries = 8

// A Gaussian blur of standard deviation sigma destroys detail finer than
// roughly sigma source pixels, so blurring at 1/divisor resolution loses
// nothing visible while cutting the work by divisor².
func DefaultDivisor(sigma float64) int {
	d := 1
	for d < 8 && sigma/2 >= float64(2*d) {
		d *= 2
	}
	return d
}

type Option func(*options)

type options struct {
	divisor int
}

// Values below 1 fall back to [DefaultDivisor]. The returned op stays at
// the reduced size.
func WithDivisor(n int) Option {
	return func(o *options) {
		o.divisor = n
	}
}

// The cache keys on source identity, sigma, divisor and target size.
// Source identity is the image.Image interface value itself: for the
// usual pointer image types that is pointer equality. A different image
// with identical pixels re-blurs, and a change to the pixel buffer behind
// a passed pointer is not detected, so treat cached sources as immutable.
// The source's dynamic type must be comparable.
//
// The zero value is ready to use, and a Cache is safe for concurrent use.
type Cache struct {
	mu      sync.Mutex
	entries map[cacheKey]*cacheEntry
	tick    uint64
	blurrer Blurrer

	// Counts cache misses; test instrumentation for the "repeated call does
	// no work" contract.
	blurs int
}

type cacheKey struct {
	src     image.Image
	sigma   float64
	divisor int
	size    image.Point // target (reduced) size of the returned op
}

type cacheEntry struct {
	op   paint.ImageOp
	tick uint64
}

// The op covers the source size divided by the divisor: paint it through
// an affine scale into the full-size rect, and Gio's default FilterLinear
// upscales it on the GPU. A CPU upscale would spend memory and bandwidth
// reconstructing detail the blur has already destroyed.
func (c *Cache) Image(src image.Image, sigma float64, opts ...Option) paint.ImageOp {
	var o options
	for _, opt := range opts {
		opt(&o)
	}
	d := o.divisor
	if d < 1 {
		d = DefaultDivisor(sigma)
	}
	sz := src.Bounds().Size()
	small := image.Point{X: (sz.X + d - 1) / d, Y: (sz.Y + d - 1) / d}
	k := cacheKey{src: src, sigma: sigma, divisor: d, size: small}

	c.mu.Lock()
	defer c.mu.Unlock()
	c.tick++
	if e, ok := c.entries[k]; ok {
		e.tick = c.tick
		return e.op
	}
	op := c.render(src, sigma, d, small)
	if c.entries == nil {
		c.entries = make(map[cacheKey]*cacheEntry, maxEntries)
	}
	if len(c.entries) >= maxEntries {
		c.evict()
	}
	c.entries[k] = &cacheEntry{op: op, tick: c.tick}
	return op
}

// render must be called with c.mu held.
func (c *Cache) render(src image.Image, sigma float64, d int, small image.Point) paint.ImageOp {
	c.blurs++
	return paint.NewImageOp(c.renderNRGBA(src, sigma, d, small))
}

// Split out of render so tests can inspect the blurred image an ImageOp
// is built from. ApproxBiLinear is cheap and enough, since the blur
// destroys any scaling artifacts.
func (c *Cache) renderNRGBA(src image.Image, sigma float64, d int, small image.Point) *image.NRGBA {
	tmp := image.NewNRGBA(image.Rectangle{Max: small})
	if n, ok := src.(*image.NRGBA); ok && d == 1 {
		c.blurrer.Gaussian(tmp, n, sigma)
		return tmp
	}
	xdraw.ApproxBiLinear.Scale(tmp, tmp.Bounds(), src, src.Bounds(), xdraw.Src, nil)
	c.blurrer.Gaussian(tmp, tmp, sigma/float64(d))
	return tmp
}

// Must be called with c.mu held and len(c.entries) > 0.
func (c *Cache) evict() {
	var (
		oldest cacheKey
		found  bool
		best   uint64
	)
	for k, e := range c.entries {
		if !found || e.tick < best {
			oldest, best, found = k, e.tick, true
		}
	}
	delete(c.entries, oldest)
}
