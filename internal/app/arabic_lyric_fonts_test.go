package app

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"vinyl/internal/l10n"
	"vinyl/internal/lyrics"
	"vinyl/internal/spotify"
)

func TestExplicitArabicLyricSettings(t *testing.T) {
	for _, lang := range []string{"en", "ar"} {
		t.Run(lang, func(t *testing.T) {
			testLanguage(t, lang)
			a := newTestApp()
			a.settings = defaultSettings()
			a.settings.path = filepath.Join(t.TempDir(), "settings.json")
			a.settings.TaskbarLyricsFont = "slab"
			a.open(route{page: pageSettings})
			a.settingsSection = settingsLyrics
			view := ui.NewTester(a.view, 1440, 1000)
			view.Frame()
			if !view.HasText(l10n.T("Arabic lyrics font")) || !view.HasText(arabicLyricSpecimen) {
				t.Fatal("missing font controls from real lyrics settings")
			}
			for _, opt := range arabicLyricFaces[1:] {
				if err := view.Click(l10n.T(opt.label)); err != nil {
					t.Fatal(err)
				}
				view.Frame()
				data, err := os.ReadFile(a.settings.path)
				if err != nil {
					t.Fatal(err)
				}
				var loaded settings
				if err = json.Unmarshal(data, &loaded); err != nil {
					t.Fatal(err)
				}
				if loaded.LyricsArabicFont != opt.id || loaded.TaskbarLyricsFont != "slab" {
					t.Fatalf("lost preference: selected=%s saved=%s, latin=%s", opt.id, loaded.LyricsArabicFont, loaded.TaskbarLyricsFont)
				}
			}
			saveTestFrame(t, view, "Arabic-font-settings-"+lang+".png")
		})
	}
}

func TestExplicitArabicLyricRendererFaces(t *testing.T) {
	// No network or provider assets: one original sample, a mixed-script
	// phrase and an English control. Exercise native rich paragraphs and
	// the same taskbar paint path used by the Windows overlay.
	for _, txt := range []string{"نُور المَساء ينساب", "Beat نُور المَساء 24", "A quiet room"} {
		ar := containsArabicTaskbar(txt)
		for _, surface := range []string{"reader", "strip"} {
			t.Run(surface+"/"+txt, func(t *testing.T) {
				a := newTestApp()
				a.settings = defaultSettings()
				a.settings.TaskbarLyricsFont = "slab"
				a.pl.Cue([]spotify.Track{{ID: "arabic-face-fixture", Duration: 45000}})
				l := lyrics.Line{Text: txt, At: 0, End: 6 * time.Second, Timed: true}
				l.Words = lyrics.SpreadWords(txt, l.At, l.End)
				a.pl.SetLyrics([]lyrics.Line{l})
				a.pl.AttachFixtureOutput(&findTestOutput{position: 2400 * time.Millisecond})
				var cache taskbarPhraseCache
				w, h := 640, 200
				if surface == "strip" {
					w, h = 420, 42
				}
				view := ui.NewTesterWith(func(c *ui.Context) {
					c.Root().Background(ui.Hex("#192131"))
					if surface == "reader" {
						a.lyricsPane(c, a.pl.Current(), float32(h))
						return
					}
					cache.setArabicFont(a.settings.LyricsArabicFont)
					drawTaskbarCue(c, &cache, l, 2400*time.Millisecond, 1, float32(w), float32(h), "velvet", "focus", a.settings.TaskbarLyricsFont, "still", taskbarLyricArtwork{}, false)
				}, w, h, ui.TesterOptions{Dark: true, Preferences: ui.Preferences{ReduceMotion: true}})
				distinct := map[[32]byte]string{}
				var english []byte
				for _, opt := range arabicLyricFaces[1:] {
					a.settings.LyricsArabicFont = opt.id
					view.Advance(time.Second)
					view.Frame()
					img := view.Image()
					digest := sha256.Sum256(img.Pix)
					if first, exists := distinct[digest]; ar && exists {
						t.Fatalf("indistinguishable: %s vs %s on %s", first, opt.id, surface)
					}
					distinct[digest] = opt.id
					ink := 0
					for i := 0; i < len(img.Pix); i += 4 {
						if img.Pix[i] > 175 && img.Pix[i+1] > 175 && img.Pix[i+2] > 175 {
							ink++
						}
					}
					if ink < 10 {
						t.Fatalf("no visible text: %s", opt.id)
					}
					if !ar {
						if english == nil {
							english = bytes.Clone(img.Pix)
						} else if !bytes.Equal(english, img.Pix) {
							t.Fatalf("Arabic preference altered English pixels")
						}
					}
					if ar && surface == "strip" && !strings.Contains(cache.font.family, registeredArabicLyricFace(opt.id)) {
						t.Fatalf("no Arabic face in rendered strip %q", cache.font.family)
					}
					if txt == "نُور المَساء ينساب" {
						saveTestFrame(t, view, "Arabic-"+surface+"-"+opt.id+".png")
					}
				}
			})
		}
	}
}

func TestExplicitArabicLyricStackAllocs(t *testing.T) {
	const s = "نَسمة هادئة"
	arabicLyricStack("naskh", s, "")
	if n := testing.AllocsPerRun(100, func() { _ = arabicLyricStack("naskh", s, "") }); n != 0 {
		t.Fatalf("rebuilding a selected font allocates %v", n)
	}
	if got := arabicLyricStack("unknown", s, "keep"); got != "keep" {
		t.Fatal("unknown selection replaced fallback")
	}
}
