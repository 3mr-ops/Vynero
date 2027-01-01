package app

import (
	"math"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"vinyl/internal/l10n"
	"vinyl/internal/spotify"
)

const (
	artworkGlowMode     = "artwork-glow"
	mainWindowMinWidth  = 880
	mainWindowMinHeight = 580
	portraitMinWidth    = 350
	portraitEnterWidth  = 675
	portraitExitWidth   = 715
	portraitGlowFPS     = 30
)

func portraitForWidth(w float32, was bool) bool {
	if was {
		return w < portraitExitWidth
	}
	return w <= portraitEnterWidth
}

func (a *app) portraitAvailable() bool {
	tr := a.playbackPlayer().Current()
	return tr != nil && !tr.Episode && (a.npPane == paneLyrics || a.npPane == paneMaterialCover) && !a.theater() &&
		!(a.playbackPlayer().ShowsVideo() && a.mvPage() != nil)
}

type verticalPlayerWindow interface {
	IsFullScreen() bool
	SetFullScreen(bool)
	IsMaximized() bool
	Maximize()
	Unmaximize()
	ContentBounds() mygo.Rectangle
	SetContentBounds(mygo.Rectangle)
	SetContentSize(int, int)
}

type verticalPlayerSize struct {
	pending, wasMaximized, restoreRequested bool
	pinned, toolsOpen                       bool
	landscape                               bool
	before                                  mygo.Rectangle
	art                                     portraitArtState
}

// A menu selection resizes the native window itself, never a second window
// or a strip with empty sidebars. A manual resize doesn't overwrite the
// size to restore after leaving the mode.
func (v *verticalPlayerSize) sync(win verticalPlayerWindow, selected bool) bool {
	if !selected {
		v.pending = false
		requested := v.restoreRequested
		v.restoreRequested = false
		// If the user already brought the portrait to full/maximized size,
		// selecting a different visualizer should keep that large window.
		if requested && (win.IsFullScreen() || win.IsMaximized()) {
			v.before, v.wasMaximized = mygo.Rectangle{}, false
			return false
		}
		if v.before.Width != 0 {
			before, wasMaximized := v.before, v.wasMaximized
			v.before, v.wasMaximized = mygo.Rectangle{}, false
			win.SetContentBounds(before)
			if wasMaximized {
				win.Maximize()
			}
			return true
		}
		// A manually narrowed or restored portrait may not have a recorded
		// pre-portrait rectangle. Explicit selection of another visualizer
		// must still leave compact mode, rather than automatically re-enter it.
		if requested {
			b := win.ContentBounds()
			if b.Width > 0 && b.Width < mainWindowMinWidth {
				win.SetContentSize(1180, max(780, b.Height))
				return true
			}
		}
		return false
	}
	if !v.pending {
		return false
	}
	if win.IsFullScreen() {
		win.SetFullScreen(false)
		return true
	}
	if win.IsMaximized() {
		v.wasMaximized = true
		win.Unmaximize()
	}
	b := win.ContentBounds()
	if b.Width <= 0 || b.Height <= 0 {
		return false
	}
	v.pending = false
	if v.before.Width == 0 {
		v.before = b
		v.before.Width = max(mainWindowMinWidth, b.Width)
		v.before.Height = max(mainWindowMinHeight, b.Height)
	}
	win.SetContentSize(392, min(780, max(mainWindowMinHeight, b.Height)))
	return true
}

// Only the main Now Playing lyrics view can make the window phone-width.
func (v *verticalPlayerSize) syncPin(win interface{ SetAlwaysOnTop(bool) }, enabled bool) {
	if v.pinned != enabled {
		v.pinned = enabled
		win.SetAlwaysOnTop(enabled)
	}
}

func (a *app) syncPortraitMinimum(open bool) {
	if a.win == nil {
		return
	}
	allow := open && a.portraitAvailable()
	w, _ := a.win.ContentSize()
	portrait := allow && !a.verticalPlayer.restoreRequested && !a.carbonFocusActive(a.playbackPlayer().Current()) && (portraitForWidth(float32(w), a.portraitCompact) || a.settings.LyricsVisualizer == artworkGlowMode)
	a.verticalPlayer.syncPin(a.win, portrait && a.settings.PortraitTop)
	if !portrait {
		a.win.SetCaptionReveal(false, false)
		a.verticalPlayer.toolsOpen = false
	}
	minChanged := allow != a.portraitMinimum
	if minChanged {
		a.portraitMinimum = allow
		width := mainWindowMinWidth
		if allow {
			width = portraitMinWidth
		}
		a.win.SetMinimumSize(width, mainWindowMinHeight)
	}
	selected := allow && a.settings.LyricsVisualizer == artworkGlowMode
	if a.verticalPlayer.sync(a.win, selected) {
		if !selected {
			a.fitMainWindow(true)
		}
		return
	}
	if !allow && minChanged && !a.win.IsFullScreen() {
		if w, h := a.win.ContentSize(); w > 0 && w < mainWindowMinWidth {
			a.win.SetContentSize(mainWindowMinWidth, max(mainWindowMinHeight, h))
			a.fitMainWindow(true)
		}
	}
}

