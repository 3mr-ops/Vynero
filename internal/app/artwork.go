package app

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"

	"vinyl/internal/spotify"
)

// artwork is a cover, decoded and ready to draw, with what the player
// derives from it: its color, and a blurred copy to fill a backdrop.
type artwork struct {
	wordmarkInk      ui.Color
	wordmarkBounds   ui.Rect
	bmp              *ui.Bitmap
	backdrop         *ui.Bitmap
	neutralBackdrop  *ui.Bitmap // lazy, color-faithful Material lyric background
	carouselBackdrop *ui.Bitmap // cached restrained 96px lyric art, generated from 112px matrix
	matrixSource     *image.RGBA
	tint             ui.Color      // the cover's most vivid color
	pal              *coverPalette // its colors, for the backdrop
	failed           bool
	// Remote failures have a finite, paced retry window. Local imports
	// remain invalid until the user replaces or resets them.
	retryAt             time.Time
	failureCount        int
	highResolution      bool
	recoverableOriginal bool
	used                time.Time // when it was last asked for
}

// artCache loads covers on goroutines and keeps them while they show, and
// for a while after: their pixels on the GPU, and on the CPU only their
// data, which takes a fraction of the pixels. Its methods run on the main
// thread; post runs a function there.
type coverArtworkLoader func(dir, sized, source string) (*ui.Bitmap, image.Image, error)

type artCache struct {
	appearanceDir     string
	localReaders      map[string]localArtReader
	appearanceRev     uint64
	badAppearances    map[string]bool
	art               map[string]*artwork
	busy              map[string]bool
	sem               chan struct{}
	sidebarDemand     int // main-thread scope for visible sidebar cover draws
	sidebarBusy       int
	post              func(func())
	now               func() time.Time
	original          activeOriginalArt
	portraitQuick     portraitArtQuick
	folderCoverLoader coverArtworkLoader
	folderStackLoader coverArtworkLoader
	swept             time.Time
	retryWake         *time.Timer
	retryWakeAt       time.Time
	retryWakeSerial   uint64
	budgetBytes       int64
	budgetEntries     int
	chargedBytes      int64
	charges           map[string]int64
	dir               string // where the covers fetched are kept on disk, "" to keep none
}

// artKeep is how long a cover not asked for stays: the pages scrolled
// through over a session show thousands.
const artKeep = 5 * time.Minute

// Charge a conservative pixel-equivalent cost (base RGBA plus mip levels,
// compressed recovery data and decoration overhead). This is a cache
// budget, not an OS working-set promise. The active original has its own
// lifetime and limit, and scenes can retain artwork during transitions.
const (
	artCacheBudgetBytes   int64 = 64 << 20
	artCacheBudgetEntries       = 512
)

func newArtCache(post func(func())) *artCache {
	return &artCache{art: map[string]*artwork{}, busy: map[string]bool{}, sem: make(chan struct{}, 8), post: post, now: time.Now, swept: time.Now(), budgetBytes: artCacheBudgetBytes, budgetEntries: artCacheBudgetEntries, charges: map[string]int64{}}
}

// sweep drops the covers not asked for in artKeep, once a minute.
func (c *artCache) sweep(now time.Time) {
	if now.Sub(c.swept) < time.Minute {
		return
	}
	c.swept = now
	for key, a := range c.art {
		if now.Sub(a.used) > artKeep {
			c.drop(key)
		}
	}
	// Keep the full cache allowance for active browsing; when it is full of
	// artwork from abandoned pages, reduce its cold tail without touching
	// actual visible thumbnails or recently visited collections. No per-frame
	// sorting: this runs only on the ordinary minute sweep.
	const coldBudget = 48 << 20
	if c.chargedBytes > coldBudget {
		keys := make([]string, 0, len(c.art))
		for k, a := range c.art {
			if now.Sub(a.used) > 90*time.Second {
				keys = append(keys, k)
			}
		}
		sort.Slice(keys, func(i, j int) bool { return c.art[keys[i]].used.Before(c.art[keys[j]].used) })
		for _, k := range keys {
			if c.chargedBytes <= coldBudget {
				break
			}
			c.drop(k)
		}
	}
}

