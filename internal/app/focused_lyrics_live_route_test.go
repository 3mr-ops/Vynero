package app

import (
	"github.com/egoist/mygo/ui"
	"path/filepath"
	"testing"
	"time"
	"vinyl/internal/lyrics"
	"vinyl/internal/spotify"
)

// The actual Settings route and actual Now Playing view, matching the
// default provider and the reported Album / Velvet Room configuration.
// All song metadata and line timestamps are synthetic.
func TestFocusedSettingsSelectionRevealsLineTimedLyricsInNowPlaying(t *testing.T) {
	testLanguage(t, "en")
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.LyricsStyle = "classic"
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settings.AppTheme = "velvet-room"
	a.settings.LyricsVisualizer = "album"
	a.settings.LyricsTheme = "cover"
	a.settings.LyricsLanguage = "off"
	a.settings.LyricsProvider = ""
	a.settings.GlassIntensity = 0
	a.open(route{page: pageSettings})
	a.settingsSection = settingsLyrics
	view := ui.NewTester(a.view, 1360, 900)
	view.Frame()
	if err := view.Click("Classic lyrics"); err != nil {
		t.Fatalf("open actual style selector: %v", err)
	}
	view.Advance(300 * time.Millisecond)
	view.Frame()
	if err := view.Click("Focused lyrics"); err != nil {
		t.Fatalf("choose actual Focused style: %v", err)
	}
	view.Frame()
	if a.settings.LyricsStyle != "focused" {
		t.Fatalf("actual setting not selected: %q", a.settings.LyricsStyle)
	}
	a.pl.Cue([]spotify.Track{{ID: "full-route-focus-demo", Name: "Demo", Duration: 90000}})
	lines := lyrics.Build("[00:00.00]Cedar valley mountain lantern river meadow\n[00:08.00]Silver horizon", "", "")
	if len(lines) < 2 || lines[0].Timed || len(lines[0].Words) == 0 {
		t.Fatal("fixture is not default line-synchronized data with visual-only spreads")
	}
	a.pl.SetLyrics(lines)
	out := &findTestOutput{position: 100 * time.Millisecond}
	a.pl.AttachFixtureOutput(out)
	a.nowPlaying = true
	a.npPane = paneLyrics
	view.Frame()
	view.Advance(time.Second)
	saveTestFrame(t, view, "focused-first.png")
	futureInk := func() int {
		t.Helper()
		r, ok := view.Find(lines[0].Text)
		if !ok {
			t.Fatal("active lyric row missing from real Now Playing")
		}
		im := view.Image()
		n := 0
		for y := max(0, int(r.Y+5)); y < min(im.Bounds().Dy(), int(r.Y+r.H-5)); y++ {
			for x := max(0, int(r.X+180)); x < min(im.Bounds().Dx(), int(r.X+r.W-12)); x++ {
				p := im.RGBAAt(x, y)
				if p.R > 170 && p.G > 170 && p.B > 170 {
					n++
				}
			}
		}
		return n
	}
	before := futureInk()
	last := lines[0].Words[len(lines[0].Words)-1]
	out.position = last.Start + (last.End-last.Start)*3/4
	view.Frame()
	view.Advance(650 * time.Millisecond)
	after := futureInk()
	saveTestFrame(t, view, "focused-last.png")
	if after <= before+50 {
		t.Fatalf("full Now Playing failed to reveal later line-timed words: %d -> %d", before, after)
	}
	out.position = 100 * time.Millisecond
	view.Frame()
	view.Advance(650 * time.Millisecond)
	if back := futureInk(); back > before+15 {
		t.Fatalf("seeking backwards left waiting pixels: %d -> %d", before, back)
	}
	source, _ := a.pl.Lyrics()
	if source[0].Timed {
		t.Fatal("display-only estimates were incorrectly relabeled authored")
	}
	t.Logf("real Album/Velvet reader visible future-word ink: %d -> %d", before, after)
}

func TestFocusedNowPlayingIntroAndGapContext(t *testing.T) {
	testLanguage(t, "en")
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.LyricsStyle = "focused"
	a.settings.AppTheme = "velvet-room"
	a.settings.LyricsVisualizer = "album"
	a.settings.LyricsTheme = "cover"
	a.pl.Cue([]spotify.Track{{ID: "focused-context-fixture", Name: "Synthetic demo", Duration: 90000}})
	lines := lyrics.Build("[00:08.00]Cedar valley mountain lantern\n[00:12.00]\n[00:22.00]Silver horizon meadow\n[00:30.00]Quiet river", "", "")
	a.pl.SetLyrics(lines)
	o := &jewelPerfOutput{position: 5 * time.Second}
	a.pl.AttachFixtureOutput(o)
	a.nowPlaying = true
	a.npPane = paneLyrics
	view := ui.NewTester(a.view, 1360, 900)
	check := func(label, frame string) {
		t.Helper()
		view.Frame()
		view.Advance(time.Second)
		r, ok := view.Find(label)
		if !ok {
			t.Fatalf("upcoming lyric missing: %s", label)
		}
		im := view.Image()
		pixels := 0
		for y := max(0, int(r.Y+4)); y < min(im.Bounds().Dy(), int(r.Y+r.H-4)); y++ {
			for x := max(0, int(r.X+6)); x < min(im.Bounds().Dx(), int(r.X+r.W-6)); x++ {
				p := im.RGBAAt(x, y)
				if p.R > 65 && p.G > 65 && p.B > 65 {
					pixels++
				}
			}
		}
		if pixels < 40 {
			t.Fatalf("upcoming lyric panel blank: %s / %d pixels", label, pixels)
		}
		saveTestFrame(t, view, frame)
		t.Logf("%s: %d visible upcoming pixels", frame, pixels)
	}
	check("Cedar valley mountain lantern", "focused-intro.png")
	o.position = 16 * time.Second
	check("Silver horizon meadow", "focused-gap.png")
}
