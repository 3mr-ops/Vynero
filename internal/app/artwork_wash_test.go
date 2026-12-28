package app

import (
	"image"
	"image/color"
	"image/draw"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"vinyl/internal/spotify"
)

func washFixtureArt(fill color.RGBA) *artwork {
	im := image.NewRGBA(image.Rect(0, 0, 320, 320))
	draw.Draw(im, im.Bounds(), image.NewUniform(fill), image.Point{}, draw.Src)
	pal := paletteOf(im)
	return &artwork{bmp: ui.NewBitmap(im), tint: pal.c1, pal: &pal, highResolution: true}
}

func washFixtureTrack(id, album, source string) spotify.Track {
	return spotify.Track{ID: id, UID: id + "-occurrence", Name: "Synthetic " + id, Album: spotify.Album{ID: album, Name: "Fixture album", PicURL: source}, Duration: 240000}
}

// Actual Now Playing used to build its square-cover layout when the new
// recording had no decoded image. Partial metadata also allowed the provider
// art to flash before the user's album customization resolved.
func TestArtworkWashHeldThroughAlbumMetadataAndCrossfade(t *testing.T) {
	testLanguage(t, "en")
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.LyricsVisualizer = "artwork-wash"
	a.settings.LyricsTheme = "dark"
	a.settings.GlassIntensity = 0
	a.nowPlaying = true
	a.npPane = paneLyrics
	blockThemeFixtureArtwork(a)
	oldURL, rawURL, thirdURL := "fixture:blue", "fixture:raw-red", "fixture:gold"
	oldAlbum, newAlbum, thirdAlbum := "spotify:album:blue", "spotify:album:custom", "spotify:album:gold"
	old := washFixtureArt(color.RGBA{20, 55, 240, 255})
	raw := washFixtureArt(color.RGBA{240, 18, 18, 255})
	custom := washFixtureArt(color.RGBA{20, 225, 65, 255})
	third := washFixtureArt(color.RGBA{240, 190, 20, 255})
	picture := strings.Repeat("a", 64)
	a.settings.appearances = map[string]collectionAppearance{
		appearanceKey("listener", newAlbum): {Picture: picture},
	}
	customURL := appearancePrefix + picture
	setOriginal := func(src string, pic *artwork) {
		a.art.original = activeOriginalArt{source: src, cover: pic, finished: true}
	}
	a.pl.Cue([]spotify.Track{washFixtureTrack("blue", oldAlbum, oldURL)})
	setOriginal(oldURL, old)
	var hero ui.Rect
	v := ui.NewTesterWith(func(c *ui.Context) {
		a.view(c)
		ui.Box(c).Absolute().Top(0).Left(0).Size(1, 1).PassThrough().AccessHidden(true).Draw(func(p *ui.Painter, _ ui.Rect) {
			if e := c.Resolve(a.npHeroCover); e.Valid() {
				hero = e.LayoutBounds()
			}
		})
	}, 1140, 860, ui.TesterOptions{Dark: true, RefreshHz: 12, Now: time.Unix(1000, 0)})
	v.Frame()
	v.Advance(npSettle + 200*time.Millisecond)
	v.Frame()
	bounds := hero
	if bounds.W < 540 || bounds.H < 800 {
		t.Fatalf("expected full-height Wash hero, got %+v", bounds)
	}
	blue := v.Image().RGBAAt(130, 405)
	if blue.B < blue.R+70 || a.npArt != old {
		t.Fatalf("initial wash blue lost: %+v", blue)
	}
	saveTestFrame(t, v, "Artwork-Wash-before.png")
	assertHeld := func(phase string) {
		t.Helper()
		p := v.Image().RGBAAt(130, 405)
		if a.npArt != old || a.artworkWash.shown != old || a.npArtSource != oldURL || hero != bounds || !a.immersiveArtwork() || p.B < p.R+70 {
			t.Fatalf("%s reverted the artwork/layout: pixel=%+v hero=%+v; expected %+v; source=%q", phase, p, hero, bounds, a.npArtSource)
		}
	}
	partial := washFixtureTrack("green", "", rawURL)
	a.pl.Cue([]spotify.Track{partial})
	// Even an already decoded provider cover must not appear when the
	// exact album and possible local override have yet to resolve.
	setOriginal(rawURL, raw)
	v.Frame()
	v.Advance(170 * time.Millisecond)
	v.Frame()
	assertHeld("partial Connect metadata")
	saveTestFrame(t, v, "Artwork-Wash-during-buffering.png")
	a.pl.Current().Album.ID = newAlbum
	if got := a.trackArtworkSource(a.pl.Current()); got != customURL {
		t.Fatalf("not resolved to local artwork: %q", got)
	}
	setOriginal(customURL, nil)
	v.Frame()
	assertHeld("custom picture pending")
	setOriginal(customURL, custom)
	v.Frame()
	if a.artworkWash.shown != custom || a.artworkWash.before != old || hero != bounds {
		t.Fatal("local picture did not start a bounded transition in the retained layout")
	}
	atStart := v.Image().RGBAAt(130, 405)
	v.Advance(170 * time.Millisecond)
	v.Frame()
	mid := v.Image().RGBAAt(130, 405)
	if mid.G <= atStart.G+25 || mid.G <= mid.R+50 || hero != bounds {
		t.Fatalf("incoming artwork did not quickly blend while preserving geometry: start=%+v mid=%+v hero=%+v", atStart, mid, hero)
	}
	saveTestFrame(t, v, "Artwork-Wash-crossfade.png")
	// Rapid skip during the fade. A fresh picture arriving before the
	// prior fade ends never grows the retained texture stack.
	a.pl.Cue([]spotify.Track{washFixtureTrack("gold", thirdAlbum, thirdURL)})
	setOriginal(thirdURL, nil)
	v.Frame()
	if a.artworkWash.shown != custom || a.npArt != custom || hero != bounds {
		t.Fatal("rapid buffering skip lost prior customized artwork")
	}
	setOriginal(thirdURL, third)
	v.Frame()
	if a.artworkWash.shown != third || a.artworkWash.before != custom || hero != bounds {
		t.Fatal("rapid retarget did not keep just the dominant prior image")
	}
	v.Advance(washFade + 100*time.Millisecond)
	v.Frame()
	after := v.Image().RGBAAt(130, 405)
	if after.R < after.B+65 || after.G < after.B+50 || a.artworkWash.before != nil || a.npArt != third || hero != bounds {
		t.Fatalf("artwork did not settle, pixel=%+v outgoing retained=%v", after, a.artworkWash.before != nil)
	}
	saveTestFrame(t, v, "Artwork-Wash-settled.png")
	t.Logf("wash retained exact hero %v; loading=%+v, t=0=%+v, t=170ms=%+v, settled=%+v, duration=%v", bounds, blue, atStart, mid, after, washFade)
	a.nowPlaying = false
	v.Frame()
	v.Advance(npSettle + 100*time.Millisecond)
	v.Frame()
	if a.artworkWash.active || a.artworkWash.shown != nil || a.artworkWash.before != nil {
		t.Fatal("outgoing/active wash art stayed retained after close")
	}
}

