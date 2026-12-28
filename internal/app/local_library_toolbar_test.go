package app

import (
	"github.com/egoist/mygo/ui"
	"path/filepath"
	"testing"
	"time"
	"vinyl/internal/l10n"
	"vinyl/internal/localmeta"
)

// Switching library sections and opening either preview must still work when
// the toolbar collapses or mirrors; neither action starts playback or processing.
func TestLocalToolbarBrowseAndPreview(t *testing.T) {
	supported := crossfadeHere
	crossfadeHere = true
	defer func() { crossfadeHere = supported }()
	for _, tc := range []struct {
		lang  string
		width int
	}{{"en", 1280}, {"ar", 1280}, {"en", 650}, {"ar", 650}} {
		t.Run(tc.lang+map[bool]string{true: "-compact", false: "-wide"}[tc.width < 700], func(t *testing.T) {
			testLanguage(t, tc.lang)
			a := newTestApp()
			a.settings = defaultSettings()
			if tc.width >= 700 {
				a.settings.AppTheme = "midnight"
			}
			a.localFiles.catalog.loaded = true
			a.modelPacks.known, a.modelPacks.mixReady, a.modelPacks.karaokeReady = true, true, true
			for i, s := range []struct{ title, artist, album string }{{"After the Rain", "June Field", "Greenhouse"}, {"Polaroid Skyline", "Cedar Avenue", "Paper Cities"}, {"Last Tram Home", "Night Ferry", "Crossing"}, {"Paper Lanterns", "June Field", "Greenhouse"}} {
				a.localFiles.songs = append(a.localFiles.songs, localSong{id: i + 1, name: s.title, path: filepath.Join("fixture", s.title+".wav"), meta: localmeta.Track{Details: localmeta.Details{Title: s.title, Artist: s.artist, Album: s.album}}, duration: float64(181 + i*17)})
			}
			a.open(route{page: pageLocalFiles})
			v := ui.NewTester(a.view, tc.width, 800)
			if tc.lang == "ar" {
				v.SetDirection(ui.RightToLeft)
			}
			v.Frame()
			v.Advance(time.Second)
			v.Frame()
			saveTestFrame(t, v, "Vynero-local-library-"+t.Name()[len("TestLocalToolbarBrowseAndPreview/"):]+".png")
			enter := func(key string) {
				if selector, ok := v.AccessByRole(ui.RoleMenuButton, l10n.T("Library view")); ok && !selector.Offscreen {
					click(t, v, l10n.T("Library view"))
				}
				click(t, v, l10n.T(key))
			}
			enter("Local albums")
			click(t, v, "Greenhouse")
			if list := a.localPageList(); list == nil || len(list.Paths) != 2 {
				t.Fatal("album rows did not open local collection")
			}
			enter("Local playlists")
			click(t, v, l10n.T("New local playlist"))
			if a.localFiles.catalog.dialog != "new" {
				t.Fatal("playlist creation not reachable from category")
			}
			click(t, v, l10n.T("Cancel"))
			enter("All local songs")
			for _, p := range []struct{ label, section string }{{"Try Adaptive Transition", "mix-preview"}, {"Try Karaoke", "karaoke-preview"}} {
				click(t, v, l10n.T("Library options"))
				click(t, v, l10n.T(p.label))
				if a.route.page != pageModelPreview || a.route.section != p.section || a.localModel.processing || a.localFiles.active {
					t.Fatalf("bad preview navigation: %+v", a.route)
				}
				a.back()
				v.Advance(time.Second)
				v.Frame()
			}
		})
	}
}