func (a *app) portraitActive(w float32) bool {
	if a.verticalPlayer.restoreRequested && a.settings.LyricsVisualizer != artworkGlowMode {
		a.portraitCompact = false
		return false
	}
	compact := a.portraitAvailable() && portraitForWidth(w, a.portraitCompact)
	a.portraitCompact = compact
	return a.portraitAvailable() && (compact || a.settings.LyricsVisualizer == artworkGlowMode)
}

// One soft superellipse, not particles or an animated backdrop blur. The
// continuous curvature and moving highlight leave the type in sharp focus.
const portraitGlowSource = `package main
var Phase float
var Ink vec4
var Halo vec4
func Fragment(dst vec4, pos vec2) vec4 {
	uv := pos / rectSize()
	t := Phase
	angle := 0.26 + 0.31*sin(t*0.8)
	p := (uv - vec2(0.49 + 0.19*sin(t*0.69), 0.46 + 0.21*cos(t*0.52))) / vec2(0.38, 0.45)
	q := abs(vec2(p.x*cos(angle)-p.y*sin(angle), p.x*sin(angle)+p.y*cos(angle)))
	q *= q
	d := sqrt(sqrt(q.x*q.x + q.y*q.y))
	body := 1.0 - smoothstep(0.27, 1.24, d)
	rim := (1.0 - smoothstep(0.0, 0.46, abs(d-0.8))) * (0.28 + 0.72*(1.0-uv.y))
	edge := smoothstep(0.0, 0.17, uv.x) * (1.0-smoothstep(0.84, 1.0, uv.x)) * smoothstep(0.0, 0.18, uv.y) * (1.0-smoothstep(0.83, 1.0, uv.y))
	a := (body*0.50 + rim*0.19)*edge
	return vec4(mix(Ink.rgb, Halo.rgb, 0.38 + 0.46*rim)*a, a)
}
`

var portraitMove = ui.Animation{Spring: ui.SpringOptions{Duration: 380 * time.Millisecond, Bounce: 0.04}}

type portraitGlowCache struct {
	canvas              *ui.Canvas
	c1, c2              ui.Color
	phase, paintedPhase float32
	last                time.Time
	paintedGPU          bool
}

// A low-resolution, separately paced field of color. No full-size blur or
// shader is needed: the cached 1/8-scale gradient is upsampled behind lyrics.
func (g *portraitGlowCache) draw(p *ui.Painter, r ui.Rect, c1, c2 ui.Color, move, reduced, gpu bool) {
	now := p.Now()
	animating := gpu && move && !reduced
	w, h := max(1, int(r.W)/8), max(1, int(r.H)/8)
	if g.canvas != nil {
		if cw, ch := g.canvas.Size(); cw != w || ch != h {
			g.canvas = nil
		}
	}
	changed := g.canvas == nil || g.c1 != c1 || g.c2 != c2 || g.paintedGPU != gpu
	step := reduced && g.phase != 0 || animating && (g.last.IsZero() || now.Sub(g.last) >= time.Second/portraitGlowFPS-300*time.Microsecond)
	if changed || step {
		if reduced || !gpu {
			g.phase = 0
		} else if animating && !g.last.IsZero() {
			g.phase += float32(min(.1, max(0, now.Sub(g.last).Seconds()))) * .38
		}
		g.last = now
		g.c1, g.c2, g.paintedGPU, g.paintedPhase = c1, c2, gpu, g.phase
		if g.canvas == nil {
			g.canvas = ui.NewCanvas(w, h)
		}
		x := float32(math.Sin(float64(g.phase)))
		y := float32(math.Cos(float64(g.phase * .79)))
		g.canvas.Draw(p, func(cp *ui.Painter) {
			box := ui.Rect{W: float32(w), H: float32(h)}
			cp.FillRadialGradient(box, ui.RadialGradient{Center: ui.Point{X: .14 + x*.14, Y: .37 + y*.09}, Radius: max(float32(w)*.91, float32(h)*.47), Stops: []ui.GradientStop{{Color: c2, At: 0}, {Color: c2.Alpha(.66), At: .43}, {Color: c2.Alpha(0), At: 1}}, Oklab: true}, 0)
			cp.FillRadialGradient(box, ui.RadialGradient{Center: ui.Point{X: .89 - x*.18, Y: .72 - y*.13}, Radius: max(float32(w)*.88, float32(h)*.37), Stops: []ui.GradientStop{{Color: c1, At: 0}, {Color: c1.Alpha(.58), At: .43}, {Color: c1.Alpha(0), At: 1}}, Oklab: true}, 0)
		})
	}
	p.Image(g.canvas.Bitmap(), r, ui.FillBox)
	if animating {
		p.AnimationFrameRate(portraitGlowFPS)
	}
}

