package app

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"vinyl/internal/l10n"
	"vinyl/internal/localmeta"
)

// Synthetic record sleeves, not a file on the user's device. Every theme
// receives the exact same art so the frame, layout and type can be compared.
func localThemeProofArt(k int) *artwork {
	pairs := [...]struct{ a, b color.RGBA }{
		{color.RGBA{31, 62, 81, 255}, color.RGBA{151, 208, 184, 255}},
		{color.RGBA{45, 37, 67, 255}, color.RGBA{229, 155, 128, 255}},
		{color.RGBA{159, 70, 53, 255}, color.RGBA{255, 213, 147, 255}},
		{color.RGBA{54, 76, 108, 255}, color.RGBA{173, 194, 228, 255}},
	}
	a, b := pairs[k%4].a, pairs[k%4].b
	img := image.NewRGBA(image.Rect(0, 0, 256, 256))
	for y := 0; y < 256; y++ {
		for x := 0; x < 256; x++ {
			u, v := float64(x)/255, float64(y)/255
			var f float64
			switch k % 4 {
			case 0:
				f = math.Mod(math.Hypot((u-.75)*.83, v-.2)*8, 1)
				if f < .3 {
					f = .14
				} else {
					f = .68 + v*.17
				}
			case 1:
				f = .15 + .78*(.5+.5*math.Sin((u+v*.52)*14+2.7*math.Sin(5*v)))
			case 2:
				f = .16
				if v > .53+.14*math.Sin(5*u) {
					f = .88
				}
				if math.Hypot(u-.70, v-.25) < .12 {
					f = 1
				}
			case 3:
				f = .75
				if math.Mod((u+v)*4, 1) < .25 || math.Hypot(u-.32, v-.38) < .22 {
					f = .16
				}
			}
			mx := func(x, y uint8) uint8 { return uint8(float64(x)*(1-f) + float64(y)*f) }
			img.SetRGBA(x, y, color.RGBA{mx(a.R, b.R), mx(a.G, b.G), mx(a.B, b.B), 255})
		}
	}
	return &artwork{bmp: ui.NewBitmap(img)}
}

// Themed headers and differently sized cards must still open the same local
// artist and let users search and add a track, without activating playback.
func TestLocalThemeNavigation(t *testing.T) {
	supported := crossfadeHere
	crossfadeHere = true
	defer func() { crossfadeHere = supported }()
	list := append(themePreviewTestChoices(), *selectedAppTheme(materialDarkAppID))
	for _, theme := range list {
		t.Run(theme.name, func(t *testing.T) {
			lang := "en"
			if theme.id == "midnight" {
				lang = "ar"
			}
			testLanguage(t, lang)
			a := newTestApp()
			a.settings = defaultSettings()
			a.settings.AppTheme = theme.id
			a.settings.Language = lang
			a.settings.GlassIntensity = .72
			a.settings.OnboardingTourCompleted = true
			a.settings.path = filepath.Join(t.TempDir(), "settings.json")
			q := &a.localFiles
			q.catalog.loaded = true
			artists := [...]string{"Arc Station", "Cedar Avenue", "June Field", "Night Ferry"}
			titles := [...]string{"Glass Observatory", "Polaroid Skyline", "Paper Lanterns", "Last Tram Home"}
			for i, name := range artists {
				src := fmt.Sprintf("fixture:local-theme-%d", i)
				art := localThemeProofArt(i)
				for sz := 1; sz <= 640; sz++ {
					a.art.art[regularCoverRequest(src, sz)] = art
				}
				title := titles[i]
				q.songs = append(q.songs, localSong{id: i + 1, name: title, path: filepath.Join("fixture", title+".flac"), artSource: src, duration: 185 + float64(i*17), meta: localmeta.Track{Details: localmeta.Details{Artist: name, Title: title, Album: "Field Recordings"}}})
			}
			q.revision++
			l := a.createLocalPlaylist("After hours", "")
			if l == nil {
				t.Fatal("failed to create test playlist")
			}
			a.open(route{page: pageLocalFiles, section: localArtistsTab})
			v := ui.NewTesterWith(a.view, 1150, 660, ui.TesterOptions{Dark: theme.dark, Now: time.Unix(1_700_000_000, 0), Preferences: ui.Preferences{ReduceMotion: true}})
			if lang == "ar" {
				v.SetDirection(ui.RightToLeft)
			}
			settle(v)
			if theme.id == carbonThemeID || theme.id == pixelAppThemeID || theme.id == liquidGlassThemeID || theme.id == materialLightAppID || theme.id == y2kThemeID || theme.id == "midnight" {
				saveTestFrame(t, v, "Vynero-local-artists-"+theme.id+".png")
			}
			click(t, v, artists[1])
			if a.route.section != localArtistGroupID(artists[1]) || !v.HasText(titles[1]) {
				t.Fatal("artist identity or tracks lost through themed card")
			}
			if compact, ok := v.AccessByRole(ui.RoleMenuButton, l10n.T("Library view")); ok && !compact.Offscreen {
				click(t, v, l10n.T("Library view"))
			}
			click(t, v, l10n.T("Local playlists"))
			click(t, v, "After hours")
			click(t, v, l10n.T("Add songs"))
			click(t, v, l10n.T("Search songs and artists"))
			v.Type("Cedar")
			v.Frame()
			click(t, v, l10n.T("Add to playlist")+": "+titles[1])
			click(t, v, l10n.T("Done"))
			if len(l.Paths) != 1 || !v.HasText(titles[1]) || q.active {
				t.Fatal("themed picker changed membership or playback incorrectly")
			}
		})
	}
}
