package app

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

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
			a.settings.Appearance = "dark"
			callbacks := make(chan func(), 64)
			a.art.post = func(f func()) { callbacks <- f }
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
			click(t, v, l10n.T("Local artists"))
			ready := false
			deadline := time.Now().Add(4 * time.Second)
			for !ready && time.Now().Before(deadline) {
				v.Frame()
				select {
				case f := <-callbacks:
					f()
				case <-time.After(5 * time.Millisecond):
				}
				for k, art := range a.art.art {
					suffix := strings.TrimPrefix(k, source+"#")
					px, _ := strconv.Atoi(suffix)
					if strings.HasPrefix(k, source+"#") && px > 128 && art.bmp != nil && !art.failed {
						ready = true
						break
					}
				}
			}
			if !ready {
				t.Fatal("custom artwork not loaded by artist grid")
			}
			v.Advance(500 * time.Millisecond)
			v.Frame()
			saveTestFrame(t, v, "local-artist-grid-custom-"+lang+".png")
			click(t, v, "Sample Artist")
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

func TestLocalPlaylistCoverGrid(t *testing.T) {
	testLanguage(t, "en")
	oldCross := crossfadeHere
	crossfadeHere = true
	t.Cleanup(func() { crossfadeHere = oldCross })
	a := newTestApp()
	a.settings = defaultSettings()
	callbacks := make(chan func(), 64)
	a.art.post = func(f func()) { callbacks <- f }
	a.settings.path = filepath.Join(t.TempDir(), "profile", "settings.json")
	a.settings.OnboardingTourCompleted = true
	a.localFiles.catalog.loaded = true
	p := filepath.Join(t.TempDir(), "track.wav")
	a.localFiles.songs = []localSong{{id: 1, path: p, name: "Track", artSource: "localmeta-art:1:123"}}
	a.localFiles.revision++
	l := a.createLocalPlaylist("Local Mix", p)
	if l == nil || a.localCollectionArt(l) != "localmeta-art:1:123" {
		t.Fatal("missing default playlist cover")
	}
	id := l.ID
	if a.createLocalPlaylist("Night drive", "") == nil {
		t.Fatal("second playlist missing")
	}
	l = a.localFiles.localList(id)
	a.route = route{page: pageLocalFiles, section: localPlaylistsTab}
	key := localPlaylistIconKey(id)
	if key == "" || key == localArtistIconKey(id) || localPlaylistIconKey("spotify:playlist:foo") != "" {
		t.Fatal("bad local playlist key")
	}
	chosen := appearanceTestImage(t)
	oldPicker := requestAppearancePicture
	t.Cleanup(func() { requestAppearancePicture = oldPicker })
	requestAppearancePicture = func(_ *app, got func([]byte, *ui.Bitmap, error)) {
		b, err := normalizeChosenPicture(chosen)
		got(b, nil, err)
	}
	v := ui.NewTester(a.view, 1250, 850)
	v.SetPreferences(ui.Preferences{ReduceMotion: true})
	v.Frame()
	click(t, v, "Local Mix")
	if a.route.section != id {
		t.Fatal("playlist grid navigation failed")
	}
	click(t, v, "Library options")
	click(t, v, "Customize playlist cover")
	if !strings.HasPrefix(a.localCollectionArt(l), appearancePrefix) {
		t.Fatal("playlist cover not customized")
	}
	index, err := readAppearanceIndex(appearanceDir(a.settings.path))
	if err != nil || index[key].Picture == "" {
		t.Fatalf("cover not persisted %v", err)
	}
	source := a.localCollectionArt(l)
	click(t, v, "Local playlists")
	ready := false
	deadline := time.Now().Add(4 * time.Second)
	for !ready && time.Now().Before(deadline) {
		v.Frame()
		select {
		case f := <-callbacks:
			f()
		case <-time.After(5 * time.Millisecond):
		}
		for k, art := range a.art.art {
			suffix := strings.TrimPrefix(k, source+"#")
			px, _ := strconv.Atoi(suffix)
			if strings.HasPrefix(k, source+"#") && px > 128 && art.bmp != nil && !art.failed {
				ready = true
				break
			}
		}
	}
	if !ready {
		t.Fatal("playlist grid did not load selected artwork")
	}
	v.Advance(500 * time.Millisecond)
	v.Frame()
	saveTestFrame(t, v, "local-playlist-grid-custom-en.png")
	click(t, v, "Local Mix")
	click(t, v, "Library options")
	click(t, v, "Reset playlist cover")
	if a.localCollectionArt(l) != "localmeta-art:1:123" {
		t.Fatal("reset did not restore embedded cover")
	}
}