const portraitArtFade = 220 * time.Millisecond
const portraitReaderInset float32 = 28

type portraitArtState struct {
	shown, previous *artwork
	source          string
	key             washTrackKey
	gen             int
	fadeAt          time.Time
}

func (s *portraitArtState) present(c *ui.Context, tr *spotify.Track, source string, next *artwork, gen int) *artwork {
	key := washKey(tr)
	if s.gen != gen || s.key.local != key.local {
		*s = portraitArtState{gen: gen}
	}
	if s.key == key && source != s.source && (washCustomSource(source) || washCustomSource(s.source)) {
		*s = portraitArtState{gen: gen}
	}
	if bitmap(next) == nil || next.failed {
		if source == "" {
			*s = portraitArtState{gen: gen}
		}
		return s.shown
	}
	if s.source == source {
		s.shown, s.key = next, key
		return next
	}
	if s.shown != nil && !c.Preferences().ReduceMotion && !c.WindowHidden() {
		s.previous = s.shown
		s.fadeAt = c.Now()
	} else {
		s.previous = nil
	}
	s.shown, s.source, s.key = next, source, key
	return next
}
func (s *portraitArtState) paint(p *ui.Painter, r ui.Rect) {
	draw := func(a *artwork, alpha float32) {
		b := bitmap(a)
		if b == nil || alpha <= 0 {
			return
		}
		bw, bh := b.Size()
		if bw <= 0 || bh <= 0 {
			return
		}
		scale := min(r.W/float32(bw), r.H/float32(bh))
		w, h := float32(bw)*scale, float32(bh)*scale
		p.ImageRegion(b, ui.Rect{}, ui.Rect{X: r.X + (r.W-w)/2, Y: r.Y, W: w, H: h}, ui.ImageOptions{Tint: white.Alpha(alpha)})
	}
	if s.previous == nil {
		draw(s.shown, 1)
		return
	}
	elapsed := p.Now().Sub(s.fadeAt)
	if elapsed >= portraitArtFade {
		s.previous = nil
		draw(s.shown, 1)
		return
	}
	_, in := washBlend(clamp01(float32(elapsed) / float32(portraitArtFade)))
	draw(s.previous, 1)
	draw(s.shown, in)
	p.AnimationFrameRate(60)
}

// Allocate the upper half to artwork even when the window is unusually tall.
// The artwork fills the width and extends under the start of the lyrics;
// its feathered tail joins the same atmosphere rather than a separate card.
func artworkGlowGeometry(side, height float32) (hero, lyricTop float32) {
	hero = min(side, height*.56)
	// Keep artwork and transport together; tall windows gain more lyrics, not dead air.
	lyricTop = min(hero+82, max(hero+54, height-154))
	return
}

func portraitLyricAlpha(i, cur int) float32 {
	if i == cur {
		return 1
	}
	if i < cur {
		return max(.30, .44-.06*float32(cur-i-1))
	}
	return max(.55, .65-.025*float32(max(0, i-cur-1)))
}

// The portrait reader fills a tall canvas with all of the cover's extracted
// hues, rather than flattening the lower panel to one tint. Keep every color
// dark enough for the subdued lyric rows on the same continuous surface.
func portraitArtworkColors(pal coverPalette) (bed, middle, base, glow, halo ui.Color) {
	dark := ui.Hex("#090909")
	_, primary := fogColors(pal.c1, pal)
	_, secondary := fogColors(pal.c2, pal)
	_, tertiary := fogColors(pal.c3, pal)
	shade := func(c ui.Color, mix float32) ui.Color {
		return paletteInk(c.Mix(dark, mix), dark, 9, white)
	}
	bed = shade(primary.Mix(white, float32(pal.lightness)*.48), .12)
	middle = shade(tertiary.Mix(pal.c3, .55), .46)
	base = shade(secondary, .92)
	glow = portraitVividField(pal.c1, pal, .85)
	halo = portraitVividField(pal.c2, pal, .47)
	return
}

