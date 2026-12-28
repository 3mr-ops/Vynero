package app

import (
	"cmp"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	mrand "math/rand"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"vinyl/internal/l10n"
)

const maxLocalPlaylists = 100
const maxLocalManifest = 8 << 20

type localPlaylist struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Paths      []string `json:"paths"`
	artistName string   // local album index subtitle; derived from tags, never persisted
	artwork    string   // optional local-only group header cover
}
type localCatalogFile struct {
	Version int             `json:"version"`
	Files   []string        `json:"files"`
	Lists   []localPlaylist `json:"playlists"`
	Sort    string          `json:"sort,omitempty"`
}
type localCatalog struct {
	search                     localLibrarySearch
	groups                     map[string]*localPlaylist
	artists, albums            []*localPlaylist
	groupRev                   uint64
	lists                      []localPlaylist
	sort                       string
	loaded, readFailed         bool
	artistIconPicking          bool
	coverCache                 map[string]string
	coverRevision              uint64
	dialog, draft, pendingPath string
	editing                    string
	playCount                  int // number of songs at the front of the active playback snapshot
	scoped                     bool
	playTitle                  string
	original                   []int
	registered                 map[int]bool
	cache                      []int
	cacheRev                   uint64
	cacheKey, cacheSort        string
	chooseFolder               func(*app, func([]string, error))
}