// Same-source promotion must not introduce an additional fade; reduced
// motion changes pictures immediately and account changes never retain art.
func TestArtworkWashInstantAndNoIdlePaint(t *testing.T) {
	blue, green := washFixtureArt(color.RGBA{15, 45, 245, 255}), washFixtureArt(color.RGBA{20, 235, 65, 255})
	tr := washFixtureTrack("one", "spotify:album:one", "fixture:one")
	var wash artworkWashState
	pic := blue
	src := tr.Album.PicURL
	var gen int
	v := ui.NewTesterWith(func(c *ui.Context) {
		wash.present(c, &tr, src, true, pic, gen, "artwork-wash")
		ui.Box(c).Fill().Draw(wash.paint)
	}, 440, 500, ui.TesterOptions{Now: time.Unix(1000, 0), RefreshHz: 12, Preferences: ui.Preferences{ReduceMotion: true}})
	v.Frame()
	pic = green
	src = "fixture:two"
	tr.ID = "two"
	tr.UID = "two"
	v.Frame()
	if p := v.Image().RGBAAt(130, 200); p.G < p.B+80 || wash.before != nil || v.FramePending() {
		t.Fatalf("reduced motion was not instant/idle: %+v %v", p, v.FramePending())
	}
	gen++
	pic = nil
	v.Frame()
	if wash.shown != nil || wash.before != nil {
		t.Fatal("prior profile's artwork survived a profile change")
	}
	// Fast-in/slow-out crossfade math is bounded and returns exact endpoints.
	o, i := washBlend(0)
	if o != 1 || i != 0 {
		t.Fatal("fade begins non-opaque")
	}
	o, i = washBlend(.25)
	if o < .95 || i < .55 || i > .65 || o+i*(1-o) < .98 {
		t.Fatalf("unexpected asymmetric coverage: %v,%v", o, i)
	}
	o, i = washBlend(1)
	if o != 0 || i != 1 {
		t.Fatal("fade does not settle")
	}
}