// Use a cover's real hue, but separate its highlights from its shadows instead
// of flattening every field into the same dark muddy average. Neutral covers
// stay neutral because the existing extractor marks their chroma as absent.
func portraitVividField(raw ui.Color, pal coverPalette, saturation float64) ui.Color {
	h, s, v := hsv(float64(raw.R)/255, float64(raw.G)/255, float64(raw.B)/255)
	rich := max(s, min(1, saturation))*pal.vivid + s*(1-pal.vivid)
	if pal.vivid < .08 {
		rich = min(rich, .04)
	}
	value := max(v, .74) * (.72 + .28*pal.lightness)
	return paletteInk(hsvColor(h, rich, value), ui.Hex("#090909"), 6.8, white)
}

// An optional visualizer at any size; automatic below the portrait breakpoint.
// Hover controls float over the art rather than reflowing the synced lyrics.
func (a *app) nowPlayingPortrait(c *ui.Context, tr *spotify.Track, art *artwork, tint ui.Color, w, h float32) {
	prefs := c.Preferences()
	visible := !c.WindowHidden()
	contrast := prefs.HighContrast
	landscape := artworkGlowLandscape(w, h)
	if a.verticalPlayer.landscape != landscape {
		a.verticalPlayer.landscape = landscape
		a.lyricAt = -2
		a.lyricRows = lyricRows{}
		a.lyricScroll = ui.ScrollState{}
		a.lyricGlide = lyricGlide{}
	}
	if landscape {
		a.nowPlayingGlowLandscape(c, tr, art, tint, w, h)
		return
	}
	hero, lyricTop := artworkGlowGeometry(w, h)
	side := min(w, min(640, hero+2*portraitReaderInset))
	wide := w-side > 28
	if !wide {
		side = w
	}
	controlsInset := portraitReaderInset
	pal := tintPalette(tint)
	if art != nil && art.pal != nil {
		pal = *art.pal
	}
	dark := ui.Hex("#090909")
	bed, middle, base, glow, halo := portraitArtworkColors(pal)
	if contrast {
		base, middle, bed = ui.Hex("#08090b"), ui.Hex("#08090b"), ui.Hex("#08090b")
	}
	if custom, enabled := a.customLyricsBed(contrast); enabled {
		base, middle, bed = custom, custom, custom
		glow, halo = custom, custom
	}
	outer := ui.Row(c.Key("portrait-align")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Justify(ui.Center).AlignItems(ui.Stretch).Background(base.Mix(dark, .35))
	outer.Children(func() {
		if wide {
			a.portraitTitleBar(c, bed, true)
		}
		a.portraitFullscreenSurface(ui.Box(c.Key("portrait-fullscreen-background")).Absolute().Top(0).Left(0).Right(0).Bottom(0), false)
		column := ui.Column(c.Key("artwork-glow-view")).Width(side).FillHeight().Shrink(1).MinWidth(0).Clip()
		if !prefs.ReduceMotion && !contrast {
			// Only changes in cover color initiate this short transition.
			// With a steady cover the original retained glow paints unchanged.
			colorMotion := ui.Animation{Duration: 230 * time.Millisecond, Oklab: true, PacedFPS: 30}
			bed = column.AnimateColor("portrait-bed", bed, colorMotion)
			middle = column.AnimateColor("portrait-middle", middle, colorMotion)
			base = column.AnimateColor("portrait-base", base, colorMotion)
			glow = column.AnimateColor("portrait-glow", glow, colorMotion)
			halo = column.AnimateColor("portrait-halo", halo, colorMotion)
		}
		gradientTarget := column
		if wide {
			gradientTarget = outer
		}
		gradientTarget.LinearGradient(ui.LinearGradient{Angle: 168, Oklab: true, Stops: []ui.GradientStop{
			{Color: bed, At: 0}, {Color: bed, At: .20}, {Color: middle, At: .55},
			{Color: base, At: 1},
		}})

		if wide {
			column.ZIndex(1)
			if !contrast {
				// A 48px cover-derived blur fills the window, not a separately colored panel.
				// Neutral covers retain their neutral atmosphere. No full-size blur per frame.
				if art != nil && art.backdrop != nil {
					ui.Image(c.Key("portrait-wide-backdrop"), art.backdrop).Absolute().Top(0).Left(0).Right(0).Height(hero + 108).Fit(ui.Cover).PassThrough().MaskLinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{{Color: white.Alpha(.92), At: 0}, {Color: white.Alpha(.84), At: .48}, {Color: white.Alpha(.29), At: .74}, {Color: white.Alpha(.04), At: .94}, {Color: ui.Transparent, At: 1}}})
				}
				ui.Box(c.Key("portrait-wide-fields")).Absolute().Top(lyricTop * .48).Left(0).Right(0).Bottom(0).PassThrough().MaskLinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{{Color: ui.Transparent, At: 0}, {Color: white, At: .23}, {Color: white, At: 1}}}).Draw(func(p *ui.Painter, r ui.Rect) {
					a.portraitGlow.draw(p, r, glow, halo, visible && a.playbackPlayer().Playing(), prefs.ReduceMotion, p.Accelerated())
				})
			}
		}
		if !prefs.ReduceMotion {
			column.Transition(ui.ElementTransition{Duration: 320 * time.Millisecond, Enter: &ui.Motion{Y: 10}})
		}
		column.Children(func() {
			// Match reading and keyboard order. The toolbar still paints and
			// receives hits above the album art and its window-drag surface.
			if !wide {
				a.portraitTitleBar(c, bed, true)
			}
			if !contrast && !wide {
				ui.Box(c.Key("portrait-color-fields")).Absolute().Left(0).Right(0).Top(lyricTop * .56).Bottom(0).PassThrough().Draw(func(p *ui.Painter, r ui.Rect) {
					a.portraitGlow.draw(p, r, glow, halo, visible && a.playbackPlayer().Playing(), prefs.ReduceMotion, p.Accelerated())
				})
			}
			if bitmap(art) != nil {
				drawPhoto := func(photo ui.Element) {
					photo.MaskLinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{{Color: white, At: 0}, {Color: white, At: .76}, {Color: white.Alpha(.95), At: .80}, {Color: white.Alpha(.65), At: .86}, {Color: white.Alpha(.25), At: .92}, {Color: white.Alpha(.05), At: .97}, {Color: ui.Transparent, At: 1}}}).Draw(func(p *ui.Painter, r ui.Rect) {
						if a.verticalPlayer.art.shown == nil {
							temp := portraitArtState{shown: art}
							temp.paint(p, r)
						} else {
							a.verticalPlayer.art.paint(p, r)
						}
					})
					photo.Bind(&a.npHeroCover)
				}
				if wide {
					// Feather only the outer six percent of the uncropped square; the center
					// and lower cover details retain the original narrow artwork treatment.
					ui.Box(c.Key("portrait-wide-art-edges")).Absolute().Top(0).Left((side - hero) / 2).Width(hero).Height(hero).PassThrough().MaskLinearGradient(ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{{Color: ui.Transparent, At: 0}, {Color: white.Alpha(.55), At: .018}, {Color: white, At: .065}, {Color: white, At: .935}, {Color: white.Alpha(.55), At: .982}, {Color: ui.Transparent, At: 1}}}).Children(func() { drawPhoto(ui.Box(c.Key("album-art")).Fill().PassThrough()) })
				} else {
					drawPhoto(ui.Box(c.Key("album-art")).Absolute().Top(0).Left(0).Right(0).Height(hero).PassThrough())
				}
			}
			// A completed empty lookup has a useful alternative in this
			// narrow player: show its actual play order below the art. This
			// is presentation-only; never change the selected pane or queue
			// because a lyric lookup finished or a new track is loading.
			queueFallback := a.npLyricsMissing && (a.npPane == paneLyrics || a.npPane == paneMaterialCover)
			chrome := ui.Column(c.Key("portrait-lyric-scroll")).Absolute().Top(lyricTop).Left(0).Right(0).Bottom(0)
			if !contrast && !queueFallback {
				chrome.MaskLinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
					{Color: ui.Transparent, At: 0}, {Color: white, At: .035},
					{Color: white, At: .92}, {Color: ui.Transparent, At: 1},
				}})
			}
			chrome.Children(func() {
				if queueFallback {
					ui.Column(c.Key("portrait-queue-body")).Grow(1).MinHeight(0).Padding(7, 4, 0, 4).Gap(3).Children(func() {
						ui.Text(c, l10n.T("Queue")).FontSize(15).FontWeight(700).TextColor(white.Alpha(.92)).PaddingX(7).Role(ui.RoleHeading).Level(2)
						a.queuePaneMode(c, true)
					})
				} else {
					a.queueAt = -1
					a.lyricsPane(c, tr, max(180, h-lyricTop))
				}
			})

			top := ui.Box(c.Key("portrait-art-interaction")).Absolute().Top(0).Left(0).Right(0).
				Height(lyricTop)
			a.portraitFullscreenSurface(top, true)
			over := top.Hovered()
			top.Children(func() {
				p := ui.Column(c.Key("portrait-hover-controls")).Absolute().Left(0).Right(0).Bottom(0).
					Padding(9, controlsInset, 5, controlsInset).Gap(1)
				p.Children(func() { a.portraitTransport(c, tr, tint, glow, side) })
				extra := ui.Column(c.Key("portrait-playback-hover")).Absolute().Left(controlsInset).Right(controlsInset).Bottom(76).Gap(0).Padding(0)
				show := over || contrast || extra.FocusVisibleWithin() || p.FocusVisibleWithin() || prefs.Pointer == ui.PointerCoarse || a.visualizerOpen || a.npSongMenuOpen
				if !show {
					extra.PassThrough()
				}
				extra.AnimatePose(ui.Pose{Y: portraitVisibilityOffset(show), Fade: portraitVisibilityFade(show)}, portraitMove).Children(func() { a.portraitPlayback(c, glow, side) })
			})
		})
	})
}

