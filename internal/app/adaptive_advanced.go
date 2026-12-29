package app

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"vinyl/internal/l10n"
)

func (a *app) adaptiveAdvancedRows(c *ui.Context, row func(string, string, func()), local bool) {
	s := &a.settings
	savePlaylist := func() {
		a.pl.SetOverlapTuning(s.AdaptiveCue, s.AdaptiveHeadroom, s.AdaptiveRequireReady, s.AdaptiveBassExchange)
		a.changed()
	}
	saveLocal := func() {
		if !a.localFiles.mixing {
			a.localFiles.clearPlan()
			a.planLocalMix()
		}
		a.changed()
	}
	slider := func(key, label, hint, unit string, value *float64, max, step float64, save func()) {
		row(l10n.T(label), l10n.T(hint), func() {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, fmt.Sprintf("%g%s", *value, unit)).FontSize(12).Width(44)
				if ui.Slider(c.Key(key), value, 0, max).Step(step).Width(140).Label(l10n.T(label)).Changed() {
					save()
				}
			})
		})
	}
	toggle := func(key, label, hint string, value *bool, save func()) {
		row(l10n.T(label), l10n.T(hint), func() {
			if ui.Switch(c.Key(key), value).Label(l10n.T(label)).Changed() {
				save()
			}
		})
	}
	if !local {
		slider("adaptive-cue", "Incoming cue", "Skip this much of a buffered intro during an overlap. Zero preserves the full intro.", " s", &s.AdaptiveCue, 3, .5, savePlaylist)
		slider("adaptive-headroom", "Overlap headroom", "Reduce the combined level at the middle of the fade.", " dB", &s.AdaptiveHeadroom, 6, 1, savePlaylist)
		toggle("adaptive-buffered", "Require buffered next track", "Use a normal handoff if the next track is still buffering.", &s.AdaptiveRequireReady, savePlaylist)
		toggle("adaptive-bass", "Bass exchange", "Trade low frequencies during the fade when both tracks are already using the equalizer.", &s.AdaptiveBassExchange, savePlaylist)
		return
	}
	slider("adaptive-local-confidence", "Local match confidence", "Reject beat or phrase matches below this confidence. Zero uses the model minimum.", "%", &s.LocalMixConfidence, 100, 5, saveLocal)
	slider("adaptive-local-tempo", "Local tempo limit", "Reject blends that exceed this tempo change. Zero uses the model limit.", "%", &s.LocalMixTempoLimit, 12, 1, saveLocal)
	slider("adaptive-local-window", "Local analysis window", "Seconds of the outgoing ending and incoming intro to analyze. Zero uses 20 seconds. Values below 12 use 12 seconds.", " s", &s.LocalMixWindow, 30, 2, saveLocal)
	toggle("adaptive-local-phrase", "Local phrase matches only", "Use original playback unless the local model finds a phrase match.", &s.LocalMixPhraseOnly, saveLocal)
	toggle("adaptive-local-fallback", "Skip weak local blends", "Use original playback when the model offers only a smooth fallback.", &s.LocalMixNoFallback, saveLocal)
}