// cached is an O(1) hit. Passive preview surfaces also mark successful
// hits as recently used so the artwork currently visible stays hot.
func (c *artCache) cached(key string) *artwork {
	a := c.art[key]
	if a != nil {
		a.used = c.now()
	}
	return a
}

func artworkCharge(a *artwork) int64 {
	charge := int64(256)
	for _, b := range []*ui.Bitmap{a.bmp, a.backdrop} {
		if b != nil {
			w, h := b.Size()
			charge += int64(w) * int64(h) * 8
		}
	}
	if a.matrixSource != nil {
		// Matrix plus the lazy neutral/carousel backdrop variants.
		charge += int64(len(a.matrixSource.Pix)) + 128<<10
	}
	return charge
}

func (c *artCache) drop(key string) {
	c.chargedBytes -= c.charges[key]
	delete(c.charges, key)
	delete(c.art, key)
}

// Store and trim only at completion of an async load. A frame's cache
// reads never sort or scan. Newly loaded art gets one opportunity to be
// displayed before becoming a normal LRU candidate.
func (c *artCache) store(key string, a *artwork) {
	c.drop(key)
	c.art[key] = a
	cost := artworkCharge(a)
	c.charges[key] = cost
	c.chargedBytes += cost
	if c.chargedBytes <= c.budgetBytes && len(c.art) <= c.budgetEntries {
		return
	}
	keys := make([]string, 0, len(c.art)-1)
	for k := range c.art {
		if k != key {
			keys = append(keys, k)
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		x, y := c.art[keys[i]].used, c.art[keys[j]].used
		if x.Equal(y) {
			return keys[i] < keys[j]
		}
		return x.Before(y)
	})
	for _, k := range keys {
		if c.chargedBytes <= c.budgetBytes && len(c.art) <= c.budgetEntries {
			break
		}
		c.drop(k)
	}
	// Don't retain a single oversized entry (normal artwork requests are
	// already limited to 640px; specialized originals use the active slot).
	if c.chargedBytes > c.budgetBytes || len(c.art) > c.budgetEntries {
		c.drop(key)
	}
}

// Only one timer wakes a settled view. It requests a redraw rather than
// enqueuing downloads for hidden covers; the visible view decides what to load.
func (c *artCache) wakeArtworkRetry(at time.Time) {
	if c.post == nil || (!c.retryWakeAt.IsZero() && !at.Before(c.retryWakeAt)) {
		return
	}
	if c.retryWake != nil {
		c.retryWake.Stop()
	}
	c.retryWakeSerial++
	serial := c.retryWakeSerial
	c.retryWakeAt = at
	c.retryWake = time.AfterFunc(max(time.Duration(0), at.Sub(c.now())), func() {
		c.post(func() {
			if serial == c.retryWakeSerial {
				c.retryWake, c.retryWakeAt = nil, time.Time{}
			}
		})
	})
}

func artworkRetryDelay(failures int) time.Duration {
	switch failures {
	case 1:
		return 5 * time.Second
	case 2:
		return 15 * time.Second
	case 3:
		return 45 * time.Second
	default:
		return 2 * time.Minute
	}
}

// get returns the cover at url, or nil while it loads.
func (c *artCache) get(url string, backdrop bool) *artwork {
	return c.getWithSource(url, backdrop, "")
}

// Normal surfaces request a bounded CDN rendition. Original art has separate screen-specific paths.
func (c *artCache) getCover(source string, pixels int, backdrop bool) *artwork {
	return c.getWithSource(regularCoverRequest(source, pixels), backdrop, source)
}

func regularCoverRequest(source string, pixels int) string {
	return spotify.Sized(source, min(640, pixels))
}

func (c *artCache) getOriginalCover(source string, pixels int, backdrop bool) *artwork {
	return c.getWithSource(spotify.OriginalCover(source, pixels), backdrop, source)
}

