package app

import (
	"image/color"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"vinyl/internal/l10n"
	"vinyl/internal/lyrics"
	"vinyl/internal/spotify"
)

// The old centered Wash moved a partly opaque rectangular mask into the
// middle of the window, producing a sharp seam and a nearly full-window
// control strip. Verify the actual original-art raster and real controls,
// including the queue layout transition in mirrored directions.
func TestArtworkWashFullBleedCompactNoLyrics(t *testing.T) {
	for _, tc := range []struct {
		lang string
		w, h int
	}{{"en", 1913, 1000}, {"ar", 980, 650}} {
		t.Run(tc.lang, func(t *testing.T) {
			testLanguage(t, tc.lang)
			a := newTestApp()
			a.settings = defaultSettings()
			a.settings.Language = tc.lang
			a.settings.LyricsVisualizer = "artwork-wash"
			a.settings.LyricsTheme = "dark"
			a.settings.GlassIntensity = 0
			a.settings.Fog = false
			a.settings.OnboardingTourCompleted = true
			a.npPane = paneLyrics
			a.nowPlaying = true
			blockThemeFixtureArtwork(a)
			src := "fixture:high-contrast-wash"
			// Saturated contrasting artwork over the almost black fallback, so a
			// misplaced panel boundary is visible in the actual rendered pixels.
			art := washFixtureArt(color.RGBA{243, 56, 35, 255})
			tr := washFixtureTrack("original", "spotify:album:fixture", src)
			tr.Artists = []spotify.Artist{{Name: "Fixture artist"}}
			a.art.original = activeOriginalArt{source: src, cover: art, finished: true}
			a.pl.Cue([]spotify.Track{tr})
			a.pl.SetLyrics(nil)
			var hero ui.Rect
			v := ui.NewTesterWith(func(c *ui.Context) {
				a.view(c)
				ui.Box(c).Absolute().Top(0).Left(0).Size(1, 1).PassThrough().AccessHidden(true).Draw(func(p *ui.Painter, _ ui.Rect) {
					if e := c.Resolve(a.npHeroCover); e.Valid() {
						hero = e.LayoutBounds()
					}
				})
			}, tc.w, tc.h, ui.TesterOptions{Dark: true, RefreshHz: 30, Now: time.Unix(1_700_000_000, 0)})
			if tc.lang == "ar" {
				v.SetDirection(ui.RightToLeft)
			}
			settle(v)
			getSeek := func() ui.Rect {
				for _, item := range v.AccessAll() {
					if item.Role == ui.RoleSlider && item.Name == l10n.T("Playback position") && !item.Offscreen && item.Bounds.Y < float32(tc.h-80) {
						return item.Bounds
					}
				}
				t.Fatalf("missing visualizer playback position: %v", v.AccessAll())
				return ui.Rect{}
			}
			checkFull := func() {
				t.Helper()
				if hero.X != 0 || math.Abs(float64(hero.W-float32(tc.w))) > 1 || hero.H < float32(tc.h-2) {
					t.Fatalf("not full bleed: %+v", hero)
				}
				y := int(float64(tc.h) * .35)
				ref := v.Image().RGBAAt(tc.w/2, y)
				if ref.R < ref.B+100 {
					t.Fatalf("original saturated artwork missing: %+v", ref)
				}
				for _, x := range []int{4, tc.w/5 - 1, tc.w / 5, tc.w - 5} {
					got := v.Image().RGBAAt(x, y)
					if math.Abs(float64(int(got.R)-int(ref.R))) > 4 || math.Abs(float64(int(got.G)-int(ref.G))) > 4 {
						t.Fatalf("hard vertical seam at x=%d: %+v versus %+v", x, got, ref)
					}
				}
			}
			checkFull()
			saveTestFrame(t, v, "Artwork-Wash-centered-"+tc.lang+".png")
			initial := getSeek()
			if initial.W > 440 || initial.W < 220 || math.Abs(float64(initial.X+initial.W*.5-float32(tc.w)*.5)) > 3 {
				t.Fatalf("giant or off-center controls: %+v", initial)
			}
			// The title is balanced against the actions rather than pinned to the
			// left edge of an oversized full-bleed control strip.
			title := ui.Rect{}
			var ok bool
			for _, item := range v.AccessAll() {
				if item.Name == tr.Name && !item.Offscreen && item.Bounds.Y < float32(tc.h-80) {
					title, ok = item.Bounds, true
					break
				}
			}
			if !ok || math.Abs(float64(title.X+title.W*.5-float32(tc.w)*.5)) > 20 {
				t.Fatalf("off-center title: %+v", title)
			}
			saveTestFrame(t, v, "Artwork-Wash-centered-"+tc.lang+".png")
			a.pl.SetLyricsPending()
			settle(v)
			checkFull()
			if p := getSeek(); p != initial {
				t.Fatalf("pending track reset controls: %+v", p)
			}
			click(t, v, l10n.T("List"))
			v.Advance(100 * time.Millisecond)
			mid := getSeek()
			midHero := hero
			v.Advance(500 * time.Millisecond)
			v.Frame()
			opened := getSeek()
			d := float32(1)
			if tc.lang == "ar" {
				d = -1
			}
			if (initial.X-opened.X)*d < 80 || (mid.X-opened.X)*d < 1 || (initial.X-mid.X)*d < 1 || math.Abs(float64(opened.W-initial.W)) > 1 || !(hero.W < midHero.W && midHero.W < float32(tc.w)) {
				t.Fatalf("noncontinuous queue motion: %+v → %+v → %+v; art %+v → %+v", initial, mid, opened, midHero, hero)
			}
			saveTestFrame(t, v, "Artwork-Wash-queue-"+tc.lang+".png")
			click(t, v, l10n.T("Show lyrics"))
			settle(v)
			checkFull()
			if getSeek() != initial {
				t.Fatal("controls didn't restore center")
			}
			a.pl.SetLyrics([]lyrics.Line{{At: 0, Text: "A synthetic test line"}})
			settle(v)
			if hero.W >= float32(tc.w)*.9 || a.noLyricsReaderHidden() {
				t.Fatalf("actual lyrics didn't restore the established reading wash: %+v", hero)
			}
		})
	}
}