func localPathKey(path string) string {
	path = filepath.Clean(path)
	if runtime.GOOS == "windows" {
		return strings.ToLower(path)
	}
	return path
}
func (q *localQueue) localList(id string) *localPlaylist {
	for i := range q.catalog.lists {
		if q.catalog.lists[i].ID == id {
			return &q.catalog.lists[i]
		}
	}
	return nil
}
func (q *localQueue) limit() int {
	if q.catalog.scoped {
		return min(max(0, q.catalog.playCount), len(q.songs))
	}
	return len(q.songs)
}
func (a *app) catalogPath() string {
	if a.settings.path == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(a.settings.path), "local-library-v1.json")
}
func (a *app) restoreLocalCatalog() {
	q := &a.localFiles
	state := &q.catalog
	if state.loaded {
		return
	}
	state.loaded = true
	path := a.catalogPath()
	if path == "" {
		return
	}
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	if err != nil {
		state.readFailed = true
		q.notice = "Could not read the saved local library."
		return
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxLocalManifest+1))
	var doc localCatalogFile
	if err != nil || len(data) > maxLocalManifest || json.Unmarshal(data, &doc) != nil || doc.Version != 1 || len(doc.Files) > maxLocalSongs || len(doc.Lists) > maxLocalPlaylists {
		state.readFailed = true
		q.notice = "Could not read the saved local library."
		return
	}
	known := map[string]bool{}
	for _, s := range q.songs {
		known[localPathKey(s.path)] = true
	}
	for _, path := range doc.Files {
		if !localFileAllowed(path) || known[localPathKey(path)] {
			continue
		}
		known[localPathKey(path)] = true
		q.nextID++
		q.songs = append(q.songs, localSong{id: q.nextID, path: path, name: strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))})
		// Deferred until this local library opens; playback validates the file again.
		a.loadLocalMetadata(q.nextID, path)
	}
	for _, list := range doc.Lists {
		if len(list.ID) != 16 || len(list.Paths) > maxLocalSongs || len([]rune(list.Name)) > 120 || strings.TrimSpace(list.Name) == "" || q.localList(list.ID) != nil {
			continue
		}
		if _, err := hex.DecodeString(list.ID); err != nil {
			continue
		}
		seen := map[string]bool{}
		clean := make([]string, 0, len(list.Paths))
		for _, p := range list.Paths {
			key := localPathKey(p)
			if known[key] && !seen[key] {
				seen[key] = true
				clean = append(clean, p)
			}
		}
		list.Paths = clean
		state.lists = append(state.lists, list)
	}
	state.sort = doc.Sort
	if !slices.Contains(localSortIDs[:], state.sort) {
		state.sort = ""
	}
	q.revision++
	if q.current < 0 && len(q.songs) > 0 {
		q.current = 0
	}
}
func (a *app) saveLocalCatalog() {
	q := &a.localFiles
	path := a.catalogPath()
	if path == "" {
		return
	}
	if q.catalog.readFailed {
		q.notice = "Could not read the saved local library."
		return
	}
	sorted := slices.Clone(q.songs)
	slices.SortFunc(sorted, func(a, b localSong) int { return cmp.Compare(a.id, b.id) })
	doc := localCatalogFile{Version: 1, Lists: q.catalog.lists, Sort: q.catalog.sort}
	for _, s := range sorted {
		doc.Files = append(doc.Files, s.path)
	}
	data, err := json.Marshal(doc)
	if err == nil && len(data) <= maxLocalManifest {
		err = writeLocalCatalog(path, data)
	} else {
		err = errors.New("size")
	}
	if err != nil {
		q.notice = "Could not save your local library on this device."
	}
}
func writeLocalCatalog(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".local-library-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(data)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
func (a *app) createLocalPlaylist(name, path string) *localPlaylist {
	q := &a.localFiles
	a.restoreLocalCatalog()
	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > 120 || len(q.catalog.lists) >= maxLocalPlaylists {
		return nil
	}
	var id [8]byte
	if _, err := rand.Read(id[:]); err != nil {
		return nil
	}
	list := localPlaylist{ID: hex.EncodeToString(id[:]), Name: name}
	if path != "" {
		list.Paths = []string{path}
	}
	q.catalog.lists = append(q.catalog.lists, list)
	q.revision++
	a.saveLocalCatalog()
	return q.localList(list.ID)
}
func (a *app) setLocalMembership(list *localPlaylist, path string, add bool) {
	if list == nil || path == "" {
		return
	}
	key := localPathKey(path)
	idx := slices.IndexFunc(list.Paths, func(p string) bool { return localPathKey(p) == key })
	if add && idx < 0 && len(list.Paths) < maxLocalSongs {
		list.Paths = append(list.Paths, path)
	} else if !add && idx >= 0 {
		list.Paths = slices.Delete(list.Paths, idx, idx+1)
	} else {
		return
	}
	a.localFiles.revision++
	a.saveLocalCatalog()
}

var localSortIDs = [...]string{"", "artist", "title", "album", "newest"}
var localSortLabels = [...]string{"Original order", "Artist name", "Song title", "Album name", "Recently added"}

func (a *app) localViewIndexes(list *localPlaylist) []int {
	q := &a.localFiles
	st := &q.catalog
	id := ""
	if list != nil {
		id = list.ID
	}
	if st.cache != nil && st.cacheRev == q.revision && st.cacheKey == id && st.cacheSort == st.sort {
		return st.cache
	}
	out := make([]int, 0, len(q.songs))
	if list == nil {
		for i := range q.songs {
			out = append(out, i)
		}
		slices.SortFunc(out, func(i, j int) int { return cmp.Compare(q.songs[i].id, q.songs[j].id) })
	} else {
		by := make(map[string]int, len(q.songs))
		for i, s := range q.songs {
			by[localPathKey(s.path)] = i
		}
		for _, p := range list.Paths {
			if i, ok := by[localPathKey(p)]; ok {
				out = append(out, i)
			}
		}
	}
	if st.sort != "" {
		type keys struct{ a, b string }
		key := make(map[int]keys, len(out))
		for _, i := range out {
			s := q.songs[i]
			title := localLabelKey(cmp.Or(s.meta.Title, s.name))
			v := keys{title, ""}
			switch st.sort {
			case "artist":
				v = keys{localLabelKey(s.meta.Artist), title}
			case "album":
				v = keys{localLabelKey(s.meta.Album), title}
			}
			key[i] = v
		}
		slices.SortStableFunc(out, func(i, j int) int {
			if st.sort == "newest" {
				return cmp.Compare(q.songs[j].id, q.songs[i].id)
			}
			x, y := key[i], key[j]
			if x.a == "" && y.a != "" {
				return 1
			}
			if x.a != "" && y.a == "" {
				return -1
			}
			return cmp.Or(strings.Compare(x.a, y.a), strings.Compare(x.b, y.b))
		})
	}
	st.cache, st.cacheKey, st.cacheSort, st.cacheRev = out, id, st.sort, q.revision
	return out
}

// Take a snapshot of the visible list for playback. Browsing, sorting and
// editing another playlist never mutate the currently playing queue.
func (a *app) playLocalView(list *localPlaylist, selected int, shuffle bool) {
	q := &a.localFiles
	if q.mixing {
		return
	}
	view := slices.Clone(a.localViewIndexes(list))
	if len(view) == 0 {
		return
	}
	if selected < 0 {
		selected = view[0]
	}
	if !slices.Contains(view, selected) {
		return
	}
	original := make([]int, 0, len(view))
	for _, i := range view {
		original = append(original, q.songs[i].id)
	}
	if shuffle {
		mrand.Shuffle(len(view), func(i, j int) { view[i], view[j] = view[j], view[i] })
		selected = view[0]
	}
	if !a.ensureLocalRenderer() || !a.registerLocalAt(selected) {
		return
	}
	// Snapshot IDs, not indexes: metadata, sorting or removals can arrive while
	// the streaming renderer acknowledges its pause.
	ids := make([]int, len(view))
	for j, i := range view {
		ids[j] = q.songs[i].id
	}
	id := q.songs[selected].id
	title := ""
	if list != nil {
		title = list.Name
	}
	a.afterProviderPause(func() { a.startLocalSelection(ids, original, id, shuffle, title) })
}
func (a *app) startLocalSelection(ids, original []int, id int, shuffle bool, title string) {
	q := &a.localFiles
	by := make(map[int]localSong, len(q.songs))
	for _, s := range q.songs {
		by[s.id] = s
	}
	if _, ok := by[id]; !ok || q.mixing {
		return
	}
	ordered := make([]localSong, 0, len(q.songs))
	start := 0
	for _, key := range ids {
		if s, ok := by[key]; ok {
			if s.id == id {
				start = len(ordered)
			}
			ordered = append(ordered, s)
			delete(by, key)
		}
	}
	count := len(ordered)
	for _, s := range q.songs {
		if _, ok := by[s.id]; ok {
			ordered = append(ordered, s)
		}
	}
	q.clearPlan()
	q.songs = ordered
	q.catalog.scoped = true
	q.catalog.playCount = count
	q.catalog.original = original
	q.catalog.playTitle = title
	q.shuffle = shuffle
	q.revision++
	a.loadLocal(start)
}
func (a *app) registerLocalAt(i int) bool {
	q := &a.localFiles
	if i < 0 || i >= len(q.songs) || q.transport == nil {
		return false
	}
	s := q.songs[i]
	if q.catalog.registered[s.id] {
		return true
	}
	if err := registerLocalSong(q.transport, s); err != nil {
		q.notice = "Could not open a selected audio file."
		return false
	}
	if q.catalog.registered == nil {
		q.catalog.registered = map[int]bool{}
	}
	q.catalog.registered[s.id] = true
	return true
}
func chooseLocalFolder(a *app, got func([]string, error)) {
	parent := a.win
	title := l10n.T("Add music folder")
	go func() {
		p, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: parent, Title: title, Directory: true})
		a.post(func() { got(p, err) })
	}()
}
func (a *app) addLocalFolder(listID string) {
	q := &a.localFiles
	if q.picking {
		return
	}
	q.picking = true
	choose := q.catalog.chooseFolder
	if choose == nil {
		choose = chooseLocalFolder
	}
	known := map[string]bool{}
	for _, s := range q.songs {
		known[localPathKey(s.path)] = true
	}
	room := maxLocalSongs - len(q.songs)
	choose(a, func(paths []string, err error) {
		if err != nil || len(paths) != 1 {
			q.picking = false
			if err != nil {
				q.notice = "Could not open the file chooser."
			}
			return
		}
		post := q.post
		if post == nil {
			post = a.post
		}
		q.notice = "Looking for local audio files…"
		go func() {
			files, limited, err := scanLocalFolder(paths[0], known, room)
			post(func() {
				q.picking = false
				if err != nil {
					q.notice = "Could not read that local folder."
					return
				}
				a.addLocalPaths(files, listID, true)
				if limited {
					q.notice = "Folder import reached the library or scan limit."
				} else if len(files) == 0 {
					q.notice = "No supported local audio files were found."
				}
			})
		}()
	})
}