func (c *artCache) getWithSource(url string, backdrop bool, source string) *artwork {
	if localMediaArtSource(url) {
		key, _, _ := strings.Cut(url, "#")
		read := c.localReaders[key]
		if read == nil {
			return nil
		}
		return c.getWithLoader(url, backdrop, source, func(_ string, sized, _ string) (*ui.Bitmap, image.Image, error) { return localArtDecode(read, sized) }, "")
	}
	if localAppearanceSource(url) {
		dir := c.appearanceDir
		return c.getWithLoader(url, backdrop, source, func(_ string, sized, supplied string) (*ui.Bitmap, image.Image, error) {
			return loadAppearanceArt(dir, sized, supplied)
		}, "")
	}
	return c.getWithLoader(url, backdrop, source, loadRemoteArt, "")
}

func (c *artCache) getWithLoader(url string, backdrop bool, source string, load coverArtworkLoader, failureSuffix string) *artwork {
	if url == "" {
		return nil
	}
	key := url
	if backdrop {
		key += "#backdrop"
	}
	now := c.now()
	c.sweep(now)
	failureKey := key + failureSuffix
	// When offline a foreground cover can temporarily borrow a small
	// same-art rendition. Keep drawing it *during* a bounded upgrade.
	var fallback *artwork
	if a := c.art[key]; a != nil && !a.failed {
		a.used = now
		if a.retryAt.IsZero() || now.Before(a.retryAt) {
			if !a.retryAt.IsZero() {
				c.wakeArtworkRetry(a.retryAt)
			}
			return a
		}
		fallback = a
	}
	// The larger backdrop entry already includes the exact same base bitmap.
	// Reuse it instead of decoding/fetching a second copy for ordinary art.
	if !backdrop && fallback == nil {
		if a := c.art[key+"#backdrop"]; a != nil && !a.failed {
			if a.retryAt.IsZero() {
				a.used = now
				return a
			}
			// Share its single upgrade request as well.
			return c.getWithLoader(url, true, source, load, failureSuffix)
		}
	}
	// A stricter local surface can share a successful bitmap without
	// suppressing the ordinary loader's own cover fallback on failure.
	failures := 0
	if failure := c.art[failureKey]; failure != nil && failure.failed {
		failure.used = now
		if failure.retryAt.IsZero() {
			return failure
		}
		if now.Before(failure.retryAt) {
			c.wakeArtworkRetry(failure.retryAt)
			return failure
		}
		failures = failure.failureCount
	}
	if c.busy[key] {
		return fallback
	}
	// Sidebar thumbnails are useful, but a large library must never occupy
	// every worker ahead of the actual playlist/track/player artwork.
	sidebar := c.sidebarDemand > 0
	if sidebar && c.sidebarBusy >= 2 {
		return fallback
	}
	// Don't queue offscreen work during rapid scrolling. Each completed
	// load redraws the app, giving the current viewport the next free slot.
	select {
	case c.sem <- struct{}{}:
	default:
		return fallback
	}
	c.busy[key] = true
	if sidebar {
		c.sidebarBusy++
	}
	appearanceRev := c.appearanceRev
	go func() {
		bmp, img, err := load(c.dir, url, source)
		provisional := err == errArtQualityFallback
		if provisional {
			err = nil
		}
		var blurred, matrix *image.RGBA
		var pal coverPalette
		var wordmarkInk ui.Color
		var wordmarkBounds ui.Rect
		if err == nil {
			if strings.HasPrefix(url, appearanceWordmarkPrefix) {
				var visible bool
				wordmarkInk, wordmarkBounds, visible = wordmarkDetails(img)
				if !visible {
					err = errAppearance
				}
			} else {
				pal = paletteOf(img)
			}
			if backdrop {
				blurred = blurImage(img)
				matrix = shrink(img, 112)
			}
		}
		c.post(func() {
			<-c.sem
			if sidebar {
				c.sidebarBusy--
			}
			delete(c.busy, key)
			if localAppearanceSource(url) && appearanceRev != c.appearanceRev {
				// A save/reset won the race. Let the following frame
				// request the new file; do not cache an obsolete result.
				return
			}
			if err != nil {
				if fallback != nil {
					// Even a complete outage must not replace the visible
					// thumbnail with an empty frame.
					c.scheduleArtUpgrade(fallback)
					return
				}
				if localAppearanceSource(url) {
					local, _, _ := strings.Cut(url, "#")
					if c.badAppearances == nil {
						c.badAppearances = map[string]bool{}
					}
					c.badAppearances[local] = true
				}
				failure := &artwork{failed: true, used: c.now()}
				// Provider covers may fail temporarily, or after a network
				// change. Never leave a visible cover permanently poisoned.
				// Local import and bounded specialist loaders retain their
				// existing validation/cache policies.
				if !localAppearanceSource(url) && !localMediaArtSource(url) && failureSuffix == "" && !strings.HasSuffix(url, folderFrontKey) {
					failure.failureCount = min(failures+1, 4)
					failure.retryAt = failure.used.Add(artworkRetryDelay(failure.failureCount))
					c.wakeArtworkRetry(failure.retryAt)
				}
				c.store(failureKey, failure)
				return
			}
			a := &artwork{bmp: bmp, tint: pal.c1, pal: &pal, used: c.now(), wordmarkInk: wordmarkInk, wordmarkBounds: wordmarkBounds}
			if blurred != nil {
				a.backdrop, a.matrixSource = ui.NewBitmap(blurred), matrix
			}
			if provisional {
				if fallback != nil {
					a.failureCount = fallback.failureCount
				}
				c.scheduleArtUpgrade(a)
			}
			c.store(key, a)
			// Shown by the frame post draws, the cover drops its pixels,
			// which its data decodes again if they are needed.
			if !keepArtPixels {
				time.AfterFunc(artRelease, func() { mygo.RunOnMain(bmp.ReleasePixels) })
			}
		})
	}()
	return fallback
}

