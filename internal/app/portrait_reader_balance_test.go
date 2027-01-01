package app

import (
	"image"
	"image/color"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"vinyl/internal/l10n"
	"vinyl/internal/lyrics"
	"vinyl/internal/spotify"
)

func TestPortraitReaderBalance(t *testing.T) {
	for _, size := range [][2]float32{{330, 1030}, {350, 1030}, {392, 780}, {350, 580}, {675, 720}} {
		w, h := size[0], size[1]
		hero, top := artworkGlowGeometry(w, h)
		if hero != min(w, h*.56) || top-hero < 54 || top-hero > 82 {
			t.Errorf("%gx%g: cover=%g, lyrics start=%g", w, h, hero, top)
		}
	}
	if portraitLyricAlpha(3, 3) != 1 || portraitLyricAlpha(4, 3) < .55 || portraitLyricAlpha(12, 3) < .48 || portraitLyricAlpha(2, 3) >= portraitLyricAlpha(4, 3) {
		t.Fatal("portrait reader lost its active/upcoming/past lyric contrast hierarchy")
	}
}

func TestPortraitExtractedGradient(t *testing.T) {
	pal := coverPalette{c1: ui.Hex("#e34077"), c2: ui.Hex("#478eea"), c3: ui.Hex("#21d1be"), vivid: 1, lightness: .8}
	bed, middle, base, glow, halo := portraitArtworkColors(pal)
	if bed == middle || bed == base || middle == base || glow == halo {
		t.Fatal("multi-color cover flattened into one shade")
	}
	for _, col := range []ui.Color{bed, middle, base, glow, halo} {
		if contrast := paletteContrast(col, white); contrast < 6.75 {
			t.Errorf("gradient stop no longer supports strong ink contrast: %.2f", contrast)
		}
		if contrast := paletteContrast(col, white.Alpha(.55).Over(col)); contrast < 3 {
			t.Errorf("gradient masks upcoming bold lyrics: %.2f", contrast)
		}
	}
	gray := tintPalette(ui.Hex("#626262"))
	bed, middle, base, glow, halo = portraitArtworkColors(gray)
	for _, col := range []ui.Color{bed, middle, base, glow, halo} {
		if max(col.R, col.G, col.B)-min(col.R, col.G, col.B) > 10 {
			t.Errorf("neutral cover picked up unintended colorful tint: %v", col)
		}
	}
}

// Exercise the real Now Playing entry at the manually stretched window size,
// with a synthetic cover, lyrics, and both interface directions.
func TestTallPortraitReaderRoute(t *testing.T) {
	const w, h = 350, 1030
	for _, lang := range []string{"en", "ar"} {
		t.Run(lang, func(t *testing.T) {
			testLanguage(t, lang)
			a := portraitTestApp(lang == "ar")
			a.settings.Language = lang
			a.settings.LyricsVisualizer = artworkGlowMode
			a.settings.LyricsStyle = "classic"
			a.settings.LyricsTextSize = ""
			a.npPane = paneLyrics
			v := ui.NewTesterWith(a.view, w, h, ui.TesterOptions{Dark: true, Preferences: ui.Preferences{ReduceMotion: true}, Now: time.Unix(700, 0)})
			if lang == "ar" {
				v.SetDirection(ui.RightToLeft)
				v.SetTitleBar(ui.TitleBar{Left: 130})
			} else {
				v.SetTitleBar(ui.TitleBar{Right: 130})
			}
			v.Move(w/2, 180)
			v.Frame()
			v.Advance(time.Second)
			v.Frame()
			if !a.portraitShowing {
				t.Fatal("vertical artwork route not active")
			}
			lines, _ := a.pl.Lyrics()
			active, ok := v.Find(lines[1].Text)
			_, top := artworkGlowGeometry(w, h)
			if !ok || active.Y < top || active.Y > h*.65 || active.H < 25 || active.Y+active.H > h {
				t.Fatalf("active lyric outside balanced, readable reader: %+v, begins %.1f", active, top)
			}
			for _, name := range []string{"Previous", "Next", "Volume", "Playback position"} {
				b, ok := v.Find(l10n.T(name))
				if !ok || b.Y < 175 || b.Y+b.H > top+1 || b.X < 0 || b.X+b.W > w+1 {
					t.Fatalf("%q not inside the artwork overlay: %+v", name, b)
				}
			}
			saveTestFrame(t, v, "tall-vertical-hover-"+lang+".png")
			v.Move(w/2, 900)
			v.Advance(time.Second)
			v.Frame()
			after, ok := v.Find(lines[1].Text)
			if !ok || after != active {
				t.Fatalf("hover hid controls but reflowed the reader: before=%+v after=%+v", active, after)
			}
			saveTestFrame(t, v, "tall-vertical-reader-"+lang+".png")
		})
	}
}