// Album-scoped mode selection follows a known exact album while missing
// metadata keeps the previously chosen Wash until a real album or explicit
// global choice arrives.
func TestArtworkWashAlbumScopedPartialMode(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.LyricsVisualizer = "album"
	a.albumVisualizer.account = a.profile.UserID
	a.albumVisualizer.modes = map[string]string{"spotify:album:wash": "artwork-wash"}
	a.pl.Cue([]spotify.Track{washFixtureTrack("one", "spotify:album:wash", "fixture:one")})
	if a.lyricsVisualizerMode() != "artwork-wash" {
		t.Fatal("album selection missing")
	}
	a.artworkWash = artworkWashState{active: true, global: "album", accountGen: a.accountGen}
	a.pl.Cue([]spotify.Track{washFixtureTrack("two", "", "fixture:two")})
	if a.lyricsVisualizerMode() != "artwork-wash" {
		t.Fatal("partial album dropped the selected wash")
	}
	a.settings.LyricsVisualizer = "bars"
	if a.lyricsVisualizerMode() != "bars" {
		t.Fatal("explicit selection did not win")
	}
	a.settings.LyricsVisualizer = "album"
	a.pl.Current().Album.ID = "spotify:album:different"
	if a.lyricsVisualizerMode() != "album" {
		t.Fatal("resolved album did not regain its actual mode")
	}
}

// Painting just the real new Wash layer stops requesting active frames
// once the finite crossfade has completed, releasing the outgoing bitmap.
func TestArtworkWashSettledDoesNotKeepPainting(t *testing.T) {
	blue, green := washFixtureArt(color.RGBA{15, 45, 245, 255}), washFixtureArt(color.RGBA{20, 235, 65, 255})
	tr := washFixtureTrack("one", "spotify:album:one", "fixture:one")
	var wash artworkWashState
	pic := blue
	v := ui.NewTesterWith(func(c *ui.Context) {
		wash.present(c, &tr, tr.Album.PicURL, true, pic, 0, "artwork-wash")
		ui.Box(c).Fill().Draw(wash.paint)
	}, 440, 500, ui.TesterOptions{Now: time.Unix(1000, 0), RefreshHz: 12})
	v.Frame()
	tr.ID = "two"
	tr.UID = "two"
	tr.Album.PicURL = "fixture:two"
	pic = green
	v.Frame()
	if wash.before != blue || !v.FramePending() {
		t.Fatal("finite animation did not start")
	}
	v.Advance(washFade + 170*time.Millisecond)
	v.Frame()
	if wash.before != nil || v.FramePending() {
		t.Fatalf("settled wash retained old bitmap or requested paint")
	}
}