// Allow only two additional visible attempts per cached entry; never poll
// a missing master or permanently small original indefinitely. One shared
// timer wakes the UI, and only a still-visible entry will start a worker.
func (c *artCache) scheduleArtUpgrade(a *artwork) {
	a.failureCount++
	if a.failureCount > 2 {
		a.retryAt = time.Time{}
		return
	}
	wait := 15 * time.Second
	if a.failureCount == 2 {
		wait = time.Minute
	}
	a.retryAt = c.now().Add(wait)
	c.wakeArtworkRetry(a.retryAt)
}

// artRelease is how long a cover keeps its pixels once loaded: past the
// frame that first shows it, and the smaller copies it shows from there.
const artRelease = 2 * time.Second

// keepArtPixels keeps the covers' pixels, for the scenes that take
// screenshots: CapturePage draws in software, whose helpers can sample a
// cover as ReleasePixels drops its pixels, and panic (raster.sample, MyGo
// v0.6.5-0.20261026). Windows draw on the GPU, which samples none.
var keepArtPixels bool

// loadArt fetches the cover at url, kept in dir or not, as a bitmap to draw
// and an image to measure.
func loadArt(dir, sized, supplied string) (*ui.Bitmap, image.Image, error) {
	bmp, img, err := loadRemoteArt(dir, sized, supplied)
	if err == errArtQualityFallback {
		err = nil
	}
	return bmp, img, err
}

// Only report an upgrade opportunity if the requested source actually
// failed and a different, visibly undersized rendition was substituted.
// A provider's own small original is rendered as-is and never retried.
var errArtQualityFallback = errors.New("temporary lower-resolution artwork")

