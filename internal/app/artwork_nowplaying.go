package app

import (
	"bytes"
	"context"
	"errors"
	"image"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"vinyl/internal/spotify"
)

const (
	nowPlayingArtEdge      = 2304
	nowPlayingArtMaxPixels = 32 << 20
	nowPlayingArtMaxBytes  = 16 << 20
	nowPlayingArtRetry     = 20 * time.Second
)

// The active original lives outside the normal browsing cache: only one
// full texture can be retained; quick track skips cancel and discard stale
// work, and changing visualizer reuses the exact same decoded bitmap.
type activeOriginalArt struct {
	source            string
	cover             *artwork
	generation        uint64
	cancel            context.CancelFunc
	retry             *time.Timer
	releaseCPU        *time.Timer
	loading, finished bool
	attempts          int
}

func (c *artCache) nowPlayingOriginal(source string) *artwork {
	if localMediaArtSource(source) {
		return c.getWithSource(spotify.Sized(source, 1400), true, source)
	}
	current := &c.original
	if current.source != source {
		if current.cancel != nil {
			current.cancel()
		}
		if current.retry != nil {
			current.retry.Stop()
			current.retry = nil
		}
		if current.releaseCPU != nil {
			current.releaseCPU.Stop()
			current.releaseCPU = nil
		}
		current.generation++
		current.source, current.cover, current.finished, current.attempts = source, nil, false, 0
	}
	if source != "" && !current.loading && !current.finished {
		c.loadNowPlayingOriginal()
	}
	return current.cover
}

func (c *artCache) loadNowPlayingOriginal() {
	current := &c.original
	source, generation := current.source, current.generation
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	current.loading, current.cancel, current.attempts = true, cancel, current.attempts+1
	appearanceDir, appearanceRev := c.appearanceDir, c.appearanceRev
	go func() {
		var cover *artwork
		var transient bool
		if localAppearanceSource(source) {
			// Custom artwork is an app-owned, hash-verified local file.
			// It must never enter the CDN/original HTTP path.
			cover = loadActiveAppearanceCover(appearanceDir, source)
		} else {
			cover, transient = loadNowPlayingCover(ctx, c.dir, source)
		}
		cancel()
		c.post(func() {
			current := &c.original
			current.loading, current.cancel = false, nil
			if current.generation != generation {
				if current.source != "" && !current.finished {
					c.loadNowPlayingOriginal()
				}
				return
			}
			if localAppearanceSource(source) && appearanceRev != c.appearanceRev {
				// The same content-addressed name may have been reimported
				// while a previous decode was in flight.
				current.finished = false
				return
			}
			current.cover, current.finished = cover, true
			// An unscaled master already has compressed recovery data. Drop its
			// CPU RGBA after the renderer has uploaded it, preserving GPU quality.
			if cover != nil && cover.recoverableOriginal && !keepArtPixels {
				current.releaseCPU = time.AfterFunc(artRelease, func() {
					c.post(func() {
						if c.original.generation == generation && c.original.cover == cover {
							cover.bmp.ReleasePixels()
							c.original.releaseCPU = nil
						}
					})
				})
			}
			if cover == nil && localAppearanceSource(source) {
				if c.badAppearances == nil {
					c.badAppearances = map[string]bool{}
				}
				c.badAppearances[source] = true
			}
			if cover == nil && transient && current.attempts == 1 {
				current.retry = time.AfterFunc(nowPlayingArtRetry, func() {
					c.post(func() {
						current := &c.original
						if current.generation == generation && current.source != "" {
							current.retry = nil
							c.loadNowPlayingOriginal()
						}
					})
				})
			}
		})
	}()
}

// One active, bounded original for local album artwork. The import already
// normalized the real image to at most 1400px, so even smaller legitimate
// custom pictures are valid and no pixels are invented by an upscaler.
func loadActiveAppearanceCover(dir, source string) *artwork {
	if !strings.HasPrefix(source, appearancePrefix) {
		return nil
	}
	bmp, img, err := loadAppearanceArt(dir, spotify.Sized(source, 1400), source)
	if err != nil {
		return nil
	}
	pal := paletteOf(img)
	return &artwork{bmp: bmp, backdrop: ui.NewBitmap(blurImage(img)), matrixSource: shrink(img, 112), tint: pal.c1, pal: &pal, highResolution: true}
}

func activeCoverURLs(source string) []string {
	url := func(s string) string { u, _, _ := strings.Cut(s, "#"); return u }
	best, supplied := url(spotify.OriginalCover(source, nowPlayingArtEdge)), url(source)
	if best == "" {
		return nil
	}
	if best == supplied {
		return []string{best}
	}
	if best != url(spotify.Sized(source, 640)) {
		// If the supplied link was only one of Spotify's usual small
		// variants, the separate standard fallback already covers it.
		for _, size := range []int{48, 300, 640} {
			if supplied == url(spotify.Sized(source, size)) {
				return []string{best}
			}
		}
	}
	return []string{best, supplied}
}

