package app

import (
	"github.com/egoist/mygo/ui"
	"path/filepath"
	"testing"
	"time"
	"vinyl/internal/l10n"
	"vinyl/internal/localmeta"
)

func TestLocalPlaylistAddSongsPicker(t *testing.T) {
	for _, lang := range []string{"en", "ar"} {
		t.Run(lang, func(t *testing.T) {
			testLanguage(t, lang)
			a := newTestApp()
			a.settings = defaultSettings()
			a.settings.path = filepath.Join(t.TempDir(), "profile", "settings.json")
			a.settings.AppTheme = "midnight"
			q := &a.localFiles
			q.catalog.loaded = true
			for i, s := range []struct{ title, artist string }{{"Sand & Sea", "نور"}, {"Night Bus", "Cedar Avenue"}, {"Over the Hills", "Greenhouse"}} {
				source := "picker-fixture:" + s.title
				for _, tier := range []int{64, 96, 128, 192} {
					a.art.art[regularCoverRequest(source, tier)] = &artwork{bmp: folderStackSyntheticBitmap(i)}
				}
				q.songs = append(q.songs, localSong{id: i + 1, artSource: source, name: s.title, path: filepath.Join(t.TempDir(), s.title+".wav"), meta: localmeta.Track{Details: localmeta.Details{Title: s.title, Artist: s.artist, FeaturedArtists: []string{"June Field"}}}})
			}
			list := a.createLocalPlaylist("Night drive", "")
			a.open(route{page: pageLocalFiles, section: list.ID})
			w := 1150
			if lang == "ar" {
				w = 680
			}
			v := ui.NewTester(a.view, w, 755)
			if lang == "ar" {
				v.SetDirection(ui.RightToLeft)
			}
			v.Frame()
			v.Advance(time.Second)
			v.Frame()
			if v.HasText("Sand & Sea") {
				t.Fatal("picker song visible before Add songs")
			}
			click(t, v, l10n.T("Add songs"))
			add := l10n.T("Add to playlist") + ": "
			added := l10n.T("Already in playlist") + ": "
			if _, ok := v.AccessByRole(ui.RoleSwitch, "Sand & Sea"); ok {
				t.Fatal("settings switch in playlist")
			}
			qbox := l10n.T("Search songs and artists")
			click(t, v, qbox)
			v.Type("نو")
			v.Frame()
			if _, ok := v.AccessByRole(ui.RoleButton, add+"Night Bus"); ok {
				t.Fatal("unmatched row visible")
			}
			click(t, v, add+"Sand & Sea")
			n, ok := v.AccessByRole(ui.RoleButton, added+"Sand & Sea")
			if !ok || !n.Disabled || len(list.Paths) != 1 || q.active {
				t.Fatalf("invalid added state %+v %+v", n, list)
			}
			click(t, v, l10n.T("Done"))
			if q.catalog.editing != "" || !v.HasText("Sand & Sea") || v.HasText("Night Bus") {
				t.Fatal("done did not restore playlist")
			}
			click(t, v, l10n.T("Add songs"))
			v.Frame()
			if _, ok := v.AccessByRole(ui.RoleButton, add+"Night Bus"); !ok {
				t.Fatal("picker search was not reset")
			}
			click(t, v, add+"Night Bus")
			v.Advance(300 * time.Millisecond)
			v.Frame()
			saveTestFrame(t, v, "Vynero-add-songs-"+lang+".png")
			v.Key(0, ui.KeyEscape)
			v.Frame()
			if q.catalog.editing != "" {
				t.Fatal("escape did not dismiss picker")
			}
			if len(list.Paths) != 2 {
				t.Fatalf("membership %+v", list.Paths)
			}
			if a.localSearchActive() {
				t.Fatal("picker clobbered local library search")
			}
		})
	}
}