func loadRemoteArt(dir, sized, supplied string) (*ui.Bitmap, image.Image, error) {
	primary, size, _ := strings.Cut(sized, "#")
	want, _ := strconv.Atoi(size)
	if want <= 0 {
		want = 640
	}
	failure := image.ErrFormat
	var bmp *ui.Bitmap
	var img image.Image
	validate := func(b []byte) error {
		var err error
		bmp, img, err = decodeArt(b, want)
		return err
	}
	result := func(src string) (*ui.Bitmap, image.Image, error) {
		r := img.Bounds()
		// Full-screen cover previews can ask for larger than the largest
		// available rendition. A 640px fallback is not an emergency
		// thumbnail and should not create repeated master requests.
		if src != primary && max(r.Dx(), r.Dy())*4 < min(want, 640)*3 {
			return bmp, img, errArtQualityFallback
		}
		return bmp, img, nil
	}
	for _, src := range spotify.CoverSources(sized, supplied) {
		if _, err := fetchValidatedCover(dir, src, 0, spotify.Fetch, validate); err == nil {
			return result(src)
		} else {
			failure = err
		}
	}
	// The same art may already be available at a different CDN size, for
	// example a sidebar thumbnail. Reuse that exact cached image rather
	// than adding more network requests or showing an empty square.
	for _, src := range spotify.CachedCoverAlternates(sized, supplied) {
		if _, err := readCachedCover(dir, src, 0, validate); err == nil {
			return result(src)
		}
	}
	return nil, nil, failure
}

// artPixels rounds physical-size requests into cache-friendly tiers. Small
// rendered art only gets a small texture; large and zoomed art can exceed
// the standard 640-pixel rendition, within a bounded decoded size.
func artPixels(dp, scale float32) int {
	want := int(math.Ceil(float64(dp * max(1.35, scale))))
	for _, tier := range [...]int{48, 64, 96, 128, 192, 256, 320, 400, 480, 600, 640, 800, 1024, 1400, 1800, 2304} {
		if want <= tier {
			return tier
		}
	}
	return 2304
}

// decodeArt decodes the available pixels without ever enlarging them.
// Compressed data lets the bitmap drop and later recover its GPU pixels.
func decodeArt(b []byte, want int) (*ui.Bitmap, image.Image, error) {
	b = stillCover(b)
	img, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, nil, err
	}
	if small := downscale(img, want); small != nil {
		var buf bytes.Buffer
		if small.Opaque() {
			err = jpeg.Encode(&buf, small, &jpeg.Options{Quality: 96})
		} else {
			err = png.Encode(&buf, small)
		}
		if err == nil {
			// Decode the encoded result: JPEG is lossy, so initial display and
			// later texture restoration must both use those same quantized pixels.
			bmp, err := ui.DecodeBitmap(buf.Bytes())
			return bmp, small, err
		}
	}
	// The requested rendition already fits, or re-encoding failed. Reuse
	// the original decode for display as well as color analysis.
	return ui.BitmapFromDecoded(img, b), img, nil
}

// downscale returns img scaled to want pixels along its longer side, or
// nil if it is already small enough.
func downscale(img image.Image, want int) *image.RGBA {
	r := img.Bounds()
	long := max(r.Dx(), r.Dy())
	if want <= 0 || long <= want {
		return nil
	}
	out := image.NewRGBA(image.Rect(0, 0, max(1, r.Dx()*want/long), max(1, r.Dy()*want/long)))
	draw.CatmullRom.Scale(out, out.Bounds(), img, r, draw.Src, nil)
	return out
}
func fetchImage(url string) (image.Image, error) {
	b, err := spotify.Fetch(url)
	if err != nil {
		return nil, err
	}
	return decodeImage(b)
}

func decodeImage(b []byte) (image.Image, error) {
	img, _, err := image.Decode(bytes.NewReader(stillCover(b)))
	return img, err
}

// stillCover returns the data of a cover that the decoders read. Some
// covers are animated WebP, whatever their name says, which they cannot:
// those show their first frame.
func stillCover(b []byte) []byte {
	if still := firstWebPFrame(b); still != nil {
		return still
	}
	return b
}

