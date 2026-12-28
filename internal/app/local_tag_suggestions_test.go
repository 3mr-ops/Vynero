package app

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"vinyl/internal/l10n"
	"vinyl/internal/localmeta"
)

func TestLocalTagIndex(t *testing.T) {
	idx := buildLocalTagIndex(func(visit func(localmeta.Details)) {
		visit(localmeta.Details{Artist: "Destroy Lonely", FeaturedArtists: []string{"AC/DC"}, AlbumArtist: "Tyler, The Creator", Album: "Destination Unknown", Label: "Destination Records", Producer: "Echo Smith", Credits: []localmeta.Credit{{Role: "Strings", Name: "Echo Jones"}}})
		visit(localmeta.Details{Artist: "destroy lonely", Composer: "Echo Smith", Album: "Destination Unknown", Genre: "Ambient", Performer: "فيروز"})
		for i := range 10 {
			visit(localmeta.Details{Artist: fmt.Sprintf("Band %02d", i)})
		}
	})
	for _, c := range []struct {
		label, query string
		want         []string
	}{
		{"Artist", "dEsT", []string{"Destroy Lonely"}}, {"Album artist", "Ty", []string{"Tyler, The Creator"}},
		{"Artist", "AC/", []string{"AC/DC"}}, {"Artist", "Guest / des", []string{"Guest / Destroy Lonely"}}, {"Artist", "Guest / ", nil},
		{"Artist", "Destroy Lonely / des", nil}, {"Artist", "Destroy Lonely", nil}, {"Title", "Dest", nil}, {"Artist", "", nil},
		{"Album", "Dest", []string{"Destination Unknown"}}, {"Producer", "Echo", []string{"Echo Jones", "Echo Smith"}},
		{"Name", "فير", []string{"فيروز"}}, {"Name", "AC", []string{"AC/DC"}}, {"Label", "Des", []string{"Destination Records"}},
		{"Role", "Str", []string{"Strings"}}, {"Genre", "Am", []string{"Ambient"}}, {"Artist", "Echo", nil}, {"Artist", "Never imported", nil},
		{"Artist", "Band", []string{"Band 00", "Band 01", "Band 02", "Band 03", "Band 04", "Band 05"}},
	} {
		got := idx.matches(localTagField(c.label), c.query, 300)
		if !slices.Equal(got, c.want) {
			t.Errorf("%s:%q got %q; want %q", c.label, c.query, got, c.want)
		}
	}
	if got := idx.matches(localPersonTags, "فير", 5); !slices.Equal(got, []string{"فيروز"}) {
		t.Errorf("unicode tag under five character limit: %q", got)
	}
	if got := idx.matches(localArtistTags, "Des", 4); len(got) != 0 {
		t.Errorf("overlong: %q", got)
	}
}

func TestLocalTagDetailsUI(t *testing.T) {
	for _, lang := range []string{"en", "ar"} {
		t.Run(lang, func(t *testing.T) {
			testLanguage(t, lang)
			a := newTestApp()
			a.settings = defaultSettings()
			first := localmeta.Details{Title: "Sample", Credits: []localmeta.Credit{{Role: "Writer", Name: "Original"}}}
			a.localFiles.songs = []localSong{
				{id: 1, path: "song-one.wav", name: "Sample", meta: localmeta.Track{Key: "one", Details: first}},
				{id: 2, path: "song-two.wav", name: "Other", meta: localmeta.Track{Key: "two", Details: localmeta.Details{Title: "Other", Artist: "Destroy Lonely", FeaturedArtists: []string{"فيروز"}, Album: "Demo Album"}}},
			}
			a.openLocalDetails("local:1")
			v := ui.NewTester(a.localDetailsDialog, 900, 850)
			if lang == "ar" {
				v.SetDirection(ui.RightToLeft)
			}
			v.SetPreferences(ui.Preferences{ReduceMotion: true})
			v.Frame()
			v.Advance(time.Second)
			v.Frame()
			focus := func(label string) {
				t.Helper()
				f, ok := v.AccessByRole(ui.RoleComboBox, l10n.T(label))
				if !ok || f.Bounds.W == 0 || f.Bounds.H == 0 {
					t.Fatalf("missing input %s: %+v", label, f)
				}
				v.ClickAt(f.Bounds.X+f.Bounds.W*.5, f.Bounds.Y+f.Bounds.H*.5)
			}
			prefix, want := "Dest", "Destroy Lonely"
			if lang == "ar" {
				prefix, want = "فير", "فيروز"
			}
			focus("Artist")
			v.Type(prefix)
			v.Frame()
			if !v.HasText(want) || a.localDetails.draft.Artist != prefix {
				t.Fatalf("typed %q, draft %q, options %q", prefix, a.localDetails.draft.Artist, v.Texts())
			}
			v.Key(0, ui.KeyEnter)
			if a.localDetails.draft.Artist != prefix {
				t.Fatal("unselected option silently accepted")
			}
			v.Key(ui.Cmd, ui.KeyA)
			v.Type(prefix)
			v.Frame()
			v.Key(0, ui.KeyDown)
			v.Key(0, ui.KeyEnter)
			if a.localDetails.draft.Artist != want {
				t.Fatalf("keyboard picked %q, want %q", a.localDetails.draft.Artist, want)
			}
			focus("Album")
			v.Type("Dem")
			v.Frame()
			if err := v.Click("Demo Album"); err != nil {
				t.Fatal(err)
			}
			if a.localDetails.draft.Album != "Demo Album" {
				t.Errorf("click picked %q", a.localDetails.draft.Album)
			}
			// A track finishes reading after the editor opens, or its saved
			// metadata changes. No need to close the editor and open it again.
			song := a.localFiles.songs[1]
			m := song.meta
			m.Details.Artist = "Late Artist"
			a.applyLocalDetails(song.id, song.path, m, nil)
			v.Advance(time.Second)
			v.Frame()
			focus("Artist")
			v.Key(ui.Cmd, ui.KeyA)
			v.Type("Late")
			v.Frame()
			if !v.HasText("Late Artist") {
				t.Fatal("did not refresh tags as new local metadata arrived")
			}
			a.localDetails.draft.Credits[0].Name = "Draft name"
			if a.localFiles.songs[0].meta.Credits[0].Name != "Original" || a.localFiles.songs[0].meta.Artist != "" {
				t.Fatal("unsaved edits mutated the local library")
			}
			a.localDetails.open = false
			v.Frame()
			if a.localDetails.tags != nil || a.localDetails.tagQueries != nil {
				t.Error("suggestion cache held after editor closed")
			}
		})
	}
}
