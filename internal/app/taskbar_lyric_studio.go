package app

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"time"
	"vinyl/internal/l10n"
	"vinyl/internal/lyrics"
)

func (s settings) taskbarLyricsPositionValue() float64 {
	if s.TaskbarLyricsPosition == nil {
		return 50
	}
	return min(100, max(0, *s.TaskbarLyricsPosition))
}

func taskbarLyricsWidthValue(width float64) float64 {
	if width == 0 {
		return 360
	}
	return min(800, max(180, width))
}

// Retired appearance choices fall back without touching the independent player,
// position, typeface, background or the operating system's Reduced Motion flag.
func (s *settings) restoreTaskbarStudioChoices() {
	if s.TaskbarLyricsMotion == "sweep" || s.TaskbarLyricsMotion == "still" {
		s.TaskbarLyricsMotion = ""
	}
	if s.TaskbarLyricsPresentation == "signal" {
		s.TaskbarLyricsPresentation = ""
	}
}

const (
	studioMotion       = "motion"
	studioPresentation = "presentation"
	studioBackground   = "background"
	studioLatin        = "latin"
	studioArabic       = "arabic"
	studioPlacement    = "placement"
)

func taskbarStudioSearchPane(label string) string {
	switch label {
	case "Lyrics presentation":
		return studioPresentation
	case "Lyrics background":
		return studioBackground
	case "Lyrics font", "Taskbar lyric text size":
		return studioLatin
	case "Taskbar Arabic lyrics font":
		return studioArabic
	case "Lyrics position", "Lyrics strip width", "Lyrics monitor":
		return studioPlacement
	}
	return studioMotion
}

var studioMotionIcons = map[string]*ui.SVG{
	"":      strokeIcon(`<path d="M4 13v5h5m5-13h6v6"/><path d="M4 8h1m0-4h1m4 0h1m-2 5h1m4 4h1m0 5h1m4-3h1m-11 0h1"/>`),
	"lift":  strokeIcon(`<path d="M4 19h16M6 15h12m-5-3V3m-4 4 4-4 4 4"/>`),
	"glide": strokeIcon(`<path d="M3 17h11M3 12h6m-5-5h7m3 4 5-5-5-4"/>`),
	"pulse": strokeIcon(`<path d="M2 13h5l2-5 3 10 3-14 3 9h4"/>`),
}
var studioTypeIcon = strokeIcon(`<path d="m3 18 5-12 5 12m-8-4h6m4-2c2-3 6-2 6 1v5m0-5h-3c-3 0-3 6 1 4"/>`)

func (a *app) taskbarStudioPanel(c *ui.Context, p palette, key string) ui.Element {
	fill, radius := p.sidebar, float32(12)
	if p.identity != nil {
		fill, radius = p.identity.raised, p.identity.panelRadius
	}
	e := ui.Column(c.Key(key)).FillWidth().MinWidth(0).Padding(12).Gap(8).Background(fill).Radius(radius).Border(1, p.hairline)
	switch {
	case a.pixelThemeActive():
		a.pixelFrame(c, e, fill, true)
	case a.y2kActive():
		a.y2kWindow(c, e, fill)
	case a.chromeActive():
		chromeTrim(e, radius, c.Preferences().HighContrast)
	case a.carbonActive():
		a.carbonSheet(c, e, fill, radius)
	}
	return e
}
func (a *app) taskbarStudioEnabled(c *ui.Context, p palette) {
	label := l10n.T("Show taskbar lyrics")
	ui.Row(c).MinHeight(26).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, label).FontSize(13).FontWeight(650).TextColor(p.text).Grow(1).MinWidth(0)
		if ui.Switch(c.Key("taskbar-lyrics-enabled"), &a.settings.TaskbarLyrics).Label(label).Changed() {
			a.changed()
		}
	})
}

type studioOptions = []struct{ id, label string }

func studioLabel(opts studioOptions, id string) string {
	for _, o := range opts {
		if o.id == id {
			return l10n.T(o.label)
		}
	}
	return ""
}
func (a *app) taskbarStudioRestart(c *ui.Context) {
	a.taskbarLyricsPreview = c.Now()
	c.AnimationFrame()
}