// Portrait has room below its cover, even when lyrics do not exist. Reuse
// the real current/next rows without toggling or changing the playback queue.
func TestPortraitNoLyricsShowsActualQueue(t *testing.T) {
	for _, lang := range []string{"en", "ar"} {
		t.Run(lang, func(t *testing.T) {
			testLanguage(t, lang)
			a := portraitTestApp(lang == "ar")
			a.settings.Language = lang
			a.settings.OnboardingTourCompleted = true
			a.npPane = paneLyrics
			tr := *a.pl.Current()
			upcoming := tr
			upcoming.ID = "next-fixture"
			upcoming.Name = "Next synthetic track"
			a.pl.Cue([]spotify.Track{tr, upcoming})
			a.pl.SetLyricsPending()
			v := ui.NewTesterWith(a.view, 390, 780, ui.TesterOptions{Dark: true, Preferences: ui.Preferences{ReduceMotion: true, HighContrast: true}, Now: time.Unix(1_700_000_000, 0)})
			if lang == "ar" {
				v.SetDirection(ui.RightToLeft)
			}
			settle(v)
			if v.HasText(upcoming.Name) {
				t.Fatal("queue appeared during initial lyrics fetch")
			}
			a.pl.SetLyrics(nil)
			settle(v)
			queueRow := func() {
				t.Helper()
				r, ok := v.AccessByRole(ui.RoleButton, upcoming.Name)
				if !a.portraitShowing || !ok || r.Offscreen || r.Bounds.W < 100 || r.Bounds.Y+r.Bounds.H > 780 || v.HasText(l10n.T("Lyrics unavailable")) {
					t.Fatalf("actual upcoming row missing/clipped in portrait: %+v", r)
				}
				if a.npPane != paneLyrics || len(a.pl.Queue()) != 2 || a.pl.Current().ID != tr.ID {
					t.Fatal("portrait fallback changed playback selection")
				}
			}
			queueRow()
			saveTestFrame(t, v, "Portrait-queue-fallback-"+lang+".png")
			a.pl.SetLyricsPending()
			settle(v)
			queueRow()
			a.pl.SetLyrics([]lyrics.Line{{At: 0, Text: "Synthetic lyrics have arrived"}})
			settle(v)
			if v.HasText(upcoming.Name) || !v.HasText("Synthetic lyrics have arrived") {
				t.Fatal("arriving lyrics didn't restore the real lyrics view")
			}
		})
	}
}
