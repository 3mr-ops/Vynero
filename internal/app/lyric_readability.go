package app

import (
	"github.com/egoist/mygo/ui"
	"vinyl/internal/l10n"
)

// Only scales lyric surfaces, never the application's interface or user zoom.
// The middle preset is intentionally more compact than the original reader.
var lyricSizeOptions = []struct{ id, label string }{{"small", "Small"}, {"", "Medium"}, {"large", "Large"}}

func lyricTextScale(mode string) float32 {
	switch mode {
	case "small":
		return .65
	case "large":
		return 1
	default:
		return .78
	}
}
func (a *app) lyricSizeSelect(c *ui.Context) {
	labels := []string{l10n.T("Small"), l10n.T("Medium"), l10n.T("Large")}
	selected := labels[1]
	for i, opt := range lyricSizeOptions {
		if opt.id == a.settings.LyricsTextSize {
			selected = labels[i]
		}
	}
	if ui.Select(c, &selected, labels).Label(l10n.T("Lyric text size")).Width(180).Changed() {
		for i, opt := range lyricSizeOptions {
			if selected == labels[i] {
				a.settings.LyricsTextSize = opt.id
				a.settings.save()
				a.redraw()
				break
			}
		}
	}
}
