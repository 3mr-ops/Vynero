package app

import (
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"vinyl/internal/l10n"
	"vinyl/internal/spotify"
)

// Some PNG writers keep white RGB beneath fully transparent pixels. The
// artist heading must composite alpha, not treat those pixels as white ink.
func wordmarkTransparentWhiteFixture(t *testing.T, light bool) string {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 1800, 720))
	ink := color.NRGBA{18, 19, 20, 255}
	if light {
		ink = color.NRGBA{244, 245, 246, 255}
	}
	for y := 0; y < 720; y++ {
		for x := 0; x < 1800; x++ {
			col := color.NRGBA{255, 255, 255, 0}
			if x >= 300 && x < 1510 && y >= 120 && y < 600 &&
				(x < 530 || x > 1250 || y < 195 || y > 525) {
				col = ink
			}
			img.SetNRGBA(x, y, col)
		}
	}
	path := filepath.Join(t.TempDir(), "transparent-white-rgb.png")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func wordmarkPixel(img image.Image, x, y int) color.NRGBA {
	return color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
}

func wordmarkNear(a, b color.NRGBA) bool {
	return math.Abs(float64(a.R)-float64(b.R)) < 6 &&
		math.Abs(float64(a.G)-float64(b.G)) < 6 &&
		math.Abs(float64(a.B)-float64(b.B)) < 6 && a.A == b.A
}

// Sample genuinely transparent interiors and actual opaque ink, using the
// same normalized/cached PNG as the page. A contrast rectangle must not
// masquerade as an opaque PNG background in normal mode.
func assertWordmarkComposites(t *testing.T, shot, source image.Image, full, visible ui.Rect, bg color.NRGBA) {
	t.Helper()
	clearCount, inkCount := 0, 0
	b := source.Bounds()
	for y := int(math.Ceil(float64(visible.Y + 2))); y < int(math.Floor(float64(visible.Y+visible.H-2))); y++ {
		for x := int(math.Ceil(float64(visible.X + 2))); x < int(math.Floor(float64(visible.X+visible.W-2))); x++ {
			if x < 0 || y < 0 || !image.Pt(x, y).In(shot.Bounds()) {
				continue
			}
			sx := b.Min.X + int((float32(x)+.5-full.X)/full.W*float32(b.Dx()))
			sy := b.Min.Y + int((float32(y)+.5-full.Y)/full.H*float32(b.Dy()))
			dx := max(3, int(float32(b.Dx())/full.W*3))
			dy := max(3, int(float32(b.Dy())/full.H*3))
			if !image.Pt(sx-dx, sy-dy).In(b) || !image.Pt(sx+dx, sy+dy).In(b) {
				continue
			}
			c := wordmarkPixel(source, sx, sy)
			sp := wordmarkPixel(shot, x, y)
			uniform := true
			for i := -1; i <= 1; i++ {
				for j := -1; j <= 1; j++ {
					p := wordmarkPixel(source, sx+i*dx, sy+j*dy)
					if !wordmarkNear(c, p) {
						uniform = false
					}
				}
			}
			if !uniform {
				continue
			}
			if c.A == 0 {
				clearCount++
				if !wordmarkNear(sp, bg) {
					t.Fatalf("transparent pixel painted %v, want underlying %v at %d,%d", sp, bg, x, y)
				}
			} else if c.A == 255 {
				inkCount++
				if !wordmarkNear(c, sp) {
					t.Fatalf("opaque logo ink changed %v -> %v at %d,%d", c, sp, x, y)
				}
			}
		}
	}
	if clearCount < 60 || inkCount < 60 {
		t.Fatalf("fixture did not exercise both alpha and ink: clear=%d, ink=%d", clearCount, inkCount)
	}
	t.Logf("verified %d clear and %d opaque composited pixels", clearCount, inkCount)
}

func TestWordmarkNormalModeAlphaCompositing(t *testing.T) {
	cases := []struct {
		name, path string
		surface    ui.Color
	}{
		{"dark-on-dark", wordmarkTransparentWhiteFixture(t, false), ui.RGB(22, 40, 58)},
		{"light-on-light", wordmarkTransparentWhiteFixture(t, true), ui.RGB(211, 224, 237)},
	}
	// Optional, explicitly supplied actual PNG; don't store a user's image
	// or band's wordmark in source control.
	if path := os.Getenv("VYNERO_ACTUAL_LOGO_FIXTURE"); path != "" {
		cases = append(cases, struct {
			name, path string
			surface    ui.Color
		}{"actual-logo", path, ui.RGB(22, 40, 58)})
	}
	for _, tc := range cases {
		for _, placed := range []bool{false, true} {
			mode := "collection"
			if placed {
				mode = "positioned"
			}
			t.Run(tc.name+"/"+mode, func(t *testing.T) {
				a := newTestApp()
				a.settings.path = appearanceTestPath(t)
				uri := "spotify:artist:AlphaFixture"
				raw, err := normalizeChosenWordmark(tc.path)
				if err != nil {
					t.Fatal(err)
				}
				if err = a.saveAppearanceImages(appearanceKey(a.profile.UserID, uri), collectionAppearance{}, nil, raw); err != nil {
					t.Fatal(err)
				}
				entry := a.appearanceFor(uri)
				src := appearanceWordmarkPrefix + entry.Wordmark
				bmp, img, err := loadAppearanceArt(appearanceDir(a.settings.path), spotify.Sized(src, 1400), "")
				if err != nil {
					t.Fatal(err)
				}
				ink, inkBounds, ok := wordmarkDetails(img)
				if !ok || paletteContrast(ink, tc.surface) >= 3.5 {
					t.Fatalf("fixture must trigger historic contrast backing: ink=%v", ink)
				}
				a.art.art[spotify.Sized(src, 1400)] = &artwork{bmp: bmp, wordmarkInk: ink, wordmarkBounds: inkBounds}
				bg := color.NRGBA{tc.surface.R, tc.surface.G, tc.surface.B, 255}
				iw, ih := bmp.Size()
				var full, visible ui.Rect
				const title = "Alpha fixture"
				tt := ui.NewTester(func(c *ui.Context) {
					ui.Box(c).Fill().Background(tc.surface).Children(func() {
						if placed {
							g := artistTitleGeometry(560, 330, 10, iw, ih, artistPlacement{Set: true, X: .5, Y: .5, Scale: 4}, false, inkBounds, ui.Rect{})
							if !artistPositionedTitle(c, bmp, ink, tc.surface, false, g, title) {
								t.Fatal("positioned title missing")
							}
							visible, full = g.rect, g.imageRect
						} else if !a.collectionTitleWordmark(c, uri, title, 500, 180, tc.surface) {
							t.Fatal("collection title missing")
						}
					})
				}, 560, 330)
				tt.SetPreferences(ui.Preferences{ReduceMotion: true})
				tt.Frame()
				heading, ok := tt.AccessByRole(ui.RoleHeading, title)
				if !ok {
					t.Fatal("accessible heading missing")
				}
				if !placed {
					visible = heading.Bounds
					full = visible
				}
				assertWordmarkComposites(t, tt.Image(), img, full, visible, bg)
			})
		}
	}
}

