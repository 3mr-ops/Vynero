package app

import (
	"fmt"
	"math"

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

// A dedicated taskbar text scale (percent of the compact reader's default).
// Old settings inherit their existing preset when first loaded; thereafter
// the slider is independent of the full-screen/main lyric size.
const taskbarLyricScaleMin = 60.0
const taskbarLyricScaleMax = 145.0

func (s settings) taskbarLyricsScaleValue() float64 {
	value := s.TaskbarLyricsScale
	if value <= 0 || math.IsNaN(value) || math.IsInf(value, 0) {
		value = math.Round(float64(lyricTextScale(s.LyricsTextSize)) / .78 * 100)
	}
	return min(taskbarLyricScaleMax, max(taskbarLyricScaleMin, value))
}

func (a *app) taskbarLyricsSizeSlider(c *ui.Context, p palette) {
	value := a.settings.taskbarLyricsScaleValue()
	label := l10n.T("Taskbar lyric text size")
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
		ui.Text(c, l10n.T("Lyric text size")).FontSize(13).FontWeight(700).TextColor(p.text).Grow(1)
		ui.Text(c, fmt.Sprintf("%.0f%%", value)).FontSize(12).FontFeatures("tnum").TextColor(p.accent)
	})
	ui.Row(c).Direction(ui.LeftToRight).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
		if ui.Slider(c.Key("taskbar-lyrics-size-slider"), &value, taskbarLyricScaleMin, taskbarLyricScaleMax).Step(1).Label(label).Grow(1).MinWidth(0).Changed() {
			a.settings.TaskbarLyricsScale = value
			a.taskbarLyricsPreview = c.Now()
			a.changed()
		}
		if motionButton(c.Key("taskbar-lyrics-size-reset"), l10n.T("Reset")).Label(l10n.T("Reset taskbar lyric text size")).Clicked() {
			a.settings.TaskbarLyricsScale = 100
			a.taskbarLyricsPreview = c.Now()
			a.changed()
		}
	})
}
