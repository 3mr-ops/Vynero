//go:build windows

package app

import (
	"github.com/egoist/mygo/ui"
	"vinyl/internal/l10n"
)

func (a *app) taskbarLyricArtwork(background string) taskbarLyricArtwork {
	if background != "album" || a.art == nil || a.playbackPlayer().Current() == nil {
		return taskbarLyricArtwork{}
	}
	if cover := a.art.getCover(a.trackArtworkSource(a.playbackPlayer().Current()), 120, true); cover != nil && !cover.failed {
		return taskbarLyricArtwork{materialNeutralBackdrop(cover), cover.tint}
	}
	return taskbarLyricArtwork{}
}

func (a *app) taskbarLyricsOptions(c *ui.Context, p palette) {
	a.taskbarLyricStudio(c, p, a.taskbarLyricArtwork, a.taskbarLyricsPositionOptions)
}
func (a *app) taskbarLyricsPositionOptions(c *ui.Context, p palette) {
	a.taskbarLyricsPlacementControls(c.Key("placement"), p)
	s := &a.settings
	if s.TaskbarLyrics {
		status := a.taskbarLyricsStatus
		if status == "" {
			lines, loaded := a.playbackPlayer().Lyrics()
			status = taskbarLyricDataStatus(true, a.playbackPlayer().Current() != nil, loaded, lines)
			if status == "" {
				status = "Waiting for taskbar placement."
			}
		}
		ui.Text(c, l10n.T(status)).FontSize(12).TextColor(p.muted)
		if status == "No lyrics were returned for this song." && motionButton(c.Key("retry-taskbar-lyrics"), l10n.T("Retry lyrics")).Clicked() {
			if a.playbackPlayer().RetryMissingLyrics() {
				a.setTaskbarLyricsStatus("Loading lyrics.")
				a.redraw()
			}
		}
	}
}