func TestPortraitPinLifecycle(t *testing.T) {
	var state verticalPlayerSize
	win := &portraitPinProbe{}
	state.syncPin(win, true)
	state.syncPin(win, true)
	state.syncPin(win, false)
	if win.on || win.calls != 2 {
		t.Fatalf("pin did not restore native window stacking: %+v", win)
	}
}

type portraitPinProbe struct {
	on    bool
	calls int
}

func (w *portraitPinProbe) SetAlwaysOnTop(v bool) { w.on = v; w.calls++ }

func TestPortraitPinkColorFields(t *testing.T) {
	pal := tintPalette(ui.Hex("#b83a69"))
	pal.lightness = .79
	bed, middle, base, glow, halo := portraitArtworkColors(pal)
	if paletteContrast(base, halo) < 1.8 || bed == middle || glow == halo {
		t.Fatalf("single-hue cover lacks light/dark fields: %v %v %v %v %v", bed, middle, base, glow, halo)
	}
	for _, color := range []ui.Color{bed, middle, base, glow, halo} {
		if paletteContrast(white, color) < 6.75 {
			t.Fatalf("pink field harms readability: %v", color)
		}
	}
}

func TestCompactWarmPortraitComposition(t *testing.T) {
	const w, h = 336, 740
	for _, lang := range []string{"en", "ar"} {
		t.Run(lang, func(t *testing.T) {
			testLanguage(t, lang)
			a := portraitTestApp(lang == "ar")
			a.settings.Language = lang
			a.settings.LyricsVisualizer = artworkGlowMode
			a.settings.LyricsStyle = "classic"
			a.settings.LyricsTextSize = ""
			a.npPane = paneLyrics
			img := image.NewRGBA(image.Rect(0, 0, 320, 320))
			for y := 0; y < 320; y++ {
				for x := 0; x < 320; x++ {
					v := float64(x+y) / 638
					col := color.RGBA{uint8(205 - 100*v), uint8(146 - 90*v), uint8(109 - 70*v), 255}
					if x > 100 && x < 220 && y > 45 && y < 210 {
						col = color.RGBA{46, 29, 25, 255}
					}
					img.SetRGBA(x, y, col)
				}
			}
			pal := paletteOf(img)
			art := &artwork{bmp: ui.NewBitmap(img), tint: pal.c1, pal: &pal}
			source := a.art.original.source
			a.art.original.cover = art
			a.art.art[regularCoverRequest(source, 640)+"#backdrop"] = art
			v := ui.NewTesterWith(a.view, w, h, ui.TesterOptions{Dark: true, Preferences: ui.Preferences{ReduceMotion: true}, Now: time.Unix(700, 0)})
			if lang == "ar" {
				v.SetDirection(ui.RightToLeft)
				v.SetTitleBar(ui.TitleBar{Left: 130})
			} else {
				v.SetTitleBar(ui.TitleBar{Right: 130})
			}
			v.Move(w/2, h-30)
			v.Frame()
			v.Advance(time.Second)
			v.Frame()
			title, ok := v.Find(a.pl.Current().Name)
			if !ok || title.Y < float32(w)-8 || title.Y > float32(w)+82 {
				t.Fatalf("idle title misplaced: %+v", title)
			}
			seek, ok := v.Find(l10n.T("Playback position"))
			if !ok || seek.W < w*.65 || seek.Y <= title.Y || seek.Y+seek.H > float32(w)+82 {
				t.Fatalf("idle seekbar misplaced: %+v", seek)
			}
			lines, _ := a.pl.Lyrics()
			current, ok := v.Find(lines[1].Text)
			if !ok || current.Y < seek.Y+seek.H || current.H < 24 {
				t.Fatalf("lyric reader misplaced: %+v", current)
			}
			saveTestFrame(t, v, "compact-warm-portrait-idle-"+lang+".png")
			v.Move(w/2, 120)
			v.Frame()
			v.Advance(time.Second)
			v.Frame()
			after, _ := v.Find(a.pl.Current().Name)
			if after != title {
				t.Fatalf("hover shifted title: %v → %v", title, after)
			}
			for _, label := range []string{"Previous", "Next", "Volume"} {
				b, ok := v.Find(l10n.T(label))
				if !ok || b.Y+b.H > title.Y || b.X < 0 || b.X+b.W > w+1 {
					t.Fatalf("hover target %s outside overlay: %+v", label, b)
				}
			}
			saveTestFrame(t, v, "compact-warm-portrait-hover-"+lang+".png")
		})
	}
}

