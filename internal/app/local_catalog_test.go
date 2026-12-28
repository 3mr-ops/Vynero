package app

import (
	"github.com/egoist/mygo/ui"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
	"vinyl/internal/localmeta"
	"vinyl/internal/player"
	"vinyl/internal/spotify"
)

func runLocalImportResult(t *testing.T, updates <-chan func(), v *ui.Tester) {
	t.Helper()
	select {
	case fn := <-updates:
		fn()
		v.Frame()
	case <-time.After(5 * time.Second):
		t.Fatal("folder scan did not finish")
	}
}

// Selecting a folder in the real local library flows into artist/album browsing, saved playlists and scoped playback.
func TestLocalCatalogLibraryEntryUI(t *testing.T) {
	testLanguage(t, "en")
	prev := crossfadeHere
	crossfadeHere = true
	defer func() { crossfadeHere = prev }()
	a := newTestApp()
	a.settings = defaultSettings()
	tmp := t.TempDir()
	root := filepath.Join(tmp, "music")
	nested := filepath.Join(root, "nested")
	if err := os.MkdirAll(nested, 0700); err != nil {
		t.Fatal(err)
	}
	a.settings.path = filepath.Join(tmp, "profile", "settings.json")
	paths := []string{filepath.Join(root, "alpha.wav"), filepath.Join(nested, "bravo.WAV"), filepath.Join(root, "charlie.wav")}
	for _, p := range append(slices.Clone(paths), filepath.Join(root, "ignore.txt")) {
		if err := os.WriteFile(p, fixturePreviewWAV(1), 0600); err != nil {
			t.Fatal(err)
		}
	}
	q := &a.localFiles
	defer q.close()
	q.catalog.chooseFolder = func(_ *app, got func([]string, error)) { got([]string{root}, nil) }
	f := &localFixtureTransport{files: map[int]*os.File{}, clips: map[int][]byte{}}
	q.newTransport = func(func(player.LocalDeckEvent)) (localTransport, error) { return f, nil }
	updates := make(chan func(), 4)
	q.post = func(fn func()) { updates <- fn }
	a.pl.Cue([]spotify.Track{{ID: "provider-fixture", Name: "Previously queued"}})
	v := ui.NewTester(a.view, 1500, 1000)
	v.Frame()
	click(t, v, "Local files")
	click(t, v, "Add music")
	click(t, v, "Add music folder")
	runLocalImportResult(t, updates, v)
	if len(q.songs) != 3 {
		t.Fatalf("imported %d", len(q.songs))
	}
	click(t, v, "Add music")
	click(t, v, "Add music folder")
	runLocalImportResult(t, updates, v)
	if len(q.songs) != 3 || len(f.files) != 0 {
		t.Fatal("import opened or duplicated tracks")
	}
	for i := range q.songs {
		s := q.songs[i]
		d := localmeta.Details{Title: s.name, Artist: "Sample Artist", Album: "Demo Album"}
		if s.name == "charlie" {
			d.Artist = "Other"
			d.Album = "Other Album"
		} else if s.name == "bravo" {
			d.Artist = " sample ARTIST "
		}
		a.applyLocalDetails(s.id, s.path, localmeta.Track{Details: d}, nil)
	}
	v.Frame()
	click(t, v, "Local artists")
	click(t, v, "Sample Artist")
	g := a.localPageList()
	if g == nil || len(g.Paths) != 2 {
		t.Fatalf("artist page: %+v", g)
	}
	if _, ok := v.Find("charlie"); ok {
		t.Fatal("unrelated track in artist view")
	}
	click(t, v, "Play songs")
	if q.limit() != 2 || a.playbackPlayer().Current() == nil || len(a.playbackPlayer().Queue()) != 2 || a.pl.Current().ID != "provider-fixture" {
		t.Fatalf("artist play escaped the local scope: %d", q.limit())
	}
	click(t, v, "Local albums")
	click(t, v, "Demo Album")
	if g := a.localPageList(); g == nil || len(g.Paths) != 2 {
		t.Fatal("album page does not group both local tracks")
	}
	click(t, v, "Local playlists")
	click(t, v, "New local playlist")
	if q.catalog.dialog != "new" {
		t.Fatal("missing playlist dialog")
	}
	q.catalog.draft = "Practice"
	v.Frame()
	click(t, v, "Save playlist")
	list := q.localList(a.route.section)
	if list == nil || list.Name != "Practice" {
		t.Fatal("playlist not created via UI")
	}
	for _, name := range []string{"bravo", "charlie"} {
		sw, ok := v.AccessByRole(ui.RoleSwitch, name)
		if !ok {
			t.Fatalf("no membership switch for %s", name)
		}
		v.ClickAt(sw.Bounds.X+sw.Bounds.W/2, sw.Bounds.Y+sw.Bounds.H/2)
		v.Frame()
	}
	if len(list.Paths) != 2 {
		t.Fatalf("membership %+v", list.Paths)
	}
	click(t, v, "Library options")
	click(t, v, "Edit playlist songs")
	click(t, v, "Play playlist")
	if q.limit() != 2 || len(a.playbackPlayer().Queue()) != 2 {
		t.Fatal("playlist playback includes other songs")
	}
	// Sorting one view changes browse order, never the active queue.
	click(t, v, "Sort local songs")
	click(t, v, "Artist name")
	view := a.localViewIndexes(list)
	if q.songs[view[0]].name != "charlie" || a.playbackPlayer().Current().Name != "bravo" {
		t.Fatalf("sorting interfered with playback: indices=%v order=%v current=%s sort=%s", view, q.songs, a.playbackPlayer().Current().Name, q.catalog.sort)
	}
	click(t, v, "Shuffle playlist")
	if !q.shuffle || q.limit() != 2 {
		t.Fatal("shuffle must stay inside the local playlist")
	}
	click(t, v, "Library options")
	click(t, v, "Rename playlist")
	q.catalog.draft = "Offline mix"
	v.Frame()
	click(t, v, "Save playlist")
	if list.Name != "Offline mix" {
		t.Fatal(list.Name)
	}
	// Same profile, not a second app: folder paths, membership and sort survive reopen.
	b := newTestApp()
	b.settings = a.settings
	b.restoreLocalCatalog()
	saved := b.localFiles.localList(list.ID)
	if saved == nil || saved.Name != "Offline mix" || len(saved.Paths) != 2 || len(b.localFiles.songs) != 3 || b.localFiles.catalog.sort != "artist" {
		t.Fatalf("reopened catalog: %+v", saved)
	}
	click(t, v, "Library options")
	click(t, v, "Edit playlist songs")
	sw, ok := v.AccessByRole(ui.RoleSwitch, "bravo")
	if !ok {
		t.Fatal("edit missing")
	}
	v.ClickAt(sw.Bounds.X+sw.Bounds.W/2, sw.Bounds.Y+sw.Bounds.H/2)
	v.Frame()
	if len(list.Paths) != 1 || q.limit() != 2 {
		t.Fatal("editing playlist interrupted the playing snapshot")
	}
	click(t, v, "Library options")
	click(t, v, "Delete playlist")
	click(t, v, "Confirm delete")
	if len(q.catalog.lists) != 0 || len(q.songs) != 3 {
		t.Fatal("deletion removed songs")
	}
	for _, p := range paths {
		if _, err := os.Stat(p); err != nil {
			t.Fatal(err)
		}
	}
}