func portraitVisibilityOffset(show bool) float32 {
	if show {
		return 0
	}
	return 7
}

func portraitVisibilityFade(show bool) float32 {
	if show {
		return 0
	}
	return 1
}

func (a *app) portraitTitleBar(c *ui.Context, tint ui.Color, fullWidth bool) {
	s, e := float32(0), float32(0)
	if fullWidth {
		s, e = c.TitleBar().Left, c.TitleBar().Right
	}
	if c.Direction() == ui.RightToLeft {
		s, e = e, s
	}
	bar := ui.Row(c.Key("portrait-toolbar")).Absolute().Top(0).Start(max(10, s+6)).End(max(10, e+6)).
		Height(max(42, topBar(c))).AlignItems(ui.Center).Gap(6).PassThrough().ZIndex(1)
	bar.Children(func() {
		group := ui.Row(c.Key("portrait-buttons")).AlignItems(ui.Center).Gap(3)
		show := bar.Hovered() || group.Hovered() || group.FocusVisibleWithin() || c.Preferences().HighContrast || c.Preferences().Pointer == ui.PointerCoarse || a.visualizerOpen || a.verticalPlayer.toolsOpen
		// A bare hover strip, no permanent glass capsule or shadow.
		if a.win != nil {
			a.win.SetCaptionReveal(true, show)
		}
		group.AnimatePose(ui.Pose{Fade: portraitVisibilityFade(show)}, portraitMove)
		group.Children(func() {
			back, _ := navChevrons(c)
			if portraitHeaderBacking(iconButton(c.Key("portrait-back"), back, 17, white, l10n.T("Close Now Playing"))).Clicked() {
				a.nowPlaying = false
			}
			if portraitHeaderBacking(toggleIconButton(c.Key("portrait-pin"), portraitPinIcon, 17, white, l10n.T("Always on top"), a.settings.PortraitTop)).Clicked() {
				a.settings.PortraitTop = !a.settings.PortraitTop
				if a.win != nil {
					a.verticalPlayer.syncPin(a.win, a.settings.PortraitTop)
				}
				a.changed()
			}
			secondary := ui.Row(c.Key("portrait-secondary")).AlignItems(ui.Center).Gap(3)
			show := group.Hovered() || group.FocusVisibleWithin() || c.Preferences().HighContrast || c.Preferences().Pointer == ui.PointerCoarse || a.visualizerOpen || a.verticalPlayer.toolsOpen
			secondary.AnimatePose(ui.Pose{Fade: portraitVisibilityFade(show)}, portraitMove).Children(func() {
				portraitHeaderBacking(ui.Box(c.Key("portrait-visualizer-backing"))).Children(func() { a.visualizerSelector(c) })
				if portraitHeaderBacking(toggleIconButton(c.Key("portrait-tools"), iconMore, 17, white, l10n.T("More"), a.verticalPlayer.toolsOpen)).Clicked() {
					a.verticalPlayer.toolsOpen = !a.verticalPlayer.toolsOpen
				}
			})
		})
	})
	if a.verticalPlayer.toolsOpen {
		ui.Row(c.Key("portrait-extra-controls")).Absolute().Top(max(42, topBar(c))).Start(10).ZIndex(2).Radius(14).Background(tint.Mix(ui.Hex("#090909"), .35).Alpha(.96)).Border(.6, white.Alpha(.22)).Padding(4).Gap(3).AlignItems(ui.Center).Children(func() {
			a.localAdaptiveStatusView(c.Key("adaptive-status"), white.Alpha(.76), a.pal.accent, false)
			a.localKaraokeControl(c.Key("karaoke"), "np", white)
			a.lyricQuoteButton(c)
			a.sleepTimerButton(c)
		})
	}
}

