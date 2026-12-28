//go:build windows

package app

import (
	"time"

	"github.com/egoist/mygo/ui"
	"vinyl/internal/l10n"
	"vinyl/internal/lyrics"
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
	a.taskbarLyricsPositionOptions(c.Key("position"), p)
	a.taskbarLyricsStyleOptions(c.Key("style"), p)
	a.taskbarLyricsTypographyOptions(c.Key("type"), p)
	ui.Text(c, l10n.T("Lyrics preview")).FontSize(12).FontWeight(650).TextColor(p.muted)
	a.taskbarLyricsPreviewOptions(c.Key("preview"), p)
}

func (a *app) taskbarLyricsPositionOptions(c *ui.Context, p palette) {
	a.taskbarLyricsPlacementSettings(c.Key("placement"), p)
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

func (a *app) taskbarLyricsChoose(c *ui.Context, p palette, label string, options []struct{ id, label string }, value *string) {
	ui.Text(c, l10n.T(label)).FontSize(13).FontWeight(700).TextColor(p.text)
	ui.Row(c.Key(label)).Gap(6).Wrap().Children(func() {
		for _, option := range options {
			button := motionButton(c.Key(option.id), l10n.T(option.label)).AccessSelected(*value == option.id)
			if label == "Lyrics font" || label == "Classic fonts" {
				tf := taskbarLyricsTypeface(c, option.id, l10n.T(option.label), 42)
				button.Font(tf.family).FontWeight(tf.weight)
			}
			if *value == option.id {
				button.TextColor(p.accent)
			}
			if button.Clicked() {
				*value = option.id
				a.taskbarLyricsPreview = c.Now()
				a.changed()
			}
		}
	})
}
func (a *app) taskbarLyricsStyleOptions(c *ui.Context, p palette) {
	s := &a.settings
	a.taskbarLyricsChoose(c, p, "Lyrics background", taskbarLyricBackgrounds, &s.TaskbarLyricsBackground)
	a.taskbarLyricsChoose(c, p, "Lyrics presentation", taskbarLyricPresentations, &s.TaskbarLyricsPresentation)
	description := "Word highlight: keep the line visible and emphasize the current word."
	switch s.TaskbarLyricsPresentation {
	case "focus":
		description = "Word focus: show only the current timed word, or the whole line when word timings are unavailable."
	case "signal":
		description = "Signal reveal: show a progress trail through the timed words."
	}
	ui.Text(c, l10n.T(description)).FontSize(12).TextColor(p.muted)
	a.taskbarLyricsChoose(c, p, "Lyric animation", taskbarLyricMotions, &s.TaskbarLyricsMotion)
	ui.Text(c, l10n.T("Word highlighting uses synchronized word timings when available; otherwise the whole line is highlighted.")).FontSize(12).TextColor(p.muted)
}

func (a *app) taskbarLyricsTypographyOptions(c *ui.Context, p palette) {
	s := &a.settings
	a.taskbarLyricsSizeSlider(c.Key("lyric-text-size"), p)
	a.taskbarLyricsChoose(c, p, "Lyrics font", taskbarLyricFonts[:taskbarLegacyFontsAt], &s.TaskbarLyricsFont)
	a.taskbarLyricsChoose(c, p, "Classic fonts", taskbarLyricFonts[taskbarLegacyFontsAt:], &s.TaskbarLyricsFont)
	ui.Text(c, l10n.T("Arabic lyrics font")).FontSize(13).FontWeight(700).TextColor(p.text)
	a.arabicLyricFontPicker(c.Key("strip-arabic-lyrics-font"), p)
	if s.TaskbarLyricsFont == "doto" {
		ui.Text(c, l10n.T("Dotted letters use a readable fallback for other scripts, high contrast, or very narrow taskbars.")).FontSize(12).TextColor(p.muted)
	}
}

func (a *app) taskbarLyricsPreviewOptions(c *ui.Context, p palette) {
	s := &a.settings
	sample := l10n.T("Let the music play")
	// An explicitly chosen Arabic face must be visible even when the
	// interface language is English. Use the same strip paint path as live.
	if s.LyricsArabicFont != "" {
		sample = arabicLyricSpecimen
	}
	line := lyrics.Line{Text: sample, At: 0, End: 4 * time.Second, Timed: true}
	line.Words = lyrics.SpreadWords(line.Text, line.At, line.End) // static demo fixture only; not used for real lyrics
	ui.Box(c.Key("lyrics-preview")).FillWidth().Height(62).Radius(10).Clip().Background(ui.Hex("#292B34")).Center().Children(func() {
		pos := 1750 * time.Millisecond
		elapsed := c.Now().Sub(a.taskbarLyricsPreview)
		demo := elapsed >= 0 && elapsed < 3*time.Second && !c.Preferences().ReduceMotion
		if demo {
			pos = elapsed
		}
		var cache taskbarPhraseCache
		cache.setArabicFont(s.LyricsArabicFont)
		cache.setTaskbarScale(s.taskbarLyricsScaleValue())
		wait := drawTaskbarReadout(c, &cache, line, nil, pos, 1, min(max(float32(100), a.settingsContentWidth(c)-44), 360, float32(taskbarLyricsWidthValue(s.TaskbarLyricsWidth))), 42, s.TaskbarLyricsBackground, s.TaskbarLyricsPresentation, s.TaskbarLyricsFont, s.TaskbarLyricsMotion, a.taskbarLyricArtwork(s.TaskbarLyricsBackground), demo)
		if demo {
			if bound := taskbarWordBoundary(line, pos); bound > 0 && (wait == 0 || bound < wait) {
				wait = bound
			}
			if wait > 0 {
				c.After(min(wait, 3*time.Second-elapsed))
			}
		}

	})
	if motionButton(c.Key("replay-strip"), l10n.T("Replay lyric preview")).Clicked() {
		a.taskbarLyricsPreview = c.Now()
		c.AnimationFrame()
	}
}
