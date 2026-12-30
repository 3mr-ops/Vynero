package app

import "github.com/egoist/mygo/ui"

func (a *app) customLyricsBed(highContrast bool) (ui.Color, bool) {
	if a.settings.LyricsTheme != "custom" || a.npPane != paneLyrics && a.npPane != paneStage {
		return ui.Transparent, false
	}
	c, ok := customThemeColor(a.settings.LyricsBackgroundColor)
	if !ok {
		c = ui.Hex("#392F54")
	}
	if highContrast {
		return ui.Hex("#09090B"), true
	}
	return paletteInk(c, ui.RGB(0, 0, 0), 4.5, white), true
}

func chooseLyricsBed(normal, custom ui.Color, enabled bool) ui.Color {
	if enabled {
		return custom
	}
	return normal
}