func TestPortraitSourceFadeAndUncroppedGeometry(t *testing.T) {
	var state portraitArtState
	a, b := portraitTestApp(false), portraitTestApp(false)
	oldArt := a.art.original.cover
	newArt := b.art.original.cover
	current := &spotify.Track{ID: "synthetic-old"}
	source := "synthetic-old-art"
	next := oldArt
	view := ui.NewTesterWith(func(c *ui.Context) {
		state.present(c, current, source, next, 1)
		ui.Box(c).Fill().Draw(func(p *ui.Painter, r ui.Rect) { state.paint(p, r) })
	}, 260, 260, ui.TesterOptions{Dark: true, Now: time.Unix(700, 0)})
	if state.shown != oldArt {
		t.Fatal("first preview did not paint")
	}
	current = &spotify.Track{ID: "synthetic-next"}
	source = "synthetic-next-art"
	next = nil
	view.Frame()
	if state.shown != oldArt {
		t.Fatal("old cover not retained while new preview pending")
	}
	next = newArt
	view.Frame()
	if state.previous != oldArt || state.shown != newArt {
		t.Fatal("new source did not crossfade immediately")
	}
	started := state.fadeAt
	next = oldArt
	view.Frame()
	if state.fadeAt != started || state.shown != oldArt {
		t.Fatal("same-source rendition restarted fade")
	}
	view.Advance(300 * time.Millisecond)
	if state.previous != nil || view.FramePending() {
		t.Fatal("cover fade did not release previous bitmap and settle")
	}
	for _, w := range []float32{260, 300, 336, 350, 420} {
		hero, _ := artworkGlowGeometry(w, 740)
		if hero > w {
			t.Fatalf("cropped square at width %.0f", w)
		}
	}
}

func TestTallFocusedSmallPortraitAlignment(t *testing.T) {
	const w, h = 335, 1030
	for _, lang := range []string{"en", "ar"} {
		t.Run(lang, func(t *testing.T) {
			testLanguage(t, lang)
			a := portraitTestApp(lang == "ar")
			a.settings.Language = lang
			a.settings.LyricsVisualizer = artworkGlowMode
			a.settings.LyricsStyle = "focused"
			a.settings.LyricsTextSize = "small"
			a.npPane = paneLyrics
			lines, _ := a.pl.Lyrics()
			for i := range lines {
				lines[i].Translation = "Synthetic translation sample"
				lines[i].Words = lyrics.SpreadWords(lines[i].Text, lines[i].At, lines[i].At+3*time.Second)
			}
			a.pl.SetLyrics(lines)
			img := image.NewRGBA(image.Rect(0, 0, 320, 320))
			for y := 0; y < 320; y++ {
				for x := 0; x < 320; x++ {
					col := color.RGBA{236, 222, 199, 255}
					if x > 102 && x < 220 && y > 65 && y < 232 {
						col = color.RGBA{60, 28, 30, 255}
					}
					if y > 205 && y < 228 && x < 80 {
						col = color.RGBA{245, 76, 45, 255}
					}
					img.SetRGBA(x, y, col)
				}
			}
			pal := paletteOf(img)
			art := &artwork{bmp: ui.NewBitmap(img), tint: pal.c1, pal: &pal}
			source := a.art.original.source
			a.art.original.cover = art
			a.art.art[regularCoverRequest(source, 640)+"#backdrop"] = art
			v := ui.NewTesterWith(a.view, w, h, ui.TesterOptions{Dark: true, Preferences: ui.Preferences{ReduceMotion: true}, Now: time.Unix(700, 0)})
			if lang == "ar" {
				v.SetDirection(ui.RightToLeft)
				v.SetTitleBar(ui.TitleBar{Left: 130})
			} else {
				v.SetTitleBar(ui.TitleBar{Right: 130})
			}
			v.Move(w/2, h-40)
			v.Frame()
			v.Advance(time.Second)
			v.Frame()
			title, ok := v.Find(a.pl.Current().Name)
			if !ok || title.Y < w || title.Y > w+35 {
				t.Fatalf("track identity too far from artwork base: %+v", title)
			}
			if (lang == "en" && title.X != portraitReaderInset) || (lang == "ar" && w-title.X-title.W > portraitReaderInset+1) {
				t.Fatalf("title gutter not shared: %+v", title)
			}
			current, ok := v.Find(lines[1].Text)
			if !ok || current.H < 50 || current.Y > w+170 {
				t.Fatalf("focused lyric too small or distant: %+v", current)
			}
			// The colored detail is at 68 percent of the square and must remain opaque.
			r, g, b, _ := v.Image().At(40, 222).RGBA()
			if r>>8 < 220 || g>>8 > 105 || b>>8 > 80 {
				t.Fatalf("artwork detail erased by early feather: %d/%d/%d", r>>8, g>>8, b>>8)
			}
			saveTestFrame(t, v, "portrait-focused-small-aligned-"+lang+".png")
		})
	}
}