// firstWebPFrame returns the first frame of an animated WebP as a still
// WebP of its own, or nil if b is not one.
func firstWebPFrame(b []byte) []byte {
	if len(b) < 12 || string(b[:4]) != "RIFF" || string(b[8:12]) != "WEBP" {
		return nil
	}
	chunk := func(b []byte) (name string, body, rest []byte, ok bool) {
		if len(b) < 8 {
			return "", nil, nil, false
		}
		n := int(binary.LittleEndian.Uint32(b[4:8]))
		if n > len(b)-8 {
			return "", nil, nil, false
		}
		end := min(len(b), 8+n+n&1)
		return string(b[:4]), b[8 : 8+n], b[end:], true
	}
	riff := func(chunks ...[]byte) []byte {
		body := []byte("WEBP")
		for _, c := range chunks {
			body = append(body, c...)
		}
		out := binary.LittleEndian.AppendUint32([]byte("RIFF"), uint32(len(body)))
		return append(out, body...)
	}
	for rest := b[12:]; ; {
		name, body, next, ok := chunk(rest)
		if !ok {
			return nil
		}
		rest = next
		if name != "ANMF" || len(body) < 16 {
			continue
		}
		// A frame: where it sits, its size, how long it shows, then its
		// image as the chunks of a still WebP, its alpha first if any.
		w, h := body[6:9], body[9:12]
		frame := body[16:]
		var alpha []byte
		for len(frame) > 0 {
			name, _, after, ok := chunk(frame)
			if !ok {
				return nil
			}
			whole := frame[:len(frame)-len(after)]
			switch name {
			case "ALPH":
				alpha = whole
			case "VP8L":
				return riff(whole)
			case "VP8 ":
				if alpha == nil {
					return riff(whole)
				}
				// Alpha needs the extended header, which carries the size.
				vp8x := []byte{'V', 'P', '8', 'X', 10, 0, 0, 0, 0x10, 0, 0, 0}
				vp8x = append(append(vp8x, w...), h...)
				return riff(vp8x, alpha, whole)
			}
			frame = after
		}
		return nil
	}
}

// shrink averages img down to n×n pixels.
func shrink(img image.Image, n int) *image.RGBA {
	b := img.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, n, n))
	for y := range n {
		for x := range n {
			x0, x1 := b.Min.X+x*b.Dx()/n, b.Min.X+(x+1)*b.Dx()/n
			y0, y1 := b.Min.Y+y*b.Dy()/n, b.Min.Y+(y+1)*b.Dy()/n
			var r, g, bl, cnt uint32
			for yy := y0; yy < max(y1, y0+1); yy += max(1, (y1-y0)/4) {
				for xx := x0; xx < max(x1, x0+1); xx += max(1, (x1-x0)/4) {
					cr, cg, cb, _ := img.At(xx, yy).RGBA()
					r, g, bl, cnt = r+cr>>8, g+cg>>8, bl+cb>>8, cnt+1
				}
			}
			out.SetRGBA(x, y, color.RGBA{uint8(r / cnt), uint8(g / cnt), uint8(bl / cnt), 255})
		}
	}
	return out
}

// coverPalette is a cover's colors: up to three hues that cover much of
// it, the first the most, with where the first two sit on it (0 to 1
// across and down); how much of it is colored at all, from 0 for black,
// white and gray to 1; and how light it is.
type coverPalette struct {
	c1, c2, c3 ui.Color
	p1, p2     [2]float32
	vivid      float64
	lightness  float64
}