func loadNowPlayingCover(ctx context.Context, dir, source string) (*artwork, bool) {
	type candidate struct {
		data   []byte
		pixels int
	}
	var files []candidate
	transient := false
	for _, url := range activeCoverURLs(source) {
		if ctx.Err() != nil {
			break
		}
		b, err := fetchActiveCover(ctx, dir, url, nowPlayingArtMaxBytes)
		if err != nil {
			var code coverStatusError
			if !errors.As(err, &code) || code == 429 || code >= 500 {
				transient = true
			}
			continue
		}
		b = stillCover(b)
		cfg, _, err := image.DecodeConfig(bytes.NewReader(b))
		if err != nil || cfg.Width <= 0 || cfg.Height <= 0 ||
			cfg.Width > nowPlayingArtMaxPixels/cfg.Height || max(cfg.Width, cfg.Height) <= 640 {
			continue
		}
		entry := candidate{b, cfg.Width * cfg.Height}
		if len(files) > 0 && entry.pixels > files[0].pixels {
			files = append([]candidate{entry}, files...)
		} else {
			files = append(files, entry)
		}
	}
	for _, entry := range files {
		if ctx.Err() != nil {
			return nil, transient
		}
		img, _, err := image.Decode(bytes.NewReader(entry.data))
		if err != nil {
			continue
		}
		var bmp *ui.Bitmap
		recoverable := false
		if bounded := downscale(img, nowPlayingArtEdge); bounded != nil {
			img = bounded
			bmp = ui.NewBitmap(img)
		} else {
			// Preserve the genuine image resolution and compressed original.
			// Decode data only on GPU resource loss, not on normal paints.
			bmp = ui.BitmapFromDecoded(img, entry.data)
			recoverable = true
		}
		pal := paletteOf(img)
		return &artwork{bmp: bmp, backdrop: ui.NewBitmap(blurImage(img)), matrixSource: shrink(img, 112), tint: pal.c1, pal: &pal, highResolution: true, recoverableOriginal: recoverable}, false
	}
	return nil, transient
}

// All Now Playing artful modes use this one source, independently of
// visualizer selection, view scale and window resizing.
func (a *app) nowPlayingCover(source string) *artwork {
	cache := a.art
	if cache == nil {
		return nil
	}
	if a.nowPlaying && (a.win == nil || a.win.IsVisible() && !a.win.IsMinimized()) {
		if cover := cache.nowPlayingOriginal(source); cover != nil {
			return cover
		}
	} else if cache.original.source == source && cache.original.cover != nil {
		return cache.original.cover // keep the same image during the close transition
	}
	return cache.getCover(source, 640, true)
}

// A compact portrait needs a new track's actual colors immediately, not a
// blocking wait for an original master. Borrow a same-art cached rendition
// (including a small dock/playlist cover) until the bounded upgrade is ready.
type portraitArtQuick struct {
	source    string
	revision  uint64
	scanAfter time.Time
	cover     *artwork
}

func portraitArtIdentity(source string) string {
	normalized, _, _ := strings.Cut(spotify.Sized(source, 640), "#")
	return normalized
}

func (a *app) portraitNowPlayingCover(source string, px int) *artwork {
	cache := a.art
	if cache == nil || source == "" {
		return nil
	}
	if px > 640 {
		if original := cache.nowPlayingOriginal(source); original != nil && !original.failed {
			return original
		}
	} else if cache.original.source == source && cache.original.cover != nil {
		return cache.original.cover
	} else if cache.original.source != "" && cache.original.source != source {
		// No obsolete full-resolution fetch should survive a new compact cover.
		cache.nowPlayingOriginal("")
	}
	// Ordinary artwork already computes a palette: no need to wait for a
	// full-size backdrop decode just to paint a small cover and gradient.
	q := &cache.portraitQuick
	if q.source != source || q.revision != cache.appearanceRev {
		*q = portraitArtQuick{source: source, revision: cache.appearanceRev}
	}
	if base := cache.getCover(source, 640, false); base != nil && !base.failed && base.bmp != nil {
		q.cover = nil
		return base
	}
	now := cache.now()
	if !now.Before(q.scanAfter) {
		q.scanAfter = now.Add(120 * time.Millisecond)
		identity := portraitArtIdentity(source)
		bestSize := 0
		bestKey := ""
		for key, candidate := range cache.art {
			if candidate == nil || candidate.failed || candidate.bmp == nil {
				continue
			}
			raw, suffix, _ := strings.Cut(key, "#")
			size, variant, _ := strings.Cut(suffix, "#")
			if n, err := strconv.Atoi(size); err != nil || n < 1 || (variant != "" && variant != "backdrop") {
				continue
			}
			if portraitArtIdentity(raw) != identity {
				continue
			}
			w, h := candidate.bmp.Size()
			if max(w, h) > bestSize {
				bestSize = max(w, h)
				bestKey = key
			}
		}
		if bestKey != "" {
			q.cover = cache.cached(bestKey)
		}
	}
	return q.cover
}

func (a *app) releaseNowPlayingOriginal() {
	if a.art == nil {
		return
	}
	source := a.art.original.source
	a.art.portraitQuick = portraitArtQuick{}
	a.art.nowPlayingOriginal("")
	if a.npArt != nil && a.npArt.highResolution {
		// If there is a normal rendition already loaded, reuse it for
		// ambient Settings previews. Don't start a download while closed.
		a.npArt = a.art.art[regularCoverRequest(source, 640)+"#backdrop"]
	}
}
