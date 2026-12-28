package app

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"vinyl/internal/l10n"
	"vinyl/internal/spotify"
)

// Add from a local playlist, reopen the same pinned Home folder in a fresh
// app, open the device route (not a provider), then remove only its reference.
func TestLocalPlaylistInHomeFolder(t *testing.T) {
	for _, lang := range []string{"en", "ar"} {
		t.Run(lang, func(t *testing.T) {
			testLanguage(t, lang)
			paths := fakePlaylistFolderPaths(t)
			config := filepath.Join(t.TempDir(), "settings.json")
			newApp := func() *app {
				a := newTestApp()
				a.settings = defaultSettings()
				a.settings.path = config
				a.settings.Language = lang
				a.settings.OnboardingTourCompleted = true
				a.settings.HideHomeShortcuts = true
				a.settings.Appearance = "dark"
				return a
			}
			a := newApp()
			owner := a.profile.UserID
			folder := "Late nights"
			if lang == "ar" {
				folder = "سهرات"
			}
			p := paths(owner)
			if _, err := changePlaylistFolderStore(p, func(s *playlistFolderStore) error {
				if err := s.makeFolder(folder); err != nil {
					return err
				}
				s.folder(1).ShowOnHome = true
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			original, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			list := a.createLocalPlaylist("Mixed local set", "")
			if list == nil {
				t.Fatal("missing local fixture")
			}
			localID := list.ID
			a.show(route{page: pageLocalFiles, section: localID})
			view := func(a *app) *ui.Tester {
				v := ui.NewTesterWith(a.view, 1080, 820, ui.TesterOptions{Dark: true, Preferences: ui.Preferences{ReduceMotion: true}})
				if lang == "ar" {
					v.SetDirection(ui.RightToLeft)
				}
				v.Frame()
				v.Advance(time.Second)
				v.Frame()
				return v
			}
			v := view(a)
			click(t, v, l10n.T("Library options"))
			click(t, v, l10n.T("Add to Home folder"))
			v.Advance(time.Second)
			v.Frame()
			saveTestFrame(t, v, "local-playlist-home-folder-menu-"+lang+".png")
			click(t, v, folder)
			state, err := readDeviceFolderStore(p)
			if err != nil || len(state[1].Members) != 1 || state[1].Members[0] != localID {
				t.Fatalf("local menu did not add exact member: %+v %v", state, err)
			}
			if got, _ := os.ReadFile(p); !bytes.Equal(got, original) {
				t.Fatal("original provider folder format was modified")
			}
			if got, _ := os.ReadFile(p + ".device-playlists"); bytes.Contains(got, []byte("Mixed local set")) || bytes.Contains(got, []byte("spotify:")) {
				t.Fatal("companion leaked metadata")
			}
			a = newApp()
			a.show(route{page: pageHome})
			v = view(a)
			click(t, v, folder)
			if !a.localFiles.catalog.loaded || a.folders.current != 1 {
				t.Fatal("cold Home failed to restore device library")
			}
			open := l10n.T("Open playlist") + ": Mixed local set"
			click(t, v, open)
			if a.route.page != pageLocalFiles || a.route.section != localID || a.pl.Playing() || len(a.loadingPl) != 0 {
				t.Fatalf("not an isolated device route: %+v", a.route)
			}
			a.back()
			v.Frame()
			v.Frame()
			if a.folders.current != 1 || !a.folderMemberAvailable(owner, 1, devicePlaylistPrefix+localID) {
				t.Fatal("back lost local folder")
			}
			more := l10n.T("More") + ": Mixed local set"
			click(t, v, more)
			if err := v.ChooseMenuItem(l10n.T("Remove from folder")); err != nil {
				t.Fatalf("%v: %v", err, v.Menu())
			}
			v.Frame()
			if a.localFiles.localList(localID) == nil || v.HasText(open) {
				t.Fatal("removal deleted playlist or kept tile")
			}
			state, err = readDeviceFolderStore(p)
			if err != nil || len(state) != 0 {
				t.Fatalf("removal not saved: %+v %v", state, err)
			}
			if got, _ := os.ReadFile(p); !bytes.Equal(got, original) {
				t.Fatal("removal rewrote original store")
			}
		})
	}
}

// A corrupt companion must not erase the existing mixed-library references,
// and changing Spotify account must not expose the first account's folders.
func TestLocalHomeFolderIsolation(t *testing.T) {
	paths := fakePlaylistFolderPaths(t)
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	list := a.createLocalPlaylist("Device list", "")
	owner := a.profile.UserID
	for _, id := range []string{owner, "other"} {
		if _, err := changePlaylistFolderStore(paths(id), func(s *playlistFolderStore) error { return s.makeFolder("Home") }); err != nil {
			t.Fatal(err)
		}
	}
	a.loadPlaylistFolders()
	if !a.changeDeviceFolder(owner, 1, func(_ *playlistFolder, g *deviceFolderGroup) error { g.Members = []string{list.ID}; return nil }) {
		t.Fatal("fixture save failed")
	}
	a.profile.UserID = "other"
	a.loadPlaylistFolders()
	if len(a.folderWithDevice(*a.folders.store.folder(1)).Playlists) != 0 || a.changeDeviceFolder(owner, 1, func(_ *playlistFolder, _ *deviceFolderGroup) error { return nil }) {
		t.Fatal("cross-account member or stale callback resolved")
	}
	a.profile.UserID = owner
	p := paths(owner) + ".device-playlists"
	data := []byte(`{"1":{"members":["../../other"]}}`)
	if err := os.WriteFile(p, data, 0600); err != nil {
		t.Fatal(err)
	}
	a.loadPlaylistFolders()
	if a.folders.loadFailed || !a.folders.deviceFailed || a.changeDeviceFolder(owner, 1, func(_ *playlistFolder, _ *deviceFolderGroup) error { return nil }) {
		t.Fatal("damaged companion did not fail separately and closed")
	}
	if got, _ := os.ReadFile(p); !bytes.Equal(got, data) {
		t.Fatal("damaged data overwritten")
	}
}

// A mixed Home folder paints device artwork via the local cache and a local
// cover choice survives reopening without altering the remote folder store.
func TestLocalFolderCoverAndMixedMembers(t *testing.T) {
	testLanguage(t, "en")
	paths := fakePlaylistFolderPaths(t)
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settings.Appearance = "dark"
	a.settings.OnboardingTourCompleted = true
	owner := a.profile.UserID
	path := paths(owner)
	fixtureCoveredFolder(t, path, "Late nights")
	for i, item := range []struct{ id, name string }{{coverFixtureOne, "Evening light"}, {coverFixtureTwo, "Last train home"}} {
		src := "fixture:" + item.id
		a.setCachedPlaylist(item.id, &spotify.Playlist{ID: item.id, Name: item.name, CoverURL: src})
		a.art.art[regularCoverRequest(src, 320)] = editorialFixtureArt(i)
	}

	a.show(route{page: pagePlaylistFolders, folderAccount: owner, folderID: 1})
	list := a.createLocalPlaylist("Midnight recordings", "")
	src := localMediaArtPrefix + "fixture:1"
	list.artwork = src
	art := &artwork{bmp: folderStackSyntheticBitmap(1)}
	for _, px := range []int{128, 320} {
		a.art.art[regularCoverRequest(src, px)] = art
	}
	ref := devicePlaylistPrefix + list.ID
	if !a.changeDeviceFolder(owner, 1, func(_ *playlistFolder, g *deviceFolderGroup) error { g.Members = []string{list.ID}; return nil }) {
		t.Fatal("failed to attach the local artwork reference")
	}
	v := ui.NewTesterWith(a.view, 1100, 800, ui.TesterOptions{Dark: true, Preferences: ui.Preferences{ReduceMotion: true}})
	v.Frame()
	v.Frame()
	more := l10n.T("More") + ": Midnight recordings"
	hit, ok := v.AccessByRole(ui.RoleButton, l10n.T("Open playlist")+": Midnight recordings")
	if !ok {
		t.Fatal("local cover missing")
	}
	r, g, b, alpha := v.Image().At(int(hit.Bounds.X+hit.Bounds.W/2), int(hit.Bounds.Y+hit.Bounds.H/2)).RGBA()
	if r>>8 != 144 || g>>8 != 241 || b>>8 != 26 || alpha>>8 != 255 {
		t.Fatalf("real local cover pixels missing: %d,%d,%d,%d", r>>8, g>>8, b>>8, alpha>>8)
	}
	saveTestFrame(t, v, "local-playlist-in-home-folder.png")
	click(t, v, more)
	if err := v.ChooseMenuItem(l10n.T("Set as folder cover")); err != nil {
		t.Fatal(err)
	}
	v.Frame()
	a.loadPlaylistFolders()
	f := a.folderWithDevice(*a.folders.store.folder(1))
	covers, n, front := a.folderGalleryStack(f, a.knownFolderPlaylists())
	if a.folderPreferred(1) != ref || n != 3 || covers[0] != art.bmp || front.uri != ref {
		t.Fatalf("wrong persisted local front: %q %d", front.uri, n)
	}
	if validFolderPlaylist(ref) || folderPlaylistLink(ref) != "" || len(a.art.busy) != 0 || len(a.loadingPl) != 0 {
		t.Fatal("local cover crossed the provider boundary")
	}
	// A deleted local list hides immediately in all folders without harming the remote entries.
	a.localFiles.catalog.lists = nil
	a.localFiles.revision++
	if len(a.folderWithDevice(*a.folders.store.folder(1)).Playlists) != 2 || a.folderPreferred(1) != "" {
		t.Fatal("deleted local list left a stale member or front")
	}
}