// Only one group expands. A collapsed row shows the value and, for fonts,
// an actual shaped specimen. Merely visiting this page never plays media,
// changes the strip, registers every face, or starts an animation loop.
func (a *app) taskbarLyricStudio(c *ui.Context, p palette, artwork func(string) taskbarLyricArtwork, placement func(*ui.Context, palette)) {
	s := &a.settings
	active := a.taskbarStudioPane
	if active == "" {
		active = studioMotion
	}
	cover := taskbarLyricArtwork{}
	if artwork != nil && s.TaskbarLyricsBackground == "album" {
		cover = artwork("album")
	}
	a.taskbarStudioPanel(c, p, "studio-stage").Children(func() {
		a.taskbarStudioEnabled(c.Key("on"), p)
		a.taskbarStudioPreview(c.Key("strip"), p, cover)
	})
	line := func(id, title, value string, glyph *ui.SVG, opts studioOptions, destination *string, extra func()) {
		open := active == id
		a.taskbarStudioPanel(c, p, "studio-"+id).Padding(7, 11).Gap(6).Children(func() {
			name := l10n.T(title)
			h := ui.ButtonBase(c.Key("open-"+id)).FillWidth().MinWidth(0).MinHeight(36).Padding(2, 3).AlignItems(ui.Center).Gap(10).Label(name).Expanded(open).FocusRing(true)
			if h.Hovered() {
				h.Background(p.hover).Radius(6)
			}
			h.Children(func() {
				identityIconAt(c, glyph, 17).Shrink(0).TextColor(p.accent)
				ui.Text(c, name).FontSize(14).FontWeight(660).Grow(1).MinWidth(0).TextColor(p.text)
				if id == studioLatin || id == studioArabic {
					arab := id == studioArabic
					a.taskbarStudioSpecimen(c, p, *destination, arab, true)
				}
				ui.Text(c, value).MaxLines(1).FontSize(12).FontWeight(550).Shrink(1).MinWidth(0).TextColor(p.muted)
				ic := identityIconAt(c, iconDown, 13).TextColor(p.muted).Shrink(0)
				if open {
					ic.Rotate(180)
				}
			})
			if h.Clicked() {
				if open {
					a.taskbarStudioPane = "closed"
				} else {
					a.taskbarStudioPane = id
				}
				c.AnimationFrame()
			}
			if !open {
				return
			}
			if opts != nil {
				a.taskbarStudioTiles(c.Key("tiles"), p, id, opts, *destination, cover, func(choice string) {
					if choice != *destination {
						*destination = choice
						if id == studioArabic {
							a.lyricRows = lyricRows{}
							a.lyricAt = -2
						}
						a.changed()
					}
					a.taskbarStudioRestart(c)
				})
			}
			if extra != nil {
				extra()
			}
		})
	}
	line(studioMotion, "Lyric animation", studioLabel(taskbarLyricMotions, s.TaskbarLyricsMotion), studioMotionIcons[s.TaskbarLyricsMotion], taskbarLyricMotions, &s.TaskbarLyricsMotion, nil)
	line(studioPresentation, "Lyrics presentation", studioLabel(taskbarLyricPresentations, s.TaskbarLyricsPresentation), iconLyrics, taskbarLyricPresentations, &s.TaskbarLyricsPresentation, nil)
	line(studioBackground, "Lyrics background", studioLabel(taskbarLyricBackgrounds, s.TaskbarLyricsBackground), iconCoverMode, taskbarLyricBackgrounds, &s.TaskbarLyricsBackground, nil)
	line(studioLatin, "Lyrics font", studioLabel(taskbarLyricFonts, s.TaskbarLyricsFont), studioTypeIcon, taskbarLyricFonts, &s.TaskbarLyricsFont, func() {
		a.taskbarLyricsSizeSlider(c.Key("scale"), p)
		if s.TaskbarLyricsFont == "doto" {
			ui.Text(c, l10n.T("Dotted letters use a readable fallback for other scripts, high contrast, or very narrow taskbars.")).FontSize(12).TextColor(p.muted)
		}
	})
	line(studioArabic, "Arabic lyrics font", studioLabel(arabicLyricFaces[:], s.LyricsArabicFont), studioTypeIcon, arabicLyricFaces[:], &s.LyricsArabicFont, func() {
		a.lyricText(c.Key("arabic-specimen"), arabicLyricSpecimen).Direction(ui.RightToLeft).FontSize(19).LineHeight(1.45).TextColor(p.text).JoinedRTLInk(true)
	})
	line(studioPlacement, "Lyrics placement", fmt.Sprintf("%.0f%% · %.0f", s.taskbarLyricsPositionValue(), taskbarLyricsWidthValue(s.TaskbarLyricsWidth)), iconSidebar, nil, nil, func() {
		if placement != nil {
			placement(c.Key("placement"), p)
		}
	})
}
func (a *app) taskbarStudioSpecimen(c *ui.Context, p palette, id string, arab, small bool) {
	txt := "Aa"
	if arab {
		txt = "أب"
	}
	size := float32(23)
	if small {
		size = 16
	}
	f := taskbarLyricsTypeface(c, id, txt, 42)
	if arab {
		f = taskbarLyricsTypeface(c, a.settings.TaskbarLyricsFont, txt, 42)
		f.family = arabicLyricStack(id, txt, f.family)
	}
	e := ui.Text(c, txt).FontSize(size * f.scale).FontWeight(f.weight).TextColor(p.text).MaxLines(1)
	if f.family != "" {
		e.Font(f.family)
	}
	if arab {
		e.Direction(ui.RightToLeft).JoinedRTLInk(true)
	}
}
func (a *app) taskbarStudioTiles(c *ui.Context, p palette, section string, options studioOptions, selected string, cover taskbarLyricArtwork, selectID func(string)) {
	// A grid uses the available settings-column width, never the monitor width.
	cols := min(4, len(options))
	if w := a.settingsContentWidth(c); w < 590 {
		cols = min(3, len(options))
		if len(options) == 4 {
			cols = 2
		}
		if w < 430 {
			cols = min(2, len(options))
		}
		if w < 230 {
			cols = 1
		}
	}
	for lo := 0; lo < len(options); lo += cols {
		group := options[lo:min(lo+cols, len(options))]
		ui.Row(c.Key(lo)).FillWidth().Gap(6).AlignItems(ui.Stretch).Children(func() {
			for _, o := range group {
				active := o.id == selected
				label := l10n.T(o.label)
				b := ui.ButtonBase(c.Key(o.id)).Column().Grow(1).Basis(0).MinWidth(0).Padding(5).Gap(4).AlignItems(ui.Stretch).Label(label).AccessSelected(active).FocusRing(true)
				r := float32(8)
				if p.identity != nil {
					r = min(13, p.identity.controlRadius)
				}
				border, fill := p.hairline, p.bg
				if active {
					border = p.accent
					fill = p.bg.Mix(p.accent, .11)
				} else if b.Hovered() {
					fill = p.hover
				}
				b.Radius(r).Background(fill).Border(1, border)
				b.Children(func() {
					chip := ui.Box(c).FillWidth().Height(33).Radius(max(2, r-2)).Center().Clip().Background(fill)
					switch section {
					case studioBackground:
						chip.LinearGradient(ui.LinearGradient{Angle: 145, From: p.accent.Mix(p.bg, .48), To: p.bg.Mix(p.text, .12)})
						chip.Draw(func(ink *ui.Painter, rect ui.Rect) {
							if o.id == "" {
								ink.Fill(rect, ui.Hex("#0C101A").Alpha(.68), 5)
							}
							art := cover
							if art.tint.A == 0 {
								art.tint = p.accent
							}
							drawTaskbarLyricSurface(ink, rect, o.id, 1, art)
						})
						chip.Children(func() { ui.Text(c, l10n.T("Lyrics")).FontSize(12).FontWeight(700).TextColor(white) })
					case studioLatin, studioArabic:
						chip.Children(func() { a.taskbarStudioSpecimen(c, p, o.id, section == studioArabic, false) })
					case studioPresentation:
						chip.Children(func() {
							spans := []ui.Span{{Text: l10n.T("glow"), Color: p.text, Weight: 700}}
							if o.id != "focus" {
								spans = append([]ui.Span{{Text: l10n.T("Soft") + " ", Color: p.muted}}, spans...)
							}
							ui.RichText(c, spans...).FontSize(15).TextAlign(ui.Center)
						})
					default:
						chip.Children(func() {
							icon := identityIconAt(c, studioMotionIcons[o.id], 26).TextColor(p.accent)
							if c.Direction() == ui.RightToLeft && o.id == "glide" {
								icon.Rotate(180)
							}
						})
					}
					if active {
						badge := ui.Box(c).Absolute().Top(4).Size(13, 13).Radius(7).Center().Background(p.accent)
						if c.Direction() == ui.RightToLeft {
							badge.Left(4)
						} else {
							badge.Right(4)
						}
						badge.Children(func() { identityIconAt(c, iconCheck, 10).TextColor(p.onAccent) })
					}
					ui.Text(c, label).FontSize(12).FontWeight(570).LineHeight(1.24).MaxLines(2).TextAlign(ui.Center).TextColor(p.text)
				})
				if b.Clicked() {
					selectID(o.id)
				}
			}
			if len(group) < cols {
				for i := len(group); i < cols; i++ {
					ui.Box(c.Key(i + 100)).Grow(1).Basis(0)
				}
			}
		})
	}
}

