package app

import (
	"github.com/egoist/mygo/ui"
	"slices"
	"testing"
	"time"
	"vinyl/internal/l10n"
	"vinyl/internal/localmeta"
)

// Adding, choosing and removing a featured artist edits the draft, not the
// existing local artist or another track; the same controls work in RTL.
func TestLocalFeaturedArtistEditingUI(t *testing.T) {
	for _, lang := range []string{"en", "ar"} {
		t.Run(lang, func(t *testing.T) {
			testLanguage(t, lang)
			a := newTestApp()
			a.settings = defaultSettings()
			a.localFiles.songs = []localSong{
				{id: 1, path: "song.wav", meta: localmeta.Track{Key: "one", Details: localmeta.Details{Artist: "Main & Co.", Credits: []localmeta.Credit{{Role: "Writer", Name: "Other"}}}}},
				{id: 2, path: "other.wav", meta: localmeta.Track{Details: localmeta.Details{Artist: "Primary", FeaturedArtists: []string{"Guest & Friends", "فيروز"}}}},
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
			click(t, v, l10n.T("Add featured artist"))
			f, ok := v.AccessByRole(ui.RoleComboBox, l10n.T("Featured artist"))
			if !ok || f.Bounds.H == 0 {
				t.Fatal("missing featured input")
			}
			v.ClickAt(f.Bounds.X+f.Bounds.W/2, f.Bounds.Y+f.Bounds.H/2)
			prefix, want := "Gue", "Guest & Friends"
			if lang == "ar" {
				prefix, want = "فير", "فيروز"
			}
			v.Type(prefix)
			v.Frame()
			v.Key(0, ui.KeyDown)
			v.Key(0, ui.KeyEnter)
			v.Frame()
			if d := a.localDetails.draft; d.Artist != "Main & Co." || !slices.Equal(d.FeaturedArtists, []string{want}) {
				t.Fatal(d)
			}
			click(t, v, l10n.T("Add featured artist"))
			if len(a.localDetails.draft.FeaturedArtists) != 2 {
				t.Fatal("cannot credit multiple guests")
			}
			f, ok = v.AccessByRole(ui.RoleButton, l10n.T("Remove featured artist")+" "+want)
			if !ok {
				t.Fatal("no individually addressable removal")
			}
			v.ClickAt(f.Bounds.X+f.Bounds.W/2, f.Bounds.Y+f.Bounds.H/2)
			v.Frame()
			if d := a.localDetails.draft; d.Artist != "Main & Co." || !slices.Equal(d.FeaturedArtists, []string{""}) {
				t.Fatalf("removed wrong name: %v", d)
			}
			if len(a.localFiles.songs[0].meta.FeaturedArtists) != 0 {
				t.Fatal("unsaved featured artist change leaked")
			}
		})
	}
}

// The same performer gets one local artist page across featured and primary
// appearances; display, links, metadata edits and scope must agree.
func TestLocalFeaturedArtistBrowsingAndRefresh(t *testing.T) {
	a := newTestApp()
	q := &a.localFiles
	q.songs = []localSong{
		{id: 1, path: "one.wav", meta: localmeta.Track{Details: localmeta.Details{Artist: "Earth, Wind & Fire", FeaturedArtists: []string{"ضيف", "AC/DC"}}}},
		{id: 2, path: "two.wav", meta: localmeta.Track{Details: localmeta.Details{Artist: "ضيف", FeaturedArtists: []string{"Another Artist"}}}},
		{id: 3, path: "three.wav", meta: localmeta.Track{Details: localmeta.Details{Artist: "Other / Literal", Producer: "ضيف"}}},
	}
	tr := a.localTrack(q.songs[0])
	if len(tr.Artists) != 3 || tr.ArtistNames() != "Earth, Wind & Fire, ضيف, AC/DC" {
		t.Fatalf("playing track shows %q", tr.ArtistNames())
	}
	if tr.Artists[1].ID != a.localTrack(q.songs[1]).Artists[0].ID {
		t.Fatal("shared artist has multiple pages")
	}
	if !a.localRoute(route{artist: tr.Artists[1].ID}) || a.route.page != pageLocalFiles || len(a.localPageList().Paths) != 2 || !slices.Equal(a.localPageList().Paths, []string{"one.wav", "two.wav"}) {
		t.Fatalf("wrong guest artist page %v", a.localPageList())
	}
	if g := a.localGroups()[localArtistGroupID("Other / Literal")]; g == nil || len(g.Paths) != 1 {
		t.Fatal("legacy artist split")
	}
	s := q.songs[0]
	m := s.meta
	m.FeaturedArtists = []string{"AC/DC"}
	a.applyLocalDetails(s.id, s.path, m, nil)
	if !slices.Equal(a.localPageList().Paths, []string{"two.wav"}) {
		t.Fatal("removed credit still in featured page")
	}
	if g := a.localGroups()[localArtistGroupID("AC/DC")]; g == nil || len(g.Paths) != 1 {
		t.Fatal("unrelated guest lost")
	}
}