// paletteOf returns img's palette. Black shadows, however warm, count as
// gray, and faces weigh little, so that a portrait in black on white stays
// gray rather than turning brown; a cover with little color keeps its own
// grays, light above and dark below.
func paletteOf(img image.Image) coverPalette {
	const n = 28
	small := shrink(img, n)
	tot := float64(n * n)
	const buckets = 18
	var weight [buckets]float64
	var sumRGB [buckets][3]float64
	var sumPos [buckets][2]float64
	var gray, top, foot [3]float64
	var light, colored, neutral float64
	for y := range n {
		for x := range n {
			i := (y*n + x) * 4
			r, g, b := float64(small.Pix[i])/255, float64(small.Pix[i+1])/255, float64(small.Pix[i+2])/255
			gray[0], gray[1], gray[2] = gray[0]+r, gray[1]+g, gray[2]+b
			half := &top
			if y >= n/2 {
				half = &foot
			}
			half[0], half[1], half[2] = half[0]+r, half[1]+g, half[2]+b
			h, s, v := hsv(r, g, b)
			light += v
			// Chroma, not HSV's saturation, which runs high in the dark: a
			// black suit, RGB(44, 24, 19), has 0.57 of it but 0.1 of chroma.
			ch := math.Max(r, math.Max(g, b)) - math.Min(r, math.Min(g, b))
			if ch < 0.085 || v < 0.15 || v < 0.26 && ch < 0.16 && (h < 38 || h > 340) {
				neutral++
				continue
			}
			w := math.Pow(ch, 0.9) * math.Pow(s, 0.6)
			if h >= 4 && h <= 34 && ch < 0.36 && s < 0.56 {
				w *= 0.22 // skin
			}
			colored += w
			k := int(h/360*buckets) % buckets
			weight[k] += w
			sumRGB[k][0], sumRGB[k][1], sumRGB[k][2] = sumRGB[k][0]+r*w, sumRGB[k][1]+g*w, sumRGB[k][2]+b*w
			sumPos[k][0] += (float64(x) + 0.5) / n * w
			sumPos[k][1] += (float64(y) + 0.5) / n * w
		}
	}
	mean := func(c [3]float64, of float64) ui.Color {
		return ui.RGB(uint8(c[0]/of*255), uint8(c[1]/of*255), uint8(c[2]/of*255))
	}
	grayCol := mean(gray, tot)
	vivid := min(1, max(0, (colored/tot-0.012)/0.025))
	if neutral/tot > 0.78 && colored/tot < 0.03 {
		vivid *= 0.25
	}
	pal := coverPalette{
		c1: mean(top, tot/2), c2: mean(foot, tot/2), c3: grayCol,
		p1: [2]float32{0.3, 0.25}, p2: [2]float32{0.6, 0.75},
		vivid: vivid, lightness: light / tot,
	}

	// The hues, each with its neighbors', as far apart as two buckets.
	var score [buckets]float64
	for k := range buckets {
		score[k] = weight[k] + 0.35*(weight[(k+buckets-1)%buckets]+weight[(k+1)%buckets])
	}
	var picks []int
	for range 3 {
		best := -1
	bucket:
		for k := range buckets {
			for _, p := range picks {
				if d := (k - p + buckets) % buckets; d < 2 || d > buckets-2 {
					continue bucket
				}
			}
			if best < 0 || score[k] > score[best] {
				best = k
			}
		}
		if best < 0 || weight[best] <= 0.15 {
			break
		}
		picks = append(picks, best)
	}
	if len(picks) == 0 || vivid <= 0.05 {
		return pal
	}
	// hue is bucket k's color, toward the gray as the cover has less color,
	// and where it sits.
	hue := func(k int) (ui.Color, [2]float32) {
		prev, next := (k+buckets-1)%buckets, (k+1)%buckets
		w := weight[k] + 0.5*(weight[prev]+weight[next])
		at := func(s [][2]float64, i int) float64 { return (s[k][i] + 0.5*(s[prev][i]+s[next][i])) / w }
		var c [3]float64
		for i := range 3 {
			m := gray[i] / tot
			c[i] = m + ((sumRGB[k][i]+0.5*(sumRGB[prev][i]+sumRGB[next][i]))/w-m)*vivid
		}
		return ui.RGB(uint8(c[0]*255+0.5), uint8(c[1]*255+0.5), uint8(c[2]*255+0.5)), [2]float32{float32(at(sumPos[:], 0)), float32(at(sumPos[:], 1))}
	}
	pal.c1, pal.p1 = hue(picks[0])
	pal.c2, pal.p2 = pal.c1, [2]float32{1 - pal.p1[0], 1 - pal.p1[1]}
	if len(picks) >= 2 && score[picks[1]] >= score[picks[0]]*0.18 {
		pal.c2, pal.p2 = hue(picks[1])
	}
	pal.c3 = pal.c1.Mix(pal.c2, 0.5)
	if len(picks) >= 3 && score[picks[2]] >= score[picks[0]]*0.15 {
		pal.c3, _ = hue(picks[2])
	}
	return pal
}

