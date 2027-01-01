package app

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"vinyl/internal/l10n"
	"vinyl/internal/spotify"
)

const sampleAccessPlaylist = "spotify:playlist:00ExamplePlaylist00001"

// The playlist's actual ellipsis opens the matching Spotify page without
// sharing anything, issuing an invite itself, or changing the playlist.
func TestPlaylistAccessHandoff(t *testing.T) {
	for _, lang := range []string{"en", "ar"} {
		t.Run(lang, func(t *testing.T) {
			testLanguage(t, lang)
			a := editTestApp()
			pl := &spotify.Playlist{ID: sampleAccessPlaylist, Name: "Example mix", Tracks: []spotify.Track{{ID: "fixture", Name: "Example track"}}}
			a.playlists[pl.ID] = pl
			a.route = route{page: pagePlaylist, playlist: pl.ID}
			a.setLibraryMine([]spotify.Playlist{*pl})
			before := slices.Clone(pl.Tracks)
			var urls []string
			var openErr error
			old := openPlaylistAccess
			t.Cleanup(func() { openPlaylistAccess = old })
			openPlaylistAccess = func(link string) error { urls = append(urls, link); return openErr }
			view := ui.NewTester(func(c *ui.Context) { a.playlistActions(c, pl, nil) }, 1280, 260)
			if lang == "ar" {
				view.SetDirection(ui.RightToLeft)
			}
			const target = "https://open.spotify.com/playlist/00ExamplePlaylist00001"
			chooseAlbumItem(t, view, l10n.T("Manage public/private in Spotify…"))
			if !slices.Equal(urls, []string{target}) || a.toast != l10n.T("In Spotify, choose ⋯ → Make private or Make public. Removing from profile is a separate setting.") {
				t.Fatalf("privacy handoff: %q, %q", urls, a.toast)
			}
			a.setLibraryMine(nil)
			pl.Owner = a.profile.UserID
			chooseAlbumItem(t, view, l10n.T("Invite collaborators in Spotify…"))
			if !slices.Equal(urls, []string{target, target}) || a.toast != l10n.T("In the Spotify app, choose ⋯ → Invite collaborators to create an invite link.") {
				t.Fatalf("invite handoff: %q, %q", urls, a.toast)
			}
			openErr = errors.New("no browser")
			chooseAlbumItem(t, view, l10n.T("Manage public/private in Spotify…"))
			if len(urls) != 3 || a.toast != l10n.T("Could not open Spotify.") || a.route.playlist != pl.ID || len(pl.Tracks) != len(before) || pl.Tracks[0].ID != before[0].ID {
				t.Fatal("failed handoff misreported or altered playlist")
			}
		})
	}
}

// Unsupported collections, unverified owners, signed-out sessions and IDs
// with URLs or scheme data cannot trigger an external action.
func TestPlaylistAccessOwnershipAndSources(t *testing.T) {
	a := newTestApp()
	u := a.profile.UserID
	for _, tc := range []struct {
		id, owner, detailOwner, mineOwner string
		inMine                            bool
	}{
		{sampleAccessPlaylist, "other", "", "", false},
		{sampleAccessPlaylist, "", "", "", false},
		{sampleAccessPlaylist, "other", "", "", true},
		{sampleAccessPlaylist, u, "other", "", true},
		{sampleAccessPlaylist, u, "", "other", true},
		{"vynero:local-playlist:00ExamplePlaylist00001", u, "", u, true},
		{"spotify:album:00ExamplePlaylist00001", u, "", u, true},
		{spotify.LikedURI, u, "", u, true},
		{"spotify:playlist:00ExamplePlaylist0000/", u, "", u, true},
		{"spotify:playlist:notvalid", u, "", u, true},
	} {
		a.setLibraryMine(nil)
		if tc.inMine {
			a.setLibraryMine([]spotify.Playlist{{ID: tc.id, Owner: tc.mineOwner}})
		}
		a.playlists[tc.id] = &spotify.Playlist{ID: tc.id, Owner: tc.detailOwner}
		p := &spotify.Playlist{ID: tc.id, Owner: tc.owner}
		if a.ownedSpotifyPlaylistURL(p) != "" {
			t.Fatalf("offered account actions to %+v", tc)
		}
	}
	a.profile = nil
	if a.ownedSpotifyPlaylistURL(&spotify.Playlist{ID: sampleAccessPlaylist, Owner: u}) != "" {
		t.Fatal("signed-out owner handoff")
	}
}

