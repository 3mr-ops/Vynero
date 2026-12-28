package app

import (
	"github.com/egoist/mygo/ui"
	"unicode"
)

var taskbarLyricFonts = []struct{ id, label string }{
	{"", "Default"}, {"system", "System"}, {"inter", "Inter"}, {"geist", "Geist Sans"}, {"editorial", "Editorial Serif"}, {"mono", "Plex Mono"}, {"doto", "Nothing Doto"},
}

type taskbarLyricTypeface struct {
	family   string
	scale    float32
	weight   int
	tracking float32
}

// Font registration is lazy and uses the same embedded OFL fonts already
// shipped with the app, without changing its theme or installing system fonts.
// A single stack per line preserves paragraph shaping across mixed scripts.
func taskbarLyricsTypeface(c *ui.Context, id, content string, short float32) taskbarLyricTypeface {
	spec := taskbarLyricTypeface{scale: 1, weight: 650}
	fallback := appFontJapanese // Latin, Arabic and Japanese/CJK fallbacks regardless of interface language.
	switch id {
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
