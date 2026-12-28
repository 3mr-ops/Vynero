package app

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"vinyl/internal/l10n"
)

// Separate from language and the Latin taskbar face. Empty/unknown preserves
// the exact existing layout. All four faces are embedded in the existing app.
var arabicLyricFaces = [...]struct{ id, label string }{
	{"", "Follow theme"},
	{"naskh", "Naskh · نسخ"},
	{"kufi", "Kufi · كوفي"},
	{"ruqaa", "Ruqaa · رقعة"},
	{"plex", "Plex · بلكس"},
}

const arabicLyricSpecimen = "هَذا سَطرٌ لِتَجرِبة الخَطّ"

func registeredArabicLyricFace(id string) string {
	switch id {
	case "naskh", "kufi":
		if registerQuoteTypefaces() == nil {
			if id == "kufi" {
				return quoteKufiFamily
			}
			return quoteNaskhFamily
		}
	case "ruqaa":
		return taskbarDisplayAssets["ruqaa"]()
	case "plex":
		return "IBM Plex Sans Arabic"
	}
	return ""
}

// First keep the chosen Latin-only face on mixed lines. Then resolve Arabic
// with its own face before an OS fallback can swallow the Arabic selection.
// Each paragraph is still shaped as a whole; letters/marks are never split.
func arabicLyricStack(id, content, base string) string {
	if id == "" || !containsArabicTaskbar(content) {
		return base
	}
	face := registeredArabicLyricFace(id)
	if face == "" {
		return base
	}
	latin, _, _ := strings.Cut(base, ",")
	switch latin {
	case "Oswald", "Nunito", "Caveat", "Arvo", "Sedgwick Ave Display", quoteSerifFamily, quotePlexMonoFamily, carbonBodyFamily, "Inter":
	default:
		latin = "Inter"
	}
	return arabicLyricStacks[[2]string{latin, face}]
}

// Finite family combinations avoid building a stack for each visible lyric
// and each render. The map contains names only; font assets remain lazy.
var arabicLyricStacks = func() map[[2]string]string {
	stacks := make(map[[2]string]string)
	for _, latin := range []string{"Oswald", "Nunito", "Caveat", "Arvo", "Sedgwick Ave Display", quoteSerifFamily, quotePlexMonoFamily, carbonBodyFamily, "Inter"} {
		for _, face := range []string{quoteNaskhFamily, quoteKufiFamily, "Aref Ruqaa", "IBM Plex Sans Arabic"} {
			stacks[[2]string{latin, face}] = latin + ", " + face + ", " + appFontJapanese
		}
	}
	return stacks
}()

func (a *app) lyricText(c *ui.Context, content string) ui.Element {
	return a.lyricFont(ui.Text(c, content), content)
}
func (a *app) lyricFont(e ui.Element, content string) ui.Element {
	if f := arabicLyricStack(a.settings.LyricsArabicFont, content, ""); f != "" {
		e.Font(f)
	}
	return e
}

// Reused by the main Lyrics and the Taskbar lyrics settings, including the
// exact mounted control tested offscreen. Each face has an actual Arabic
// sample in its button and the larger specimen updates live after selection.
func (a *app) arabicLyricFontPicker(c *ui.Context, p palette) {
	ui.Column(c).Grow(1).MinWidth(0).FillWidth().Gap(5).Children(func() {
		ui.Row(c.Key("options")).FillWidth().Wrap().Gap(5).Children(func() {
			for _, opt := range arabicLyricFaces {
				b := motionButton(c.Key("arabic-face-"+opt.id), l10n.T(opt.label)).AccessSelected(a.settings.LyricsArabicFont == opt.id)
				if f := registeredArabicLyricFace(opt.id); f != "" {
					b.Font("Inter, " + f + ", " + appFontJapanese)
				}
				if a.settings.LyricsArabicFont == opt.id {
					b.TextColor(p.accent)
				}
				if b.Clicked() && a.settings.LyricsArabicFont != opt.id {
					a.settings.LyricsArabicFont = opt.id
					a.lyricRows = lyricRows{}
					a.lyricAt = -2
					a.taskbarLyricsPreview = c.Now()
					a.settings.save()
					a.redraw()
				}
			}
		})
		a.lyricText(c.Key("specimen"), arabicLyricSpecimen).Direction(ui.RightToLeft).FontSize(19).FontWeight(550).LineHeight(1.45).TextColor(p.text).JoinedRTLInk(true)
	})
}