// Read batches rather than loading an arbitrary directory into memory. Neither
// a link nor a junction is followed, and only the explicitly selected tree is visited.
func scanLocalFolder(root string, known map[string]bool, room int) ([]string, bool, error) {
	if !localPreviewPath(root) || !localPreviewDisk(root) {
		return nil, false, errors.New("not local")
	}
	real, err := filepath.EvalSymlinks(root)
	if err != nil || localPathKey(real) != localPathKey(root) {
		return nil, false, errors.New("linked root")
	}
	st, err := os.Lstat(root)
	if err != nil || !st.IsDir() || localReparse(st) {
		return nil, false, errors.New("invalid folder")
	}
	rootFS, err := os.OpenRoot(root)
	if err != nil {
		return nil, false, err
	}
	defer rootFS.Close()
	files := []string{}
	visited, added := 0, 0
	limited := false
	var walk func(string, int) error
	walk = func(rel string, depth int) error {
		if depth > 32 {
			limited = true
			return nil
		}
		d, e := rootFS.Open(rel)
		if e != nil {
			return e
		}
		defer d.Close()
		for visited < 25000 {
			batch, e := d.ReadDir(64)
			for _, entry := range batch {
				visited++
				if visited > 25000 {
					limited = true
					return nil
				}
				fi, infoErr := entry.Info()
				if infoErr != nil || localReparse(fi) || fi.Mode()&os.ModeSymlink != 0 {
					continue
				}
				child := filepath.Join(rel, entry.Name())
				if fi.IsDir() {
					_ = walk(child, depth+1)
					continue
				}
				path := filepath.Join(root, child)
				if !fi.Mode().IsRegular() || fi.Size() <= 0 || !localFileAllowed(path) {
					continue
				}
				if !known[localPathKey(path)] {
					if added >= room {
						limited = true
						continue
					}
					added++
				}
				if len(files) < maxLocalSongs {
					files = append(files, path)
				} else {
					limited = true
				}
			}
			if e == io.EOF {
				return nil
			}
			if e != nil {
				return e
			}
		}
		limited = true
		return nil
	}
	err = walk(".", 0)
	slices.Sort(files)
	return files, limited, err
}