func TestWidePortraitSeamlessCoverAtmosphere(t *testing.T) {
	const w, h = 835, 1030
	for _, lang := range []string{"en", "ar"} {
		t.Run(lang, func(t *testing.T) {
			testLanguage(t, lang)
			a := portraitTestApp(lang == "ar")
			a.settings.Language = lang
			a.settings.LyricsVisualizer = artworkGlowMode
			a.settings.LyricsStyle = "focused"
			a.settings.LyricsTextSize = "small"
			a.npPane = paneLyrics
			img := image.NewRGBA(image.Rect(0, 0, 320, 320))
			for y := 0; y < 320; y++ {
				for x := 0; x < 320; x++ {
					v := uint8(226 - (y+x)/10)
					if x > 70 && x < 235 && y > 65 && y < 250 {
						v = uint8(25 + y/5)
					}
					img.SetRGBA(x, y, color.RGBA{v, v, v, 255})
				}
			}
			pal := paletteOf(img)
			art := &artwork{bmp: ui.NewBitmap(img), backdrop: ui.NewBitmap(blurImage(img)), tint: pal.c1, pal: &pal}
			source := a.art.original.source
			a.art.original.cover = art
			a.art.art[regularCoverRequest(source, 640)+"#backdrop"] = art
			v := ui.NewTesterWith(a.view, w, h, ui.TesterOptions{Dark: true, Preferences: ui.Preferences{ReduceMotion: true}, Now: time.Unix(700, 0)})
			if lang == "ar" {
				v.SetDirection(ui.RightToLeft)
				v.SetTitleBar(ui.TitleBar{Left: 130})
			} else {
				v.SetTitleBar(ui.TitleBar{Right: 130})
			}
			v.Move(w/2, h-30)
			v.Frame()
			v.Advance(time.Second)
			v.Frame()
			if !a.portraitShowing {
				t.Fatal("explicit vertical layout left wide route")
			}
			hero, top := artworkGlowGeometry(w, h)
			left := (w - hero) / 2
			title, ok := v.Find(a.pl.Current().Name)
			if !ok || title.Y < hero-2 || title.Y > hero+50 {
				t.Fatalf("wide title misplaced: %+v", title)
			}
			if lang == "en" && (title.X < left-3 || title.X > left+3) {
				t.Fatalf("title not aligned to cover: %v, left %.2f", title, left)
			}
			seek, ok := v.Find(l10n.T("Playback position"))
			if !ok || seek.W > hero+1 || seek.W < hero-2 || seek.X < left-3 || seek.X > left+3 || seek.Y+seek.H > top {
				t.Fatalf("wide seekbar misplaced: %+v", seek)
			}
			frame := v.Image()
			delta := func(x1, y1, x2, y2 int) int {
				r1, g1, b1, _ := frame.At(x1, y1).RGBA()
				r2, g2, b2, _ := frame.At(x2, y2).RGBA()
				d := func(a, b uint32) int { return int(max(a, b)-min(a, b)) / 257 }
				return d(r1, r2) + d(g1, g2) + d(b1, b2)
			}
			for _, y := range []int{120, 300, 370, 500} {
				if d := delta(int(left)-2, y, int(left)+2, y); d > 45 {
					t.Fatalf("hard artwork edge at y=%d: %d", y, d)
				}
			}
			for _, x := range []int{22, 90, 745, 810} {
				if d := delta(x, 367, x, 373); d > 35 {
					t.Fatalf("horizontal background seam at x=%d: %d", x, d)
				}
			}
			if d := delta(16, 85, 16, 450); d < 20 {
				t.Fatalf("flat outer band: %d", d)
			}
			saveTestFrame(t, v, "portrait-wide-neutral-"+lang+".png")
		})
	}
}