// In hover chrome white icons remain readable against a near-white image.
// This small per-target scrim fades with the controls, never a permanent pill.
func portraitHeaderBacking(el ui.Element) ui.Element {
	return el.Background(ui.Hex("#101014").Alpha(.68)).Radius(8)
}

func artworkGlowLandscape(w, h float32) bool { return w >= 1120 && w >= h*1.35 }

// Blank areas receive the double click, whereas actual buttons, scrubber and
// lyric lines retain their own hit targets. Native fullscreen restoration
// uses the existing lyrics fullscreen state rather than resizing manually.
func (a *app) portraitFullscreenSurface(e ui.Element, drag bool) {
	if a.lyricsFull || a.win != nil && a.win.IsFullScreen() {
		if e.DoubleClicked() {
			a.toggleLyricsFullScreen()
		}
	} else if drag {
		e.DragWindow()
	} else {
		e.PassThrough()
	}
}

func (a *app) nowPlayingGlowLandscape(c *ui.Context, tr *spotify.Track, art *artwork, tint ui.Color, w, h float32) {
	prefs := c.Preferences()
	pal := tintPalette(tint)
	if art != nil && art.pal != nil {
		pal = *art.pal
	}
	bed, middle, base, glow, halo := portraitArtworkColors(pal)
	contrast := prefs.HighContrast
	custom, customBackground := a.customLyricsBed(contrast)
	if contrast {
		bed, middle, base = ui.Hex("#08090b"), ui.Hex("#08090b"), ui.Hex("#08090b")
	}
	if customBackground {
		bed, middle, base, glow, halo = custom, custom, custom, custom, custom
	}
	root := ui.Box(c.Key("portrait-landscape")).Absolute().Top(0).Left(0).Right(0).Bottom(0)
	if !contrast && !prefs.ReduceMotion {
		motion := ui.Animation{Duration: 230 * time.Millisecond, Oklab: true, PacedFPS: 30}
		bed = root.AnimateColor("bed", bed, motion)
		middle = root.AnimateColor("middle", middle, motion)
		base = root.AnimateColor("base", base, motion)
		glow = root.AnimateColor("glow", glow, motion)
		halo = root.AnimateColor("halo", halo, motion)
	}
	root.LinearGradient(ui.LinearGradient{Angle: 155, Oklab: true, Stops: []ui.GradientStop{{Color: bed, At: 0}, {Color: middle, At: .44}, {Color: base, At: 1}}}).Children(func() {
		a.portraitTitleBar(c, bed, true)
		a.portraitFullscreenSurface(ui.Box(c.Key("portrait-landscape-background")).Absolute().Top(0).Left(0).Right(0).Bottom(0), true)
		if !contrast {
			if !customBackground && art != nil && art.backdrop != nil {
				ui.Image(c.Key("portrait-landscape-blurred-art"), art.backdrop).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover).PassThrough().MaskLinearGradient(ui.LinearGradient{Angle: 145, Stops: []ui.GradientStop{{Color: white.Alpha(.22), At: 0}, {Color: white.Alpha(.11), At: .42}, {Color: ui.Transparent, At: 1}}})
			}
			ui.Box(c.Key("portrait-landscape-color-fields")).Absolute().Top(h * .13).Left(0).Right(0).Bottom(0).PassThrough().MaskLinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{{Color: ui.Transparent, At: 0}, {Color: white.Alpha(.20), At: .06}, {Color: white.Alpha(.70), At: .12}, {Color: white, At: .19}, {Color: white, At: 1}}}).Draw(func(p *ui.Painter, r ui.Rect) {
				a.portraitGlow.draw(p, r, glow, halo, !c.WindowHidden() && a.playbackPlayer().Playing(), prefs.ReduceMotion, p.Accelerated())
			})
		}
		leftZone := w * .48
		hero := min(w*.39, h*.70)
		artY := max(60, (h-hero-154)/2)
		artX := (leftZone - hero) / 2
		if bitmap(art) != nil {
			photo := ui.Box(c.Key("album-art")).Absolute().Top(artY).Start(artX).Width(hero).Height(hero).Radius(14).Clip().PassThrough().MaskLinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{{Color: white, At: 0}, {Color: white, At: .90}, {Color: white.Alpha(.85), At: .95}, {Color: ui.Transparent, At: 1}}}).Draw(func(p *ui.Painter, r ui.Rect) {
				if a.verticalPlayer.art.shown == nil {
					temp := portraitArtState{shown: art}
					temp.paint(p, r)
				} else {
					a.verticalPlayer.art.paint(p, r)
				}
			})
			photo.Bind(&a.npHeroCover)
		}
		ui.Column(c.Key("portrait-landscape-transport")).Absolute().Top(artY + hero + 6).Start(artX).Width(hero).Gap(8).Children(func() { a.portraitTransport(c, tr, tint, glow, hero); a.portraitPlayback(c, glow, hero) })
		rightStart := leftZone + 20
		rightTop := max(60, h*.085)
		reader := ui.Column(c.Key("portrait-landscape-reader")).Absolute().Top(rightTop).Start(rightStart).End(max(40, w*.045)).Bottom(rightTop * .65)
		if !contrast {
			reader.MaskLinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{{Color: ui.Transparent, At: 0}, {Color: white, At: .04}, {Color: white, At: .94}, {Color: ui.Transparent, At: 1}}})
		}
		reader.Children(func() {
			if a.npLyricsMissing {
				ui.Text(c, l10n.T("Queue")).FontSize(22).FontWeight(700).TextColor(white).PaddingX(28)
				a.queuePaneMode(c, true)
			} else {
				a.queueAt = -1
				a.lyricsPane(c, tr, h-rightTop*1.65)
			}
		})
	})
}

