package app

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
	"vinyl/internal/l10n"
	"vinyl/internal/localmeta"
	"vinyl/internal/spotify"
)

func localSearchFixture() *app {
	a := newTestApp()
	a.settings = defaultSettings()
	q := &a.localFiles
	q.catalog.loaded = true
	q.songs = []localSong{
		{id: 1, path: "fixture/a.wav", name: "a", meta: localmeta.Track{Details: localmeta.Details{Title: "Café Walk", Artist: "Nova", Album: "Everywhere", Genre: "House", Year: "2022", FeaturedArtists: []string{"مَـرْيَم"}, Credits: []localmeta.Credit{{Role: "Mastering", Name: "Edith Hall"}}}}},
		{id: 2, path: "fixture/b.wav", name: "b", meta: localmeta.Track{Details: localmeta.Details{Title: "Before Dawn", Artist: "Nova", Album: "Days"}}},
		{id: 3, path: "fixture/needle.flac", name: "needle", meta: localmeta.Track{Details: localmeta.Details{Title: "!!!", Artist: "Téa", Album: "Days"}}},
	}
	a.open(route{page: pageLocalFiles})
	return a
}

// Typing a featured artist in the actual Songs view narrows the rows immediately;
// clearing restores the whole library and neither action changes the independent player.
func TestLocalSearchEntryUI(t *testing.T) {
	for _, lang := range []string{"en", "ar"} {
		t.Run(lang, func(t *testing.T) {
			testLanguage(t, lang)
			a := localSearchFixture()
			a.pl.Cue([]spotify.Track{{ID: "queued", Name: "Do not change"}})
			width := 1300
			if lang == "ar" {
				width = 650
			}
			v := ui.NewTester(a.view, width, 850)
			if lang == "ar" {
				v.SetDirection(ui.RightToLeft)
			}
			v.Frame()
			click(t, v, l10n.T("Search local library"))
			v.Type("مريم")
			v.Frame()
			if _, ok := v.Find("Café Walk"); !ok {
				t.Fatal("featured artist result missing")
			}
			if _, ok := v.Find("Before Dawn"); ok {
				t.Fatal("nonmatching row remained visible")
			}
			v.Type("other")
			v.Frame()
			if !v.HasText(l10n.T("No matching local songs.")) {
				t.Fatal("no recovery hint after unsuccessful search")
			}
			click(t, v, l10n.T("Clear local search"))
			if _, ok := v.Find("Before Dawn"); !ok || a.localSearchActive() {
				t.Fatal("clearing didn't restore rows")
			}
			if cur := a.pl.Current(); cur == nil || cur.ID != "queued" || a.localFiles.active {
				t.Fatal("search changed active player")
			}
		})
	}
}

// Search follows edits and sort changes, works across multiple metadata fields
// and keeps the underlying collection indices intact even when matches are empty.
func TestLocalSearchMetadataAndOrder(t *testing.T) {
	a := localSearchFixture()
	q := &a.localFiles
	s := &q.catalog.search
	q.catalog.sort = "title"
	orig := slices.Clone(a.localViewIndexes(nil))
	for query, want := range map[string][]int{"ÉditH house": {0}, "cafe 2022": {0}, "everywhere nova": {0}, "needle flac": {2}, "!!!": {2}, "no match": {}, "nova": {1, 0}, "مــريم": {0}} {
		s.query = query
		if got := a.localSearchSongs(nil); !slices.Equal(got, want) {
			t.Fatalf("%q: got %v want %v", query, got, want)
		}
	}
	s.query = "nova"
	q.catalog.sort = ""
	if got := a.localSearchSongs(nil); !slices.Equal(got, []int{0, 1}) {
		t.Fatal("stale sort", got)
	}
	x := q.songs[0].meta
	x.Artist = "Changed"
	a.applyLocalDetails(1, q.songs[0].path, x, nil)
	if got := a.localSearchSongs(nil); !slices.Equal(got, []int{1}) {
		t.Fatal("stale edited tags", got)
	}
	q.catalog.sort = "title"
	a.clearLocalSearch()
	if got := a.localSearchSongs(nil); !slices.Equal(got, orig) {
		t.Fatal("search changed collection", got)
	}
}

// Matching uses the displayed group name/album artist and respects tab boundaries.
func TestLocalSearchCollectionNames(t *testing.T) {
	a := localSearchFixture()
	a.localGroups()
	q := &a.localFiles
	q.catalog.search.query = "مريم"
	a.route.section = localArtistsTab
	if g := a.localSearchGroups(q.catalog.artists); len(g) != 1 || g[0].ID != localArtistGroupID("مَـرْيَم") {
		t.Fatal("featured artist group missing", g)
	}
	q.catalog.search.query = "nova"
	a.route.section = localAlbumsTab
	if g := a.localSearchGroups(q.catalog.albums); len(g) != 2 {
		t.Fatal("album artist matches missing", g)
	}
	a.route.section = localPlaylistsTab
	lists := []*localPlaylist{{ID: "one", Name: "Nova's late set"}, {ID: "two", Name: "Morning"}}
	if g := a.localSearchGroups(lists); len(g) != 1 || g[0] != lists[0] {
		t.Fatal("incorrect playlist matches", g)
	}
}