// A sidebar context click has the same owner-only path; a followed playlist
// must not gain the controls just because the user has saved it.
func TestPlaylistAccessFromSidebar(t *testing.T) {
	testLanguage(t, "en")
	a := newTestApp()
	a.settings = defaultSettings()
	own := spotify.Playlist{ID: sampleAccessPlaylist, Name: "My sidebar mix", Owner: a.profile.UserID}
	a.setLibraryMine([]spotify.Playlist{own})
	other := spotify.Playlist{ID: "spotify:playlist:00ExamplePlaylist00002", Name: "Followed sidebar mix", Owner: "another-user"}
	old := openPlaylistAccess
	var opened []string
	t.Cleanup(func() { openPlaylistAccess = old })
	openPlaylistAccess = func(link string) error { opened = append(opened, link); return nil }
	v := ui.NewTester(func(c *ui.Context) {
		a.pal = paletteFor(c.Theme())
		ui.Column(c).Width(240).Children(func() {
			a.myPlaylist(c, &own, true)
			a.myPlaylist(c, &other, false)
		})
	}, 900, 650)
	v.Frame()
	if err := v.RightClick(own.Name); err != nil {
		t.Fatal(err)
	}
	if err := v.ChooseMenuItem(l10n.T("Invite collaborators in Spotify…")); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(opened, []string{own.URL()}) {
		t.Fatal("did not hand off the owner's sidebar playlist")
	}
	if err := v.RightClick(other.Name); err != nil {
		t.Fatal(err)
	}
	if len(v.Menu()) == 0 {
		t.Fatal("no context menu for followed playlist")
	}
	if v.ChooseMenuItem(l10n.T("Manage public/private in Spotify…")) == nil || v.ChooseMenuItem(l10n.T("Invite collaborators in Spotify…")) == nil || len(opened) != 1 {
		t.Fatal("followed playlist allowed owner action")
	}
}

func TestOwnedPlaylistCoverActions(t *testing.T) {
	for _, lang := range []string{"en", "ar"} {
		t.Run(lang, func(t *testing.T) {
			testLanguage(t, lang)
			a := editTestApp()
			a.settings.path = appearanceTestPath(t)
			pl := &spotify.Playlist{ID: sampleAccessPlaylist, Name: "Example mix", Owner: a.profile.UserID, CoverURL: "fixture:original", Tracks: []spotify.Track{{ID: "fixture", Name: "Track"}}}
			a.setCachedPlaylist(pl.ID, pl)
			a.setLibraryMine([]spotify.Playlist{*pl})
			a.route = route{page: pagePlaylist, playlist: pl.ID}
			var opened []string
			old := openPlaylistAccess
			t.Cleanup(func() { openPlaylistAccess = old })
			openPlaylistAccess = func(link string) error { opened = append(opened, link); return nil }
			view := ui.NewTester(func(c *ui.Context) { a.playlistActions(c, pl, nil) }, 1280, 260)
			if lang == "ar" {
				view.SetDirection(ui.RightToLeft)
			}
			chooseAlbumItem(t, view, l10n.T("Change cover in Spotify"))
			if !slices.Equal(opened, []string{pl.URL()}) || a.appearanceEditor != nil {
				t.Fatal("wrong Spotify cover handoff")
			}
			chooseAlbumItem(t, view, l10n.T("Change cover in Vynero"))
			d := a.appearanceEditor
			if d == nil || !d.open || d.uri != pl.ID {
				t.Fatal("local cover editor not opened")
			}
			b, err := normalizeChosenPicture(appearanceTestImage(t))
			if err != nil {
				t.Fatal(err)
			}
			oldPick := requestAppearancePicture
			t.Cleanup(func() { requestAppearancePicture = oldPick })
			requestAppearancePicture = func(_ *app, got func([]byte, *ui.Bitmap, error)) {
				thumb, _, err := decodeArt(b, 160)
				got(b, thumb, err)
			}
			dialog := ui.NewTester(func(c *ui.Context) { a.collectionAppearanceDialog(c) }, 900, 600)
			if lang == "ar" {
				dialog.SetDirection(ui.RightToLeft)
			}
			dialog.SetPreferences(ui.Preferences{ReduceMotion: true})
			dialog.Frame()
			dialog.Advance(300 * time.Millisecond)
			dialog.Frame()
			click := func(name string) {
				t.Helper()
				n, ok := dialog.AccessByRole(ui.RoleButton, l10n.T(name))
				if !ok {
					t.Fatalf("missing dialog button %q", name)
				}
				dialog.ClickAt(n.Bounds.X+n.Bounds.W/2, n.Bounds.Y+n.Bounds.H/2)
				dialog.Frame()
			}
			click("Choose picture")
			if d.thumb == nil {
				t.Fatal("no local preview")
			}
			click("Save [2]")
			custom := a.appearanceArt(pl.ID, pl.CoverURL)
			if !strings.HasPrefix(custom, appearancePrefix) || pl.CoverURL != "fixture:original" || len(opened) != 1 {
				t.Fatal("local cover modified provider or was not saved")
			}
			index, err := readAppearanceIndex(appearanceDir(a.settings.path))
			if err != nil || index[d.key].Picture == "" {
				t.Fatal("cover was not persisted", err)
			}
			updated := *pl
			updated.CoverURL = "fixture:new-provider-cover"
			a.mineGen = 5
			a.mineLoading = true
			a.receiveMine(a.profile.UserID, 5, &spotify.Library{Made: []spotify.Playlist{updated}}, nil)
			if pl.CoverURL != updated.CoverURL || len(pl.Tracks) != 1 || a.appearanceArt(pl.ID, pl.CoverURL) != custom {
				t.Fatal("provider sync did not preserve local override and tracks")
			}
			a.beginAppearance(pl.ID, pl.Name)
			a.appearanceEditor.picture = ""
			a.finishAppearance(a.appearanceEditor)
			if a.appearanceArt(pl.ID, pl.CoverURL) != updated.CoverURL {
				t.Fatal("reset did not show latest provider cover")
			}
			pl.Owner = "other-user"
			a.setLibraryMine(nil)
			a.appearanceEditor = nil
			if a.canCustomize(pl.ID) {
				t.Fatal("non-owner allowed to customize")
			}
		})
	}
}
