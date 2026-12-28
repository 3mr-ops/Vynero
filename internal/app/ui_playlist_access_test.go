package app

import (
	"errors"
	"slices"
	"testing"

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