var portraitPinIcon = strokeIcon(`<path d="M8 3h8l-1 6 3 3v2H6v-2l3-3-1-6zM12 14v7"/>`)

func (a *app) portraitTransport(c *ui.Context, tr *spotify.Track, tint, accent ui.Color, width float32) {
	pl := a.playbackPlayer()
	titleSize, artistSize := float32(15), float32(11)
	if a.verticalPlayer.landscape {
		titleSize, artistSize = 23, 14
	}
	ui.Row(c).AlignItems(ui.Center).Gap(4).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Shrink(1).Gap(2).Children(func() {
			ui.Text(c, tr.Name).Direction(lyricDirection(tr.Name)).FillWidth().FontSize(titleSize).
				FontWeight(750).TextAlign(ui.Start).SingleLine()
			a.artistLinks(c.Key("portrait-artist"), tr.Artists, artistSize, white.Alpha(.70), white)
		})
		a.likeButton(c.Key("portrait-like"), tr, 15, white.Alpha(.82))
		a.nowPlayingSongMenu(c.Key("portrait-more"), tr, 15, white.Alpha(.82), tint)
	})
	progress := accent.Mix(white, .60)
	ui.Row(c).Direction(ui.LeftToRight).FillWidth().Children(func() {
		a.scrubber(c.Key("portrait-scrub"), &a.npScrub, white.Alpha(.20), progress, 14, progress).Grow(1)
	})
	ui.Row(c).Direction(ui.LeftToRight).Children(func() {
		ui.Text(c, clock(pl.Position())).FontSize(10).FontFeatures("tnum").TextColor(white.Alpha(.63))
		ui.Spacer(c)
		ui.Text(c, "-"+clock(max(0, pl.Duration()-pl.Position()))).FontSize(10).FontFeatures("tnum").TextColor(white.Alpha(.63))
	})
}

func (a *app) portraitPlayback(c *ui.Context, accent ui.Color, width float32) {
	progress := accent.Mix(white, .60)
	size := float32(19)
	if a.verticalPlayer.landscape {
		size = 26
	}
	a.transport(c, white, white.Alpha(.67), progress, size)
	ui.Row(c.Key("vertical-volume-row")).FillWidth().Justify(ui.Center).AlignItems(ui.Center).Children(func() {
		a.volumeSlider(c.Key("vertical-volume"), white.Alpha(.79), white.Alpha(.21), min(142, max(84, width*.3)))
	})
}