// tintPalette is the palette of a cover of one color, tint.
func tintPalette(tint ui.Color) coverPalette {
	_, s, v := hsv(float64(tint.R)/255, float64(tint.G)/255, float64(tint.B)/255)
	vivid := 0.0
	if s > 0.12 {
		vivid = 1
	}
	return coverPalette{c1: tint, c2: tint, c3: tint, p1: [2]float32{0.3, 0.25}, p2: [2]float32{0.6, 0.75}, vivid: vivid, lightness: v}
}

func hsv(r, g, b float64) (h, s, v float64) {
	mx, mn := math.Max(r, math.Max(g, b)), math.Min(r, math.Min(g, b))
	v = mx
	if mx == 0 {
		return 0, 0, 0
	}
	s = (mx - mn) / mx
	d := mx - mn
	switch {
	case d == 0:
		h = 0
	case mx == r:
		h = math.Mod((g-b)/d, 6) * 60
	case mx == g:
		h = ((b-r)/d + 2) * 60
	default:
		h = ((r-g)/d + 4) * 60
	}
	if h < 0 {
		h += 360
	}
	return h, s, v
}

// blurImage returns img shrunk and blurred, more saturated, to fill a
// backdrop behind what plays, scaled up as smooth as it is.
func blurImage(img image.Image) *image.RGBA { return blurImageSaturation(img, 1.5) }

func blurImageSaturation(img image.Image, saturation float64) *image.RGBA {
	const n = 48
	small := shrink(img, n)
	px := make([][3]float64, n*n)
	for i := range px {
		r, g, b := float64(small.Pix[4*i]), float64(small.Pix[4*i+1]), float64(small.Pix[4*i+2])
		// More saturated, as light through colored glass.
		l := 0.3*r + 0.59*g + 0.11*b
		if saturation == 1 {
			px[i] = [3]float64{r, g, b}
		} else {
			px[i] = [3]float64{l + (r-l)*saturation, l + (g-l)*saturation, l + (b-l)*saturation}
		}
	}
	tmp := make([][3]float64, n*n)
	for range 3 {
		boxBlur(px, tmp, n, 5)
	}
	out := image.NewRGBA(image.Rect(0, 0, n, n))
	for i, p := range px {
		for c := range 3 {
			out.Pix[4*i+c] = uint8(math.Max(0, math.Min(255, p[c])))
		}
		out.Pix[4*i+3] = 255
	}
	return out
}

// boxBlur blurs px of n×n pixels by a box of radius r, across then down,
// clamping at the edges.
func boxBlur(px, tmp [][3]float64, n, r int) {
	at := func(i int) int { return max(0, min(n-1, i)) }
	for y := range n {
		for x := range n {
			var s [3]float64
			for k := -r; k <= r; k++ {
				p := px[y*n+at(x+k)]
				s[0], s[1], s[2] = s[0]+p[0], s[1]+p[1], s[2]+p[2]
			}
			d := float64(2*r + 1)
			tmp[y*n+x] = [3]float64{s[0] / d, s[1] / d, s[2] / d}
		}
	}
	for y := range n {
		for x := range n {
			var s [3]float64
			for k := -r; k <= r; k++ {
				p := tmp[at(y+k)*n+x]
				s[0], s[1], s[2] = s[0]+p[0], s[1]+p[1], s[2]+p[2]
			}
			d := float64(2*r + 1)
			px[y*n+x] = [3]float64{s[0] / d, s[1] / d, s[2] / d}
		}
	}
}
