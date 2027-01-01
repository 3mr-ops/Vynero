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
	if m.Item(l10n.T("Change cover in Vynero")).Icon(a.menuIcon(iconEdit)).Chosen() {
		a.beginAppearance(pl.ID, pl.Name)
	}
	cover := m.Item(l10n.T("Change cover in Spotify")).Icon(a.menuIcon(iconEdit)).Chosen()
	refresh := m.Item(l10n.T("Refresh cover from Spotify")).Icon(a.menuIcon(iconLink)).Chosen()
	if refresh && a.profile != nil {
		a.loadMine(a.profile.UserID)
		a.toast = l10n.T("Refreshing your Spotify playlists.")
	}
	privacy := m.Item(l10n.T("Manage public/private in Spotify…")).Icon(a.menuIcon(iconLock)).Chosen()
	invite := m.Item(l10n.T("Invite collaborators in Spotify…")).Icon(a.menuIcon(iconUser)).Chosen()
	m.Separator()
	if !privacy && !invite && !cover {
		return
	}
	if err := openPlaylistAccess(link); err != nil {
		a.toast = l10n.T("Could not open Spotify.")
	} else if cover {
		a.toast = l10n.T("In Spotify, click your playlist image, choose a photo and save. Vynero refreshes the Spotify cover when you return.")
		if a.appearanceFor(pl.ID).Picture != "" {
			a.toast = l10n.T("Your local cover stays visible until you select Use original picture in Vynero.")
		}
	} else if invite {
		a.toast = l10n.T("In the Spotify app, choose ⋯ → Invite collaborators to create an invite link.")
	} else {
		a.toast = l10n.T("In Spotify, choose ⋯ → Make private or Make public. Removing from profile is a separate setting.")
	}
}

// The existing owner-filtered library refresh runs on focus and periodically.
// Carry a genuinely changed cover into already-open playlist pages without
// touching the queue, names or tracks. Keep a higher-resolution rendition of
// the same image, and never replace good detail with an absent cover.
func (a *app) syncOwnedPlaylistCovers(uid string, incoming []spotify.Playlist) {
	for _, summary := range incoming {
		if summary.Owner != uid || summary.CoverURL == "" {
			continue
		}
		detail := a.playlists[summary.ID]
		if detail == nil || (detail.Owner != "" && detail.Owner != uid) || !validFolderPlaylist(summary.ID) {
			continue
		}
		if spotify.Sized(detail.CoverURL, 640) == spotify.Sized(summary.CoverURL, 640) {
			continue
		}
		detail.CoverURL = summary.CoverURL
	}
}
