package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"vinyl/internal/lyrics"
	"vinyl/internal/spotify"
)

func TestSharedLyricSizeSettingAndSurfaces(t *testing.T) {
	testLanguage(t, "en")
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.open(route{page: pageSettings})
	a.settingsSection = settingsLyrics
	tt := ui.NewTester(a.view, 1280, 1080)
	tt.Frame()
	if !tt.HasText("Lyric text size") {
		t.Fatal("missing visible lyric-size preference")
	}
	if err := tt.Click("Medium"); err != nil {
		t.Fatalf("open picker: %v", err)
	}
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if err := tt.Click("Small"); err != nil {
		t.Fatalf("select small: %v", err)
	}
	tt.Frame()
	data, err := os.ReadFile(a.settings.path)
	if err != nil {
		t.Fatal(err)
	}
	var saved settings
	if err = json.Unmarshal(data, &saved); err != nil || saved.LyricsTextSize != "small" {
		t.Fatalf("not persisted: %v / %q", err, saved.LyricsTextSize)
	}
	a.pl.Cue([]spotify.Track{{ID: "size-demo", Duration: 90000}})
	l := lyrics.Line{At: 0, End: 8 * time.Second, Text: "A still pond"}
	a.pl.SetLyrics([]lyrics.Line{l})
	a.pl.Hold(time.Second)
	var last float32
	for _, mode := range []string{"small", "", "large"} {
		a.settings.LyricsTextSize = mode
		v := ui.NewTester(func(c *ui.Context) { a.lyricsPane(c, a.pl.Current(), 250) }, 530, 250)
		v.Advance(time.Second)
		bounds, ok := v.Find(l.Text)
		if !ok || bounds.H <= last {
			t.Fatalf("main rendered row heights don't increase: %v <= %v", bounds, last)
		}
		last = bounds.H
	}
}

func TestReadableTimedWordOnActualReader(t *testing.T) {
	for _, words := range [][]string{{"Cedar ", "river ", "stone"}, {"نهر ", "بحيرة ", "وردة"}} {
		which := "en"
		if arabicLyric(words[0]) {
			which = "ar"
		}
		for _, reduced := range []bool{false, true} {
			a := newTestApp()
			a.settings = defaultSettings()
			a.settings.LyricsStyle = "focused"
			a.pl.Cue([]spotify.Track{{ID: "word-focus", Duration: 90000}})
			line := lyrics.Line{Text: strings.Join(words, ""), At: 0, End: 6 * time.Second, Timed: true}
			for i, w := range words {
				line.Words = append(line.Words, lyrics.Word{Text: w, Start: time.Duration(2*i) * time.Second, End: time.Duration(2*i+2) * time.Second})
			}
			a.pl.SetLyrics([]lyrics.Line{line})
			out := &findTestOutput{position: 3 * time.Second}
			a.pl.AttachFixtureOutput(out)
			v := ui.NewTesterWith(func(c *ui.Context) { c.Root().Background(ui.Hex("#000000")); a.lyricsPane(c, a.pl.Current(), 240) }, 560, 240, ui.TesterOptions{Dark: true, Preferences: ui.Preferences{ReduceMotion: reduced}})
			v.Advance(time.Second)
			v.Frame()
			var centroids [3]float64
			var masks [3]map[int]bool
			for _, at := range []time.Duration{2001 * time.Millisecond, 4500 * time.Millisecond, 900 * time.Millisecond} {
				out.position = at
				v.Frame()
				v.Advance(200 * time.Millisecond)
				im := v.Image()
				bounds, ok := v.Find(line.Text)
				if !ok {
					t.Fatalf("%s no shaped paragraph: %v", which, v.Texts())
				}
				slot := int(at / (2 * time.Second))
				masks[slot] = make(map[int]bool)
				var sum float64
				for y := max(0, int(bounds.Y)); y < min(im.Bounds().Dy(), int(bounds.Y+bounds.H)); y++ {
					for x := max(19, int(bounds.X)); x < min(im.Bounds().Dx()-19, int(bounds.X+bounds.W)); x++ {
						if im.RGBAAt(x, y).R >= 210 {
							sum += float64(x)
							masks[slot][y*im.Bounds().Dx()+x] = true
						}
					}
				}
				n := len(masks[slot])
				if n < 18 {
					t.Fatalf("%s reduced=%v at %s: no legible active ink in actual raster (%d pixels)", which, reduced, at, n)
				}
				centroids[slot] = sum / float64(n)
				if at == 4500*time.Millisecond && !reduced {
					saveTestFrame(t, v, "readable-current-"+which+".png")
				}
			}
			// A single bright patch must move through the shaped paragraph in reading
			// order; a player that leaves all sung words white fails the overlap test.
			for i := 1; i < 3; i++ {
				d := centroids[i] - centroids[i-1]
				if which == "ar" {
					d = -d
				}
				if d < 5 {
					t.Fatalf("%s reduced=%v: current ink stays put or moves backwards: %v", which, reduced, centroids)
				}
				shared := 0
				for pixel := range masks[i] {
					if masks[i-1][pixel] {
						shared++
					}
				}
				if shared*4 > min(len(masks[i-1]), len(masks[i])) {
					t.Fatalf("%s reduced=%v %d of bright pixels still lit in both cues", which, reduced, shared)
				}
			}

		}
	}
}

func TestReadableCueTaskbarRaster(t *testing.T) {
	for lang, text := range map[string]string{"en": "Copper violet lantern", "ar": "زهرة بلون السماء"} {
		l := lyrics.Line{At: 0, End: 6 * time.Second, Timed: true, Text: text}
		ws := strings.Fields(text)
		for i, w := range ws {
			l.Words = append(l.Words, lyrics.Word{Text: w, Start: time.Duration(2*i) * time.Second, End: time.Duration(2*i+2) * time.Second})
		}
		for _, hc := range []bool{false, true} {
			var m taskbarPhraseCache
			mode := ""
			at := 3 * time.Second
			tt := ui.NewTesterWith(func(c *ui.Context) {
				c.Root().Background(ui.Hex("#15151A"))
				m.setSizeMode(mode)
				drawTaskbarCue(c, &m, l, at, 1, 180, 28, "frost", "", "", "still", taskbarLyricArtwork{}, false)
			}, 180, 28, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true, HighContrast: hc}})
			tt.Frame()
			mid := m.size
			for _, pos := range []time.Duration{at, 5 * time.Second, time.Second} {
				at = pos
				tt.Frame()
				marked := ""
				for _, s := range m.spans {
					if s.Background.A != 0 {
						if marked != "" {
							t.Fatal("multiple current tokens")
						}
						marked = s.Text
						if !s.Underline {
							t.Fatal("missing non-color active cue")
						}
					}
				}
				if marked != ws[int(pos/(2*time.Second))] {
					t.Fatalf("%s hc=%t pos=%s got%q: current should follow seek", lang, hc, pos, marked)
				}
			}
			mode = "large"
			tt.Frame()
			if m.size <= mid {
				t.Fatal("strip ignored changed shared size")
			}
			if !hc {
				saveTestFrame(t, tt, "readable-strip-"+lang+".png")
			}
		}
	}
}
