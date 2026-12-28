package app

import (
	"github.com/egoist/mygo/ui"
	"unicode"
)

// Keep every saved ID valid. Group the broadly similar older sans choices
// separately instead of silently assigning a new face to someone's setting.
var taskbarLyricFonts = []struct{ id, label string }{
	{"condensed", "Oswald Condensed"},
	{"rounded", "Nunito Rounded"},
	{"hand", "Caveat Handwriting"},
	{"slab", "Arvo Slab"},
	{"graffiti", "Sedgwick Graffiti"},
	{"editorial", "Editorial Serif"}, {"mono", "Plex Mono"}, {"doto", "Nothing Doto"},
	{"", "Default"}, {"system", "System"}, {"inter", "Inter"}, {"geist", "Geist Sans"},
}

const taskbarLegacyFontsAt = 8

type taskbarLyricTypeface struct {
	family        string
	arabicPrimary string
	scale         float32
	weight        int
	tracking      float32
}

// Font registration is lazy and uses the same embedded OFL fonts already
// shipped with the app, without changing its theme or installing system fonts.
// A single stack per line preserves paragraph shaping across mixed scripts.
func taskbarLyricsTypeface(c *ui.Context, id, content string, short float32) taskbarLyricTypeface {
	spec := taskbarLyricTypeface{scale: 1, weight: 650}
	fallback := appFontJapanese // Latin, Arabic and Japanese/CJK fallbacks regardless of interface language.
	switch id {
	case "condensed", "rounded", "hand", "slab", "graffiti":
		spec.family = fallback
		spec.weight = 700
		switch id {
		case "condensed":
			spec.scale = 1.08
		case "hand":
			spec.scale = 1.18
		case "graffiti":
			spec.scale = 1.06
			spec.weight = 400
		case "slab":
			spec.scale = .95
		}
		// At very small physical heights a decorative stencil or pen is
		// harder to read than a plain face; high contrast uses the same guard.
		if (id == "graffiti" || id == "hand") && (short < 25 || c.Preferences().HighContrast) {
			spec.weight, spec.scale = 650, 1
			break
		}
		// Select one joined Arabic companion per family; never simulate
		// Latin-letter tracking or split Arabic glyph runs across spans.
		if containsArabicTaskbar(content) {
			switch id {
			case "hand", "graffiti":
				if fam := taskbarDisplayAssets["ruqaa"](); fam != "" {
					spec.family = fam + ", " + fallback
				}
			case "condensed":
				if registerQuoteTypefaces() == nil {
					spec.family = quoteKufiFamily + ", " + fallback
				}
			case "slab":
				if registerQuoteTypefaces() == nil {
					spec.family = quoteNaskhFamily + ", " + fallback
				}
			}
		}
		if fam := taskbarDisplayAssets[id](); fam != "" {
			spec.family = fam + ", " + spec.family
		}
	case "system":
		spec.weight = 450
		spec.family = appFontSystem + ", " + fallback
	case "inter":
		spec.weight = 850
		spec.family = fallback
	case "geist":
		spec.weight = 550
		spec.tracking = .06
		if registerCarbonBody() {
			spec.family = carbonBodyFamily + ", " + fallback
		} else {
			spec.family = fallback
		}
	case "editorial":
		spec.weight = 520
		if registerQuoteTypefaces() == nil {
			spec.family = quoteSerifFamily + ", " + quoteNaskhFamily + ", " + fallback
			spec.scale = .96
		} else {
			spec.family = fallback
		}
	case "mono":
		spec.weight = 500
		spec.tracking = .025
		if registerQuoteTypefaces() == nil {
			spec.family = quotePlexMonoFamily + ", " + quoteKufiFamily + ", " + fallback
			spec.scale = .96
		} else {
			spec.family = fallback
		}
	case "doto":
		spec.weight = 850
		if !c.Preferences().HighContrast && short >= 28 && carbonDisplaySupported(content) && registerCarbonDisplay() {
			spec.family = carbonDisplayFamily + ", " + fallback
			spec.scale = 1.10
		} else if registerCarbonBody() {
			spec.family = carbonBodyFamily + ", " + fallback
		} else {
			spec.family = fallback
		}
	}
	// Do not introduce tracking between joined letters or combining marks.
	for _, r := range content {
		if r > 127 && !unicode.Is(unicode.Latin, r) {
			spec.tracking = 0
			break
		}
	}
	return spec
}

func containsArabicTaskbar(text string) bool {
	for _, r := range text {
		if unicode.IsLetter(r) && unicode.Is(unicode.Arabic, r) {
			return true
		}
	}
	return false
}

// DirectWrite uses only the first family of a rich-text span; the paragraph
// provides the fallback collection. Choose the selected face explicitly for
// whole Arabic spans (never split joined letters). Keep the Latin-first
// stack on mixed runs, with the paragraph's matching fallback.
func (f taskbarLyricTypeface) fontForText(content string) string {
	if f.arabicPrimary == "" || !containsArabicTaskbar(content) {
		return f.family
	}
	for _, r := range content {
		if unicode.IsLetter(r) && !unicode.Is(unicode.Arabic, r) {
			return f.family
		}
	}
	return f.arabicPrimary
}

func (f *taskbarLyricTypeface) selectArabic(id, content string) {
	if id == "" || !containsArabicTaskbar(content) {
		return
	}
	face := registeredArabicLyricFace(id)
	if face == "" {
		return
	}
	f.family = arabicLyricStack(id, content, f.family)
	f.arabicPrimary = face + ", " + f.family
}