func TestArtistWordmarkTransparentImportAndPlacement(t *testing.T) {
	testLanguage(t, "en")
	a, pg := spotlightTestApp("en")
	a.settings.path = appearanceTestPath(t)
	a.settings.OnboardingTourCompleted = true
	path := wordmarkTransparentWhiteFixture(t, false)
	if supplied := os.Getenv("VYNERO_ACTUAL_LOGO_FIXTURE"); supplied != "" {
		path = supplied
	}
	originalPick := requestAppearanceWordmark
	defer func() { requestAppearanceWordmark = originalPick }()
	requestAppearanceWordmark = func(_ *app, got func([]byte, *ui.Bitmap, error)) {
		raw, err := normalizeChosenWordmark(path)
		if err != nil {
			t.Fatal(err)
		}
		bmp, err := ui.DecodeBitmap(raw)
		got(raw, bmp, err)
	}
	callbacks := make(chan func(), 128)
	a.art.post = func(f func()) { callbacks <- f }
	tt := ui.NewTester(a.view, 1240, 880)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	ctl := func(label string) {
		tt.Frame()
		n, ok := tt.AccessByRole(ui.RoleButton, l10n.T(label))
		if !ok {
			t.Fatalf("button missing %s", label)
		}
		tt.ClickAt(n.Bounds.X+n.Bounds.W/2, n.Bounds.Y+n.Bounds.H/2)
		tt.Frame()
	}
	open := func() { ctl("Customize appearance"); tt.Advance(300 * time.Millisecond); tt.Frame() }
	await := func() {
		source := appearanceWordmarkPrefix + a.appearanceFor(pg.ID).Wordmark
		deadline := time.Now().Add(4 * time.Second)
		for time.Now().Before(deadline) {
			tt.Frame()
			if ar := a.art.art[spotify.Sized(source, 1400)]; ar != nil && ar.bmp != nil && !ar.failed {
				return
			}
			select {
			case cb := <-callbacks:
				cb()
			case <-time.After(5 * time.Millisecond):
			}
		}
		t.Fatal("wordmark failed to load")
	}
	assertNoPlate := func(stage string) {
		await()
		tt.Frame()
		h, ok := tt.AccessByRole(ui.RoleHeading, pg.Name)
		if !ok {
			t.Fatal("heading missing")
		}
		b := h.Bounds
		shot := tt.Image()
		bright := 0
		for y := int(b.Y + 2); y < int(b.Y+b.H-2); y++ {
			for x := int(b.X + 2); x < int(b.X+b.W-2); x++ {
				c := wordmarkPixel(shot, x, y)
				if c.R > 245 && c.G > 245 && c.B > 245 {
					bright++
				}
			}
		}
		if bright > int(b.W*b.H*.01) {
			t.Fatalf("%s still has white title backing (%d white pixels of %v)", stage, bright, b)
		}
		saveTestFrame(t, tt, "artist-title-alpha-"+stage+".png")
	}
	tt.Frame()
	open()
	ctl("Choose title image (PNG)")
	ctl("Save [2]")
	assertNoPlate("saved")
	open()
	ctl("Artist layout")
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	slider, ok := tt.AccessByRole(ui.RoleSlider, l10n.T("Size"))
	if !ok {
		t.Fatal("artist placement slider missing")
	}
	tt.ClickAt(slider.Bounds.X+slider.Bounds.W*.4, slider.Bounds.Y+slider.Bounds.H/2)
	tt.Frame()
	if !a.appearanceEditor.titleLayout.Set {
		t.Fatal("positioned title not staged")
	}
	saveTestFrame(t, tt, "artist-title-alpha-layout.png")
	ctl("Save [2]")
	if !a.appearanceFor(pg.ID).TitleLayout.Set {
		t.Fatal("new title layout not saved")
	}
	assertNoPlate("placed")
	if pg.Name != "Palisade" || a.pl.Current() != nil {
		t.Fatal("provider/playback mutated")
	}
}
