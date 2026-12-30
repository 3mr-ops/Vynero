package app

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"vinyl/internal/lyrics"
	"vinyl/internal/spotify"
)

func TestFocusedLyricRevealEnvelope(t *testing.T) {
	// Exact 1.3.12 opacity, scale and glow reference at every display frame.
	for _, duration := range []time.Duration{180 * time.Millisecond, time.Second, 3 * time.Second} {
		w := lyrics.Word{Start: time.Second, End: time.Second + duration}
		for _, hz := range []int{90, 120, 180} {
			frame := time.Second / time.Duration(hz)
			for elapsed := -frame; elapsed <= duration+time.Second; elapsed += frame {
				pos := w.Start + elapsed
				lit := clamp01(float32(elapsed.Seconds() / max(.05, duration.Seconds())))
				opacity := .46 + .54*smoothWordRamp(lit)
				emphasis := sungWordEmphasis(pos, w, 0)
				expected := ui.InlineSpanFrame{Color: white.Alpha(opacity), KeepInParagraph: true}
				if emphasis > 0 {
					expected.Scale = 1 + .11*emphasis
					expected.Shadow = ui.NewTextShadow(0, 0, 12, white.Alpha(.55*emphasis))
				}
				got := focusedLyricWordPaint([]lyrics.Word{w}, 0, pos, 0, true, false, false, false)
				if got != expected {
					t.Fatalf("1.3.12 envelope mismatch at %v / %dHz: %+v != %+v", elapsed, hz, got, expected)
				}
				reduced := focusedLyricWordPaint([]lyrics.Word{w}, 0, pos, 0, true, false, false, true)
				if reduced.Scale != 0 || reduced.Shadow != (ui.TextShadow{}) || reduced.Color != expected.Color {
					t.Fatal("reduced motion is not the original color-only ramp")
				}
			}
		}
	}
}

// Exercise the original Focused graduated brightening on native surfaces.
// Waiting words remain dim and readable, bright ink progresses with cues.
func TestFocusedTimedWordRevealActualSurfaces(t *testing.T) {
	for _, lang := range []string{"en", "ar"} {
		for _, mode := range []string{"standard", "artwork-wash", "portrait", "jewel", "carousel"} {
			for _, reduced := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/%s/reduced=%v", lang, mode, reduced), func(t *testing.T) {
					testLanguage(t, lang)
					a := newTestApp()
					a.settings = defaultSettings()
					a.settings.LyricsStyle = "focused"
					a.npPane = paneLyrics
					a.settings.LyricsVisualizer = mode
					a.portraitShowing = mode == "portrait"
					a.pl.Cue([]spotify.Track{{ID: "word-reveal-fixture", Duration: 90000}})
					words := []string{"Cedar ", "Valley ", "Lantern"}
					if lang == "ar" {
						words = []string{"\u0627\u0644\u0641\u062c\u0631 ", "\u0627\u0644\u0646\u0647\u0631 ", "\u0627\u0644\u0645\u0635\u0628\u0627\u062d"}
					}
					line := lyrics.Line{Text: strings.Join(words, ""), At: 0, End: 12 * time.Second, Timed: true}
					for i, w := range words {
						line.Words = append(line.Words, lyrics.Word{Text: w, Start: time.Second + time.Duration(i)*4*time.Second, End: time.Duration(i+1) * 4 * time.Second})
					}
					a.pl.SetLyrics([]lyrics.Line{line})
					out := &findTestOutput{position: 500 * time.Millisecond}
					a.pl.AttachFixtureOutput(out)
					const w, h = 620, 370
					v := ui.NewTesterWith(func(c *ui.Context) {
						c.Root().Background(ui.Hex("#000000"))
						if mode == "carousel" {
							a.carouselCenteredLyrics(c, a.pl.Current(), w, h)
						} else if mode == "jewel" {
							a.pal.accent = ui.Hex("#ff0040")
							a.lyricsPaneSized(c, a.pl.Current(), h, true, 600)
						} else {
							a.lyricsPane(c, a.pl.Current(), h)
						}
					}, w, h, ui.TesterOptions{Dark: true, Preferences: ui.Preferences{ReduceMotion: reduced}})
					countInk := func(pos time.Duration) int {
						out.position = pos
						v.Frame()
						v.Advance(650 * time.Millisecond)
						im := v.Image()
						n := 0
						for y := 0; y < im.Bounds().Dy(); y++ {
							for x := 0; x < im.Bounds().Dx(); x++ {
								p := im.RGBAAt(x, y)
								if p.R > 150 && p.G > 150 && p.B > 150 {
									n++
								}
							}
						}
						return n
					}
					before := countInk(500 * time.Millisecond)
					first := countInk(3500 * time.Millisecond)
					second := countInk(7500 * time.Millisecond)
					third := countInk(11500 * time.Millisecond)
					if before > 40 || first < 30 || second <= first || third <= second {
						t.Fatalf("not an ink-on-cue progression: %d / %d / %d / %d", before, first, second, third)
					}
					if got := countInk(500 * time.Millisecond); got > before+40 {
						t.Fatalf("seek backwards leaves %d stale lyric pixels", got)
					}
					// Line-synchronized data uses existing display-only
					// interpolation, without changing its authored flag.
					line.Timed = false
					line.Words = lyrics.SpreadWords(line.Text, line.At, line.End)
					a.pl.SetLyrics([]lyrics.Line{line})
					early := countInk(line.Words[0].Start + (line.Words[0].End-line.Words[0].Start)*3/4)
					later := countInk(line.Words[len(line.Words)-1].Start + (line.Words[len(line.Words)-1].End-line.Words[len(line.Words)-1].Start)*3/4)
					if early < 80 || later <= early {
						t.Fatalf("line-only Focused does not progressively reveal: %d -> %d", early, later)
					}
					source, _ := a.pl.Lyrics()
					if source[0].Timed {
						t.Fatal("display-only estimates were marked authored")
					}
				})
			}
		}
	}
}
