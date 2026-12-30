package app

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"vinyl/internal/l10n"
	"vinyl/internal/lyrics"
	"vinyl/internal/spotify"
)

// Click and drag every public Now Playing visualizer on a synthetic, held
// timeline. Positive x must always advance in both languages.
func TestEveryVisualizerSeekDirection(t *testing.T) {
	for _, lang := range []string{"en", "ar"} {
		t.Run(lang, func(t *testing.T) {
			testLanguage(t, lang)
			// Metadata and synthetic timed text are enough to exercise the exact
			// rendered transport controls; avoid expensive artwork generation.
			a := newTestApp()
			a.settings = defaultSettings()
			a.settings.Language = lang
			a.settings.LyricsTheme = "dark"
			a.settings.Fog = false
			a.pl.Cue([]spotify.Track{{ID: "seek-fixture", Name: "Synthetic track", Duration: 180000}})
			a.pl.SetLyrics(lyrics.Build("[00:00.00]Synthetic one\n[00:04.00]Synthetic two", "", ""))
			a.pl.Seek(5 * time.Second)
			a.nowPlaying, a.npOpen = true, true
			var sought time.Duration
			a.pl.Control = func(name string, v any) bool {
				if name == "seek" {
					sought = v.(time.Duration)
					a.pl.Hold(sought)
					a.pl.PauseLocalAtSleepDeadline(a.pl.LocalPlaybackEpoch())
				}
				return true
			}
			v := ui.NewTesterWith(func(c *ui.Context) { a.pal = paletteFor(c.Theme()); a.nowPlayingView(c, true) }, 1200, 720, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}, Dark: true})
			if lang == "ar" {
				v.SetDirection(ui.RightToLeft)
			}
			modes := append(append([]string{}, visualizerModes[:]...), prismMode)
			for _, mode := range modes {
				t.Run(mode, func(t *testing.T) {
					a.settings.LyricsVisualizer = mode
					a.npPane = paneLyrics
					if mode == coverCarouselMode {
						a.npPane = paneCarousel
					}
					a.pl.Hold(5 * time.Second)
					a.pl.PauseLocalAtSleepDeadline(a.pl.LocalPlaybackEpoch())
					v.Frame()
					rail, ok := v.AccessByRole(ui.RoleSlider, l10n.T("Playback position"))
					if !ok || rail.Bounds.W < 50 {
						t.Fatalf("missing seek rail: %+v", rail)
					}
					at := func(f float32) (float32, float32) {
						return rail.Bounds.X + rail.Bounds.W*f, rail.Bounds.Y + rail.Bounds.H/2
					}
					x, y := at(.75)
					v.ClickAt(x, y)
					if f := float64(sought) / float64(a.pl.Duration()); math.Abs(f-.75) > .04 {
						t.Fatalf("75%% click sought %.3f rail=%+v", f, rail.Bounds)
					}
					if mode != "album" && mode != jewelCaseMode {
						return
					}
					x, y = at(.2)
					v.Press(x, y)
					x2, y2 := at(.6)
					v.Move(x2, y2)
					v.Release(x2, y2)
					if f := float64(sought) / float64(a.pl.Duration()); math.Abs(f-.6) > .04 {
						t.Fatalf("20 to 60%% drag sought %.3f", f)
					}
					before := sought
					v.Key(0, ui.KeyRight)
					if sought <= before {
						t.Fatalf("right key went from %v to %v", before, sought)
					}
				})
			}
		})
	}
}

// Nothing fullscreen layouts share the same timeline; the elapsed and total
// numbers must flank the physical left-to-right seek rail in Arabic, too.
func TestArabicCarbonFocusTimeline(t *testing.T) {
	testLanguage(t, "ar")
	a := portraitTestApp(true)
	a.settings.AppTheme = carbonThemeID
	a.settings.Language = "ar"
	a.npPane, a.lyricsFull = paneLyrics, true
	a.npOpen = true
	var sought time.Duration
	a.pl.Control = func(name string, v any) bool {
		if name == "seek" {
			sought = v.(time.Duration)
			a.pl.Hold(sought)
			a.pl.PauseLocalAtSleepDeadline(a.pl.LocalPlaybackEpoch())
		}
		return true
	}
	v := ui.NewTesterWith(a.view, 1440, 880, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})

	v.SetDirection(ui.RightToLeft)
	for _, opt := range carbonScreenLayouts {
		t.Run(opt.name, func(t *testing.T) {
			a.settings.CarbonFullscreen = opt.id
			a.pl.Hold(5 * time.Second)
			a.pl.PauseLocalAtSleepDeadline(a.pl.LocalPlaybackEpoch())
			v.Frame()

			v.Frame()
			rail, ok := v.AccessByRole(ui.RoleSlider, l10n.T("Playback position"))
			if !ok {
				t.Fatal("missing focus track")
			}
			elapsed, h1 := v.AccessByRole(ui.RoleText, clock(5*time.Second))
			total, h2 := v.AccessByRole(ui.RoleText, clock(a.pl.Duration()))
			if !h1 || !h2 || elapsed.Bounds.X+elapsed.Bounds.W > rail.Bounds.X || total.Bounds.X < rail.Bounds.X+rail.Bounds.W {
				t.Fatalf("elapsed and duration not physically before/after rail: %+v / %+v / %+v (found %v/%v)", elapsed.Bounds, rail.Bounds, total.Bounds, h1, h2)
			}
			v.ClickAt(rail.Bounds.X+rail.Bounds.W*.75, rail.Bounds.Y+rail.Bounds.H/2)
			v.Frame()
			if f := float64(sought) / float64(a.pl.Duration()); math.Abs(f-.75) > .04 {
				t.Fatalf("75%% focus seek sought %.3f", f)
			}
		})
	}
}