func (a *app) localCatalogControls(c *ui.Context, list *localPlaylist) {
	q := &a.localFiles
	st := &q.catalog
	if list == nil {
		return
	}
	play, shuffle := "Play songs", "Shuffle songs"
	if q.localList(list.ID) != nil {
		play, shuffle = "Play playlist", "Shuffle playlist"
	}
	ui.Row(c.Key("catalog-actions")).Wrap().Gap(8).Children(func() {
		if motionPrimaryButton(c.Key("play-list"), l10n.T(play)).Disabled(len(list.Paths) == 0 || q.mixing).Clicked() {
			a.playLocalView(list, -1, false)
		}
		if motionButton(c.Key("shuffle-list"), l10n.T(shuffle)).Disabled(len(list.Paths) == 0 || q.mixing).Clicked() {
			a.playLocalView(list, -1, true)
		}
	})
	if list != nil && st.editing == list.ID {
		ui.Text(c, l10n.T("Choose songs for this playlist")).FontWeight(650)
		ui.Scroll(c.Key("edit-local-members")).MaxHeight(230).Gap(4).Children(func() {
			active := make(map[string]bool, len(list.Paths))
			for _, p := range list.Paths {
				active[localPathKey(p)] = true
			}
			for _, s := range q.songs {
				tr := a.localTrack(s)
				member := active[localPathKey(s.path)]
				ui.Row(c.Key(s.id)).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, tr.Name+" · "+tr.ArtistNames()).Grow(1).MinWidth(0).SingleLine()
					if ui.Switch(c, &member).Label(tr.Name).Changed() {
						a.setLocalMembership(list, s.path, member)
					}
				})
			}
		})
	}
}
func (a *app) localCatalogDialog(c *ui.Context) {
	q := &a.localFiles
	st := &q.catalog
	action := st.dialog
	if action == "" {
		return
	}
	open := true
	ui.DialogBase(c.Key("local-list-dialog"), &open, func(back, panel ui.Element) {
		back.Background(ui.RGBA(0, 0, 0, .4))
		w, _ := c.Size()
		panel.Background(a.pal.bg).Width(min(400, w-32)).Padding(18).Gap(12).Radius(12)
		if action == "tools" {
			a.localPlaybackOptions(c, &open)
			return
		}
		if action == "clear-queue" {
			ui.Text(c, l10n.T("Clear local queue?")).FontSize(20).FontWeight(700)
			ui.Text(c, l10n.T("Playback will stop. Your songs and playlists will stay in your library.")).TextColor(a.pal.muted)
			ui.Row(c).Gap(8).Children(func() {
				if motionButton(c, l10n.T("Cancel")).Clicked() {
					open = false
				}
				if motionPrimaryButton(c, l10n.T("Clear queue")).Clicked() {
					a.clearLocalQueue()
					open = false
				}
			})
			return
		}
		list := q.localList(a.route.section)
		label := "New local playlist"
		if action == "rename" {
			label = "Rename playlist"
		} else if action == "delete" {
			label = "Delete playlist"
		}
		ui.Text(c, l10n.T(label)).FontSize(20).FontWeight(700)
		if action == "delete" {
			ui.Text(c, l10n.T("Only the playlist is removed. Your audio files stay on this device."))
		} else {
			ui.TextInput(c.Key("name"), &st.draft).Label(l10n.T("Playlist name")).Placeholder(l10n.T("Playlist name")).MaxLength(120)
		}
		ui.Row(c).Gap(8).Children(func() {
			if motionButton(c, l10n.T("Cancel")).Clicked() {
				open = false
			}
			confirm := "Save playlist"
			if action == "delete" {
				confirm = "Confirm delete"
			}
			if motionPrimaryButton(c, l10n.T(confirm)).Disabled(action != "delete" && strings.TrimSpace(st.draft) == "").Clicked() {
				switch action {
				case "new":
					if entry := a.createLocalPlaylist(st.draft, st.pendingPath); entry != nil {
						a.open(route{page: pageLocalFiles, section: entry.ID})
						st.editing = entry.ID
					}
				case "rename":
					if list != nil {
						list.Name = strings.TrimSpace(st.draft)
						q.revision++
						a.saveLocalCatalog()
					}
				case "delete":
					if list != nil {
						id := list.ID
						if key := localPlaylistIconKey(id); a.settings.appearances[key].Picture != "" {
							_ = a.saveAppearance(key, collectionAppearance{}, nil)
						}
						st.lists = slices.DeleteFunc(st.lists, func(v localPlaylist) bool { return v.ID == id })
						q.revision++
						a.saveLocalCatalog()
						a.open(route{page: pageLocalFiles})
					}
				}
				open = false
			}
		})
	})
	if !open {
		st.dialog, st.pendingPath = "", ""
	}
}