// A folder selection never follows links or exceeds the available library slots.
func TestLocalFolderScanBoundsAndLinks(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "chosen")
	outside := filepath.Join(base, "outside")
	for _, p := range []string{root, outside} {
		if err := os.Mkdir(p, 0700); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range []string{filepath.Join(root, "a.WAV"), filepath.Join(root, "b.flac"), filepath.Join(root, "c.mp3"), filepath.Join(outside, "external.wav")} {
		if err := os.WriteFile(p, []byte{1}, 0600); err != nil {
			t.Fatal(err)
		}
	}
	_ = os.Symlink(outside, filepath.Join(root, "link"))
	_ = os.Symlink(filepath.Join(outside, "external.wav"), filepath.Join(root, "linked.wav"))
	got, lim, err := scanLocalFolder(root, map[string]bool{}, 2)
	if err != nil || !lim || len(got) != 2 {
		t.Fatalf("%v %v %v", got, lim, err)
	}
	got, lim, err = scanLocalFolder(root, map[string]bool{}, 400)
	if err != nil || lim || len(got) != 3 {
		t.Fatalf("links crossed or incorrect songs: %v %v %v", got, lim, err)
	}
}

// A malformed or newer saved library must not be overwritten.
func TestLocalCatalogRetainsUnreadableManifest(t *testing.T) {
	a := newTestApp()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(a.catalogPath(), []byte("broken json"), 0600); err != nil {
		t.Fatal(err)
	}
	a.restoreLocalCatalog()
	a.saveLocalCatalog()
	raw, _ := os.ReadFile(a.catalogPath())
	if !a.localFiles.catalog.readFailed || string(raw) != "broken json" {
		t.Fatal("damaged catalog overwritten")
	}
}
