package app

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"vinyl/internal/lyrics"
	"vinyl/internal/spotify"
)

func focusedLayoutFixture(t *testing.T, lang string) (*app, string) {
	t.Helper()
	testLanguage(t, lang)
	a := newTestApp()
	a.settings = defaultSettings()
	a.npPane = paneLyrics
	a.pl.Cue([]spotify.Track{{ID: "focus-layout-fixture", Duration: 90000}})
	current, next := "Quiet violet horizon", "A silver river"
	if lang == "ar" {
		current, next = "\u0636\u0648\u0621 \u0627\u0644\u0641\u062c\u0631", "\u0646\u0647\u0631 \u0647\u0627\u062f\u0626"
	}
	a.pl.SetLyrics([]lyrics.Line{{Text: current, At: 0, End: 4 * time.Second}, {Text: next, At: 5 * time.Second, End: 8 * time.Second}})
	a.pl.Hold(time.Second)
	return a, current
}

func TestFocusedLyricsChangesActualSurface(t *testing.T) {
	modes := []struct {
		name, visualizer          string
		w, h                      int
		portrait, folio, carousel bool
		jewel                     float32
	}{
		{name: "wide", w: 1680, h: 620},
		{name: "artwork wash", visualizer: "artwork-wash", w: 1500, h: 620},
		{name: "portrait", w: 410, h: 410, portrait: true},
		{name: "jewel reader", w: 540, h: 480, folio: true, jewel: 500},
		{name: "carousel", visualizer: coverCarouselMode, w: 1000, h: 500, carousel: true},
	}
	for _, lang := range []string{"en", "ar"} {
		for _, mode := range modes {
			t.Run(fmt.Sprintf("%s/%s", lang, mode.name), func(t *testing.T) {
				a, current := focusedLayoutFixture(t, lang)
				a.settings.LyricsVisualizer = mode.visualizer
				a.portraitShowing = mode.portrait
				v := ui.NewTesterWith(func(c *ui.Context) {
					c.Root().Background(ui.Hex("#000000"))
					if mode.carousel {
						a.carouselCenteredLyrics(c, a.pl.Current(), float32(mode.w), float32(mode.h))
					} else {
						a.lyricsPaneSized(c, a.pl.Current(), float32(mode.h), mode.folio, mode.jewel)
					}
				}, mode.w, mode.h, ui.TesterOptions{Dark: true, Preferences: ui.Preferences{ReduceMotion: true}})
				rowHeight := func() float32 {
					t.Helper()
					v.Frame()
					v.Advance(600 * time.Millisecond)
					r, ok := v.Find(current)
					if !ok || r.H <= 0 {
						t.Fatalf("current lyric isn't rendered: %v", r)
					}
					return r.H
				}
				a.settings.LyricsStyle = "classic"
				classic := rowHeight()
				a.settings.LyricsStyle = "focused"
				focused := rowHeight()
				if focused < classic*.80 || focused > classic*1.45 {
					t.Fatalf("Focused unexpectedly changes the lyric footprint: %.1f vs %.1f", focused, classic)
				}
				if got := a.pl.SongPosition(); got != time.Second {
					t.Fatalf("switching presentation changed the song clock: %v", got)
				}
				a.settings.LyricsStyle = "classic"
				if got := rowHeight(); got != classic {
					t.Fatalf("Classic layout not restored: %.1f vs %.1f", got, classic)
				}
			})
		}
	}
}

// The deliberate Folio rail can be found by its distinct accent pixels;
// plain standard readers must not paint that universal leading strip.
func TestLyricLeadingRailOnlyInFolio(t *testing.T) {
	for _, lang := range []string{"en", "ar"} {
		for _, focused := range []bool{false, true} {
			for _, folio := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/focused=%t/folio=%t", lang, focused, folio), func(t *testing.T) {
					a, _ := focusedLayoutFixture(t, lang)
					a.pal.accent = ui.Hex("#ff0040")
					if focused {
						a.settings.LyricsStyle = "focused"
					}
					v := ui.NewTesterWith(func(c *ui.Context) {
						c.Root().Background(ui.Hex("#000000"))
						a.lyricsPaneStyled(c, a.pl.Current(), 260, folio)
					}, 600, 260, ui.TesterOptions{Dark: true, Preferences: ui.Preferences{ReduceMotion: true}})
					v.Advance(time.Second)
					im := v.Image()
					accentPixels := 0
					plainRailPixels := 0
					// The lyrics themselves begin after the row's 12 DIP
					// padding; a bright white strip in that leading margin
					// was the unwanted marker on generic visualizers.
					for y := 0; y < im.Bounds().Dy(); y++ {
						for x := 0; x < im.Bounds().Dx(); x++ {
							p := im.RGBAAt(x, y)
							if p.R > 150 && p.G < 70 && p.B > 20 {
								accentPixels++
							}
							if (x < 10 || x >= im.Bounds().Dx()-10) && p.R > 150 && p.G > 150 && p.B > 150 {
								plainRailPixels++
							}
						}
					}
					if folio && accentPixels < 8 {
						t.Fatalf("intentional Folio accent missing: %d", accentPixels)
					}
					if !folio && (accentPixels > 0 || plainRailPixels > 0) {
						t.Fatalf("standard reader painted a leading rail: accent=%d plain=%d", accentPixels, plainRailPixels)
					}
				})
			}
		}
	}
}
