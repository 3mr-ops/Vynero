package app

import (
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"vinyl/internal/l10n"
	"vinyl/internal/spotify"
)

var openPlaylistAccess = mygo.Shell.OpenExternal

// Only actions for the current owner's real Spotify playlist can leave the app.
// The Made list is owner-filtered; a just-created list can precede its detailed
// metadata. Explicit conflicting ownership always wins over a stale list.
func (a *app) ownedSpotifyPlaylistURL(pl *spotify.Playlist) string {
	if pl == nil || !validFolderPlaylist(pl.ID) || len(strings.TrimPrefix(pl.ID, "spotify:playlist:")) != 22 {
		return ""
	}
	account := a.playlistFolderAccount()
	if account == "" || (pl.Owner != "" && pl.Owner != account) {
		return ""
	}
	if detail := a.playlists[pl.ID]; detail != nil && detail.Owner != "" && detail.Owner != account {
		return ""
	}
	own := a.editable(pl.ID)
	if own != nil && own.Owner != "" && own.Owner != account {
		return ""
	}
	if pl.Owner != account && own == nil {
		return ""
	}
	return pl.URL()
}

// The app has no scoped Web API OAuth grant for changing playlist access.
// Use Spotify's own controls instead of guessing visibility or treating a
// share URL as a collaborator invitation. This never changes account data.
func (a *app) ownedPlaylistAccessItems(m *ui.Menu, pl *spotify.Playlist) {
	link := a.ownedSpotifyPlaylistURL(pl)
	if link == "" {
		return
	}
	privacy := m.Item(l10n.T("Manage public/private in Spotify…")).Icon(a.menuIcon(iconLock)).Chosen()
	invite := m.Item(l10n.T("Invite collaborators in Spotify…")).Icon(a.menuIcon(iconUser)).Chosen()
	m.Separator()
	if !privacy && !invite {
		return
	}
	if err := openPlaylistAccess(link); err != nil {
		a.toast = l10n.T("Could not open Spotify.")
	} else if invite {
		a.toast = l10n.T("In the Spotify app, choose ⋯ → Invite collaborators to create an invite link.")
	} else {
		a.toast = l10n.T("In Spotify, choose ⋯ → Make private or Make public. Removing from profile is a separate setting.")
	}
}
