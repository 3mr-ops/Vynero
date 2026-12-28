package app

import (
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"
	"vinyl/internal/l10n"
)

// Transient, device-only browsing state. Search never feeds the provider,
// writes a tag or changes the playback snapshot.
type localLibrarySearch struct {
	query, parsed                 string
	terms                         []string
	literal                       bool
	docs                          []string
	docRev                        uint64
	songHit                       []int
	songQuery, songView, songSort string
	songRev                       uint64
	groupHit                      []*localPlaylist
	groupQuery, groupView         string
	groupRev                      uint64
}

func (a *app) localSearchActive() bool {
	return strings.TrimSpace(a.localFiles.catalog.search.query) != ""
}
func (a *app) clearLocalSearch() { a.localFiles.catalog.search.query = "" }

func (a *app) localSearchField(c *ui.Context, ownRow bool) {
	s := &a.localFiles.catalog.search
	r := ui.Row(c.Key("local-search")).AlignItems(ui.Center).Gap(3)
	if ownRow {
		r.FillWidth().Margin(4, 0, 3, 0)
	} else {
		r.Width(210)
	}
	r.Children(func() {
		in := ui.TextInput(c.Key("input"), &s.query).Label(l10n.T("Search local library")).Placeholder(l10n.T("Search this view")).MaxLength(160).Grow(1).MinWidth(0).Height(31)
		a.localSearchSkin(c, in)
		if s.query != "" && iconButton(c.Key("clear"), iconX, 14, a.pal.muted, l10n.T("Clear local search")).Size(27, 27).Clicked() {
			a.clearLocalSearch()
			in.Focus()
		}
	})
}

func localSearchFold(text string) string { return searchText(strings.ReplaceAll(text, "ـ", "")) }

func (s *localLibrarySearch) compile() {
	if s.parsed == s.query {
		return
	}
	s.parsed = s.query
	s.terms = strings.Fields(localSearchFold(s.query))
	s.literal = len(s.terms) == 0 && strings.TrimSpace(s.query) != ""
	if s.literal {
		s.terms = []string{strings.TrimSpace(s.query)}
	}
}

// Index both a folded representation (Arabic diacritics, accents and case)
// and literal punctuation so a track whose title is just a symbol is findable.
func localSearchDoc(text string) string { return localSearchFold(text) + "\x00" + text }
func (s *localLibrarySearch) matches(doc string) bool {
	folded, raw, _ := strings.Cut(doc, "\x00")
	if s.literal {
		return strings.Contains(raw, s.terms[0])
	}
	for _, term := range s.terms {
		if !strings.Contains(folded, term) {
			return false
		}
	}
	return true
}
func localSearchSongDoc(s localSong) string {
	d := &s.meta.Details
	fields := []string{s.name, filepath.Base(s.path), d.Title, d.Artist, d.AlbumArtist, d.Album, d.Genre, d.Year, d.TrackNumber, d.DiscNumber, d.Composer, d.Lyricist, d.Songwriter, d.Producer, d.Performer, d.Label, d.Copyright, s.meta.Format}
	fields = append(fields, d.FeaturedArtists...)
	for _, c := range d.Credits {
		fields = append(fields, c.Role, c.Name)
	}
	return localSearchDoc(strings.Join(fields, " "))
}

// This filtered index is only for drawing rows. Play still uses the selected
// song's original index and collection, not an ephemeral search result queue.
func (a *app) localSearchSongs(list *localPlaylist) []int {
	view := a.localViewIndexes(list)
	if !a.localSearchActive() {
		return view
	}
	q := &a.localFiles
	s := &q.catalog.search
	s.compile()
	id := ""
	if list != nil {
		id = list.ID
	}
	if s.songHit != nil && s.songQuery == s.query && s.songRev == q.revision && s.songSort == q.catalog.sort && s.songView == id {
		return s.songHit
	}
	if s.docRev != q.revision || len(s.docs) != len(q.songs) {
		s.docs = make([]string, len(q.songs))
		for i := range q.songs {
			s.docs[i] = localSearchSongDoc(q.songs[i])
		}
		s.docRev = q.revision
	}
	s.songHit = s.songHit[:0]
	if s.songHit == nil {
		s.songHit = make([]int, 0, len(view))
	}
	for _, i := range view {
		if s.matches(s.docs[i]) {
			s.songHit = append(s.songHit, i)
		}
	}
	s.songQuery, s.songRev, s.songSort, s.songView = s.query, q.revision, q.catalog.sort, id
	return s.songHit
}

func (a *app) localSearchGroups(groups []*localPlaylist) []*localPlaylist {
	if !a.localSearchActive() {
		return groups
	}
	q := &a.localFiles
	s := &q.catalog.search
	s.compile()
	if s.groupHit != nil && s.groupQuery == s.query && s.groupRev == q.revision && s.groupView == a.route.section {
		return s.groupHit
	}
	s.groupHit = s.groupHit[:0]
	if s.groupHit == nil {
		s.groupHit = make([]*localPlaylist, 0, len(groups))
	}
	for _, g := range groups {
		if s.matches(localSearchDoc(g.Name + " " + g.artistName)) {
			s.groupHit = append(s.groupHit, g)
		}
	}
	s.groupQuery, s.groupRev, s.groupView = s.query, q.revision, a.route.section
	return s.groupHit
}