func (a *app) taskbarStudioPreview(c *ui.Context, p palette, cover taskbarLyricArtwork) {
	s := &a.settings
	sample := l10n.T("Let the music play")
	if a.taskbarStudioPane == studioLatin {
		sample = "Let the music play"
	} else if a.taskbarStudioPane == studioArabic || s.LyricsArabicFont != "" {
		sample = arabicLyricSpecimen
	}
	// The static example is supplied by the UI. Never derive word times from
	// real audio here. Keep this line's Words stable across animation frames.
	line := a.studioLyricDemo(sample)
	ui.Row(c.Key("preview-heading")).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
		ui.Text(c, l10n.T("Lyrics preview")).Grow(1).MinWidth(0).TextColor(p.muted).FontWeight(600).FontSize(12)
		replay := ui.ButtonBase(c.Key("replay-strip")).Size(30, 26).Radius(6).Center().Label(l10n.T("Replay lyric preview")).Tooltip(l10n.T("Replay lyric preview")).FocusRing(true)
		if replay.Hovered() {
			replay.Background(p.hover)
		}
		replay.Children(func() { identityIconAt(c, iconPlay, 13).TextColor(p.accent) })
		if replay.Clicked() {
			a.taskbarStudioRestart(c)
		}
	})
	ui.Box(c.Key("strip")).FillWidth().Height(76).MinWidth(0).Radius(8).Clip().Center().
		LinearGradient(ui.LinearGradient{Angle: 157, From: p.bg.Mix(p.accent, .19), To: p.bg.Mix(p.text, .09), Oklab: true}).Children(func() {
		elapsed := c.Now().Sub(a.taskbarLyricsPreview)
		on := !a.taskbarLyricsPreview.IsZero() && elapsed >= 0 && elapsed < line.End && !c.Preferences().ReduceMotion
		pos := 1750 * time.Millisecond
		if on {
			pos = elapsed
		}
		cache := &a.taskbarStudioPaint
		cache.setArabicFont(s.LyricsArabicFont)
		cache.setTaskbarScale(s.taskbarLyricsScaleValue())
		w := min(max(float32(60), a.settingsContentWidth(c)-50), float32(taskbarLyricsWidthValue(s.TaskbarLyricsWidth)), 460)
		wait := drawTaskbarReadout(c, cache, line, nil, pos, 1, w, 40, s.TaskbarLyricsBackground, s.TaskbarLyricsPresentation, s.TaskbarLyricsFont, s.TaskbarLyricsMotion, cover, on)
		if on {
			if bound := taskbarWordBoundary(line, pos); bound > 0 && (wait == 0 || bound < wait) {
				wait = bound
			}
			if wait == 0 {
				wait = line.End - elapsed
			}
			c.After(min(wait, line.End-elapsed))
		}
	})
}
func (a *app) studioLyricDemo(text string) lyrics.Line {
	if a.taskbarStudioLine.Text == text {
		return a.taskbarStudioLine
	}
	line := lyrics.Line{Text: text, End: 4 * time.Second, Timed: true}
	line.Words = lyrics.SpreadWords(text, line.At, line.End)
	a.taskbarStudioLine = line
	return line
}
