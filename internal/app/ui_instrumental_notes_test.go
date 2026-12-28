package app

import (
	"bytes"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"vinyl/internal/l10n"
	"vinyl/internal/lyrics"
	"vinyl/internal/spotify"
)

func instrumentalFixture() (*app, *jewelPerfOutput) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pal = a.themePalette("material-dark", true)
	a.pl.Cue([]spotify.Track{{ID: "offline-rest-fixture", Name: "Paper Lanterns", Duration: 32000}})
	a.pl.SetLyrics(lyrics.Build("[00:01.00]An amber window\n[00:05.00]♪\n[00:16.00]A lantern wakes\n[00:26.00]End of the road", "", ""))
	o := &jewelPerfOutput{position: 8 * time.Second}
	a.pl.AttachFixtureOutput(o)
	return a, o
}

// Each reader keeps normal lyrics outside a break and exposes the same
// accessible, playing-only figure inside it. Seeking never waits for a timer.
func TestInstrumentalReaderSurfaces(t *testing.T) {
	for _, name := range []string{"stage", "carousel", "pane", "cd", "desktop", "mini", "material", "focus", "caption"} {
		t.Run(name, func(t *testing.T) {
			testLanguage(t, "en")
			a, o := instrumentalFixture()
			tr := a.pl.Current()
			d := &desk{a: a}
			view := ui.NewTester(func(c *ui.Context) {
				c.Root().Background(ui.Hex("#202835"))
				switch name {
				case "stage":
					a.stage(c, tr, white)
				case "carousel":
					a.carouselCenteredLyrics(c, tr, 750, 360)
				case "pane":
					a.lyricsPane(c, tr, 360)
				case "cd":
					a.lyricsPaneSized(c, tr, 360, true, 520)
				case "desktop":
					d.lyrics(c)
				case "mini":
					a.miniLyricsView(c, a.pal)
				case "material":
					a.materialCompanionLyricList(c)
				case "focus":
					a.carbonFocusArt(c, tr, nil, 750, 360)
				case "caption":
					a.mvLyrics(c, true)
				}
			}, 750, 360)
			check := func(want bool) {
				t.Helper()
				view.Frame()
				_, ok := view.AccessByRole(ui.RoleText, l10n.T("Instrumental passage"))
				if !ok {
					_, ok = view.AccessByRole(ui.RoleButton, l10n.T("Instrumental passage"))
				}
				if !ok {
					_, ok = view.AccessByRole(ui.RoleListItem, l10n.T("Instrumental passage"))
				}
				if ok != want {
					t.Fatalf("notes %v, want %v", ok, want)
				}
			}
			check(true)
			if name == "stage" || name == "desktop" {
				saveTestFrame(t, view, "instrumental-"+name+".png")
			}
			o.position = 16 * time.Second
			check(false)
			o.position = 5 * time.Second
			check(true)
			a.pl.TogglePlay()
			check(false)
		})
	}
}

// The actual notes change pixels while playing, not when motion is reduced.
// Paints during the break don't rebuild the containing view.
func TestInstrumentalPaintAndIdle(t *testing.T) {
	testLanguage(t, "ar")
	a, o := instrumentalFixture()
	builds := 0
	lines, loaded := a.pl.Lyrics()
	view := ui.NewTester(func(c *ui.Context) {
		builds++
		c.Root().Background(ui.Hex("#202835")).Center()
		if g, ok := a.instrumentalGap(c, lines, loaded); ok {
			a.instrumentalNotes(c, g, 28, white)
		}
	}, 230, 64)
	view.SetDirection(ui.RightToLeft)
	view.Frame()
	base := append([]byte(nil), view.Image().Pix...)
	n := builds
	o.position += 570 * time.Millisecond
	view.Advance(time.Second / 24)
	if bytes.Equal(base, view.Image().Pix) {
		t.Fatal("no visible movement")
	}
	if builds != n {
		t.Fatalf("paint alone rebuilt view %d times", builds-n)
	}
	view.SetPreferences(ui.Preferences{ReduceMotion: true})
	view.Frame()
	base = append(base[:0], view.Image().Pix...)
	n = builds
	o.position += 740 * time.Millisecond
	view.Advance(time.Second)
	if !bytes.Equal(base, view.Image().Pix) || builds != n {
		t.Fatal("reduced motion was not static")
	}
	saveTestFrame(t, view, "instrumental-rtl-reduced.png")
	a.pl.TogglePlay()
	view.Frame()
	n = builds
	view.Advance(3 * time.Second)
	if view.FramePending() || builds != n {
		t.Fatal("paused notes kept requesting work")
	}
}

// Loading, an empty track switch, a fresh timeline and a hidden view cannot
// inherit an old break; normal lyrics resume at the exact next line.
func TestInstrumentalWindowAndSourceReset(t *testing.T) {
	a, o := instrumentalFixture()
	lines, loaded := a.pl.Lyrics()
	view := ui.NewTester(func(c *ui.Context) {
		if g, on := a.instrumentalGap(c, lines, loaded); on {
			a.instrumentalNotes(c, g, 18, white)
		}
	}, 250, 45)
	seen := func() bool { view.Frame(); _, ok := view.Access(l10n.T("Instrumental passage")); return ok }
	if !seen() {
		t.Fatal("initial cue not drawn")
	}
	loaded = false
	if seen() {
		t.Fatal("old cue drawn during lyric load")
	}
	loaded = true
	view.SetWindowHidden(true)
	if seen() {
		t.Fatal("hidden window animating")
	}
	view.SetWindowHidden(false)
	o.position = 16 * time.Second
	if seen() {
		t.Fatal("caption boundary retained an old rest")
	}
	a.pl.Cue([]spotify.Track{{ID: "next-offline-fixture", Duration: 32000}})
	lines = lyrics.Build("[00:00.00]Original words here\n[00:29.00]And here", "", "")
	o.position = 8 * time.Second
	if seen() {
		t.Fatal("track change kept a rest not in the new timeline")
	}
	lines = nil
	if seen() {
		t.Fatal("missing lyrics presented as instrumental")
	}
}
