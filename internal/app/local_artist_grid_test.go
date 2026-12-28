package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"vinyl/internal/l10n"
	"vinyl/internal/localmeta"
)

func TestLocalArtistGridAndIcon(t *testing.T) {
	for _, lang := range []string{"en", "ar"} {
		t.Run(lang, func(t *testing.T) {
			testLanguage(t, lang)
			oldCross := crossfadeHere
			crossfadeHere = true
			t.Cleanup(func() { crossfadeHere = oldCross })
			a := newTestApp()
			a.settings = defaultSettings()
			a.settings.path = filepath.Join(t.TempDir(), "profile", "settings.json")
			a.settings.OnboardingTourCompleted = true
			a.localFiles.catalog.loaded = true
			a.localFiles.songs = []localSong{
				{id: 1, path: filepath.Join(t.TempDir(), "a.wav"), name: "First", meta: localmeta.Track{Details: localmeta.Details{Title: "First", Artist: "Sample Artist"}}},
				{id: 2, path: filepath.Join(t.TempDir(), "b.wav"), name: "Second", meta: localmeta.Track{Details: localmeta.Details{Title: "Second", Artist: "Other Artist"}}},
			}
			a.localFiles.revision++
			a.route = route{page: pageLocalFiles, section: localArtistsTab}
			id := localArtistGroupID("Sample Artist")
			other := localArtistGroupID("Other Artist")
			key := localArtistIconKey(id)
			if key == "" || key == appearanceKey("listener", "spotify:artist:sample") || localArtistIconKey("spotify:artist:sample") != "" {
				t.Fatal("local and provider icon identities not isolated")
			}
			choice := appearanceTestImage(t)
			oldPicker := requestAppearancePicture
			t.Cleanup(func() { requestAppearancePicture = oldPicker })
			requestAppearancePicture = func(_ *app, got func([]byte, *ui.Bitmap, error)) {
				b, e := normalizeChosenPicture(choice)
				if e != nil {
					t.Fatal(e)
				}
				thumb, _, e := decodeArt(b, 160)
				got(b, thumb, e)
			}
			v := ui.NewTester(a.view, 1400, 950)
			if lang == "ar" {
				v.SetDirection(ui.RightToLeft)
			}
			v.SetPreferences(ui.Preferences{ReduceMotion: true})
			v.Frame()
			r, ok := v.Find("Sample Artist")
			o, otherOK := v.Find("Other Artist")
			if !ok || !otherOK || r.Y != o.Y || r.X == o.X {
				t.Fatalf("artists not in same grid row: %v %v", r, o)
			}
			click(t, v, "Sample Artist")
			if a.route.section != id {
				t.Fatal("artist grid navigation failed")
			}
			click(t, v, l10n.T("Library options"))
			click(t, v, l10n.T("Customize artist icon"))
			g := a.localPageList()
			source := a.localArtistIcon(g)
			if !strings.HasPrefix(source, appearancePrefix) || a.localArtistIcon(a.localGroups()[other]) != "" {
				t.Fatal("custom icon leaked or did not replace fallback")
			}
			index, err := readAppearanceIndex(appearanceDir(a.settings.path))
			if err != nil || index[key].Picture == "" || index[key] != a.settings.appearances[key] {
				t.Fatalf("not persisted: %v / %+v", err, index[key])
			}
			raw, _ := os.ReadFile(filepath.Join(appearanceDir(a.settings.path), "index.json"))
			if strings.Contains(string(raw), choice) {
				t.Fatal("source filename was persisted")
			}
			a.settings.appearances = index
			click(t, v, l10n.T("Library options"))
			click(t, v, l10n.T("Reset artist icon"))
			if a.localArtistIcon(g) != g.artwork || a.settings.appearances[key].Picture != "" {
				t.Fatal("reset failed")
			}
			click(t, v, l10n.T("Local artists"))
			saveTestFrame(t, v, "local-artist-grid-"+lang+".png")
		})
	}
}