func TestArtworkGlowLandscapeFullScreenAndDoubleClick(t *testing.T) {
	const w, h = 1920, 1030
	for _, lang := range []string{"en", "ar"} {
		t.Run(lang, func(t *testing.T) {
			testLanguage(t, lang)
			a := portraitTestApp(lang == "ar")
			a.settings.Language = lang
			a.settings.LyricsVisualizer = artworkGlowMode
			a.settings.LyricsStyle = "focused"
			a.settings.LyricsTextSize = "small"
			a.npPane = paneLyrics
			a.lyricsFull = true
			v := ui.NewTesterWith(a.view, w, h, ui.TesterOptions{Dark: true, Preferences: ui.Preferences{ReduceMotion: true}, Now: time.Unix(700, 0)})
			if lang == "ar" {
				v.SetDirection(ui.RightToLeft)
			}
			v.Move(w/2, h-30)
			v.Frame()
			v.Advance(time.Second)
			v.Frame()
			if !a.verticalPlayer.landscape || !a.portraitShowing {
				t.Fatal("full-screen Artwork Glow stayed narrow")
			}
			title, ok := v.Find(a.pl.Current().Name)
			if !ok || title.W < w*.22 || title.Y < h*.65 || title.Y > h*.87 {
				t.Fatalf("landscape title misplaced: %+v", title)
			}
			seek, ok := v.Find(l10n.T("Playback position"))
			if !ok || seek.W < w*.30 || seek.Y < title.Y {
				t.Fatalf("landscape seek misplaced: %+v", seek)
			}
			lines, _ := a.pl.Lyrics()
			lyric, ok := v.Find(lines[1].Text)
			if !ok || lyric.W < w*.35 || lyric.H < 45 || lyric.Y < h*.29 || lyric.Y > h*.44 {
				t.Fatalf("landscape lyrics misplaced: %+v", lyric)
			}
			if lang == "en" && (seek.X+seek.W > lyric.X) || lang == "ar" && (lyric.X+lyric.W > seek.X) {
				t.Fatalf("landscape artwork and lyrics overlap: seek=%+v lyrics=%+v", seek, lyric)
			}
			frame := v.Image()
			for _, x := range []int{20, 900, 1870} {
				r1, g1, b1, _ := frame.At(x, 131).RGBA()
				r2, g2, b2, _ := frame.At(x, 137).RGBA()
				d := int(max(r1, r2)-min(r1, r2)+max(g1, g2)-min(g1, g2)+max(b1, b2)-min(b1, b2)) / 257
				if d > 35 {
					t.Fatalf("landscape field seam at %d: %d", x, d)
				}
			}
			saveTestFrame(t, v, "portrait-landscape-full-"+lang+".png")
			clickTwice := func(x, y float32) { v.ClickAt(x, y); v.Frame(); v.ClickAt(x, y); v.Frame() }
			for _, pt := range [][2]float32{{18, h / 2}, {w - 18, h / 2}, {w / 2, 75}, {seek.X + seek.W/2, 250}} {
				a.lyricsFull = true
				v.Advance(650 * time.Millisecond)
				v.Frame()
				clickTwice(pt[0], pt[1])
				if a.lyricsFull {
					t.Fatalf("blank/cover double click didn't leave fullscreen at %v", pt)
				}
			}
			a.lyricsFull = true
			v.Advance(650 * time.Millisecond)
			v.Frame()
			clickTwice(seek.X+seek.W*.5, seek.Y+seek.H*.5)
			if !a.lyricsFull {
				t.Fatal("seekbar double-click left fullscreen")
			}
		})
	}
}

func TestPortraitBrightHeaderHoverContrast(t *testing.T) {
	a := portraitTestApp(false)
	a.settings.LyricsVisualizer = artworkGlowMode
	a.npPane = paneLyrics
	img := image.NewRGBA(image.Rect(0, 0, 320, 320))
	for y := 0; y < 320; y++ {
		for x := 0; x < 320; x++ {
			img.SetRGBA(x, y, color.RGBA{250, 249, 245, 255})
		}
	}
	pal := paletteOf(img)
	art := &artwork{bmp: ui.NewBitmap(img), tint: pal.c1, pal: &pal}
	source := a.art.original.source
	a.art.original.cover = art
	a.art.art[regularCoverRequest(source, 640)+"#backdrop"] = art
	v := ui.NewTesterWith(a.view, 335, 1030, ui.TesterOptions{Dark: true, Preferences: ui.Preferences{ReduceMotion: true}, Now: time.Unix(700, 0)})
	v.SetTitleBar(ui.TitleBar{Right: 130})
	v.Move(150, 650)
	v.Frame()
	v.Advance(time.Second)
	v.Frame()
	r, _, _, _ := v.Image().At(16, 16).RGBA()
	if r>>8 < 220 {
		t.Fatal("idle backing stayed above art")
	}
	v.Move(25, 20)
	v.Frame()
	v.Advance(time.Second)
	v.Frame()
	back, ok := v.Find(l10n.T("Close Now Playing"))
	if !ok {
		t.Fatal("header inaccessible on hover")
	}
	r, g, b, _ := v.Image().At(int(back.X+5), int(back.Y+back.H/2)).RGBA()
	if paletteContrast(white, ui.RGB(uint8(r>>8), uint8(g>>8), uint8(b>>8))) < 4.5 {
		t.Fatalf("hover target insufficient contrast: %d/%d/%d", r>>8, g>>8, b>>8)
	}
	saveTestFrame(t, v, "portrait-bright-hover-header.png")
}

func TestPortraitPinMouseFocusDismissesHeader(t *testing.T) {
	a := portraitTestApp(false)
	a.settings.LyricsVisualizer = artworkGlowMode
	a.npPane = paneLyrics
	art := contrastPortraitCover("bright")
	a.art.original.cover = art
	a.art.art[regularCoverRequest(a.art.original.source, 640)+"#backdrop"] = art
	v := ui.NewTesterWith(a.view, 335, 1030, ui.TesterOptions{Dark: true, Preferences: ui.Preferences{ReduceMotion: true}, Now: time.Unix(700, 0)})
	v.SetTitleBar(ui.TitleBar{Right: 130})
	v.Move(150, 650)
	v.Frame()
	v.Advance(time.Second)
	v.Frame()
	idle := v.Image().RGBAAt(16, 16)
	v.Move(25, 20)
	v.Frame()
	v.Advance(time.Second)
	v.Frame()
	if err := v.Click(l10n.T("Always on top")); err != nil {
		t.Fatal(err)
	}
	if !a.settings.PortraitTop {
		t.Fatal("pin was not toggled")
	}
	v.Move(160, 700)
	v.Frame()
	v.Advance(time.Second)
	v.Frame()
	if got := v.Image().RGBAAt(16, 16); got != idle {
		t.Fatalf("mouse focus kept pinned toolbar visible: %v vs %v", got, idle)
	}
	v.Key(0, ui.KeyTab)
	v.Frame()
	v.Advance(time.Second)
	v.Frame()
	if got := v.Image().RGBAAt(16, 16); got == idle {
		t.Fatal("keyboard focus no longer reveals the toolbar")
	}
}

func TestPortraitVisualizerExplicitRestore(t *testing.T) {
	a := portraitTestApp(false)
	a.settings.LyricsVisualizer = artworkGlowMode
	a.portraitCompact = true
	a.portraitShowing = true
	a.chooseVisualizer("cassette")
	if !a.verticalPlayer.restoreRequested || a.portraitActive(335) {
		t.Fatal("explicit nonportrait visualizer was trapped in compact mode")
	}
	w := verticalPlayerTestWindow{rect: mygo.Rectangle{X: 1200, Y: 0, Width: 350, Height: 900}}
	if !a.verticalPlayer.sync(&w, false) || w.rect.Width != 1180 || w.rect.Height != 900 || a.verticalPlayer.restoreRequested {
		t.Fatalf("manual/relaunched portrait did not restore large layout: %+v", w)
	}
	a.settings.LyricsVisualizer = artworkGlowMode
	a.portraitShowing = true
	a.chooseVisualizer("album")
	a.verticalPlayer.before = mygo.Rectangle{X: 10, Y: 10, Width: 1000, Height: 720}
	if !a.verticalPlayer.sync(&w, false) || w.rect.Width != 1000 || w.rect.Height != 720 {
		t.Fatalf("recorded previous bounds not restored: %+v", w)
	}
	a.settings.LyricsVisualizer = artworkGlowMode
	a.portraitShowing = true
	a.chooseVisualizer("spectrum")
	w.fullscreen = true
	a.verticalPlayer.before = mygo.Rectangle{X: 10, Y: 10, Width: 1000, Height: 720}
	if a.verticalPlayer.sync(&w, false) || !w.fullscreen {
		t.Fatal("fullscreen switch unexpectedly resized the window")
	}
}
