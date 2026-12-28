package app

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"vinyl/internal/l10n"
)

// Older Windows builds strictly validate the primary folder store's Spotify
// references. Do not mix in device IDs: the companion contains random local
// playlist IDs only, never source paths, metadata, or provider URIs.
const devicePlaylistPrefix = "vynero:device-playlist:"
const deviceFolderFileLimit = 160 << 10

type deviceFolderGroup struct {
	Members []string `json:"members"`
	Cover   string   `json:"cover,omitempty"`
}
type deviceFolderStore map[int]deviceFolderGroup

func validDevicePlaylistID(s string) bool {
	if len(s) != 16 || strings.ToLower(s) != s {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}
func deviceFolderID(uri string) string {
	s, ok := strings.CutPrefix(uri, devicePlaylistPrefix)
	if !ok || !validDevicePlaylistID(s) {
		return ""
	}
	return s
}
func readDeviceFolderStore(folderPath string) (deviceFolderStore, error) {
	file := folderPath + ".device-playlists"
	info, err := os.Lstat(file)
	if errors.Is(err, os.ErrNotExist) {
		return deviceFolderStore{}, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > deviceFolderFileLimit {
		return nil, errFolderData
	}
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, deviceFolderFileLimit+1))
	var result deviceFolderStore
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err != nil || len(data) > deviceFolderFileLimit || decoder.Decode(&result) != nil || decoder.Decode(new(any)) != io.EOF || result == nil || len(result) > maxPlaylistFolders {
		return nil, errFolderData
	}
	for id, g := range result {
		if id <= 0 || len(g.Members) > maxFolderPlaylists || g.Cover != "" && !slices.Contains(g.Members, g.Cover) {
			return nil, errFolderData
		}
		seen := map[string]bool{}
		for _, member := range g.Members {
			if !validDevicePlaylistID(member) || seen[member] {
				return nil, errFolderData
			}
			seen[member] = true
		}
	}
	return result, nil
}

// Recheck the account and both latest disk snapshots. No original folder
// data is rewritten and a corrupt/unsupported companion is never overwritten.
func (a *app) changeDeviceFolder(owner string, id int, edit func(*playlistFolder, *deviceFolderGroup) error) bool {
	v := &a.folders
	if owner == "" || owner != a.playlistFolderAccount() || owner != v.account || v.path == "" || v.loadFailed || v.deviceFailed || !v.loaded {
		return false
	}
	remote, err := readPlaylistFolderStore(v.path)
	if err != nil || remote.folder(id) == nil {
		return false
	}
	next, err := readDeviceFolderStore(v.path)
	if err != nil {
		return false
	}
	a.restoreLocalCatalog()
	if a.localFiles.catalog.readFailed {
		return false
	}
	for fid, g := range next {
		if remote.folder(fid) == nil {
			delete(next, fid)
			continue
		}
		g.Members = slices.DeleteFunc(g.Members, func(mid string) bool { return a.localFiles.localList(mid) == nil })
		if !slices.Contains(g.Members, g.Cover) {
			g.Cover = ""
		}
		if len(g.Members) == 0 {
			delete(next, fid)
		} else {
			next[fid] = g
		}
	}
	g := next[id]
	if err := edit(remote.folder(id), &g); err != nil {
		return false
	}
	if len(g.Members) == 0 {
		delete(next, id)
	} else {
		next[id] = g
	}
	raw, err := json.Marshal(next)
	if err != nil || len(raw) > deviceFolderFileLimit || writePlaylistFolderStore(v.path+".device-playlists", raw) != nil {
		return false
	}
	v.device = next
	v.deviceRows = nil
	a.redraw()
	return true
}
func (a *app) deviceFolderList(uri string) *localPlaylist {
	id := deviceFolderID(uri)
	if id == "" {
		return nil
	}
	a.restoreLocalCatalog()
	return a.localFiles.localList(id)
}
func (a *app) liveDeviceMemberCount(fid int) int {
	ids := a.folders.device[fid].Members
	if len(ids) == 0 {
		return 0
	}
	a.restoreLocalCatalog()
	n := 0
	for _, id := range ids {
		if a.localFiles.localList(id) != nil {
			n++
		}
	}
	return n
}
func (a *app) folderWithDevice(f playlistFolder) playlistFolder {
	ids := a.folders.device[f.ID].Members
	if len(ids) == 0 {
		return f
	}
	a.restoreLocalCatalog()
	v := &a.folders
	if v.deviceRows == nil || v.deviceRevision != a.localFiles.revision {
		v.deviceRows = make(map[int][]folderEntry)
		v.deviceRevision = a.localFiles.revision
	}
	if rows, ok := v.deviceRows[f.ID]; ok {
		f.Playlists = rows
		return f
	}
	combined := make([]folderEntry, len(f.Playlists), len(f.Playlists)+len(ids))
	copy(combined, f.Playlists)
	f.Playlists = combined
	for _, id := range ids {
		if list := a.localFiles.localList(id); list != nil {
			f.Playlists = append(f.Playlists, folderEntry{URI: devicePlaylistPrefix + id, Name: list.Name})
		}
	}
	v.deviceRows[f.ID] = f.Playlists
	return f
}
func (a *app) folderPreferred(id int) string {
	if mid := a.folders.device[id].Cover; mid != "" && a.deviceFolderList(devicePlaylistPrefix+mid) != nil {
		return devicePlaylistPrefix + mid
	}
	return a.folders.covers[id]
}
func (a *app) deviceFolderArt(uri string, px int, demand bool) *artwork {
	list := a.deviceFolderList(uri)
	if list == nil || a.art == nil {
		return nil
	}
	source := a.localCollectionArt(list)
	if !localMediaArtSource(source) && !strings.HasPrefix(source, appearancePrefix) {
		return nil
	}
	if demand && !a.materialCompanion.cacheOnly && !a.homeLayout.preview {
		if ready := a.art.getCover(source, px, false); ready != nil {
			return ready
		}
	}
	return a.cachedFolderArtwork(source)
}
func (a *app) changeFolderMemberCover(owner string, id int, uri string) bool {
	mid := deviceFolderID(uri)
	if mid != "" {
		return a.changeDeviceFolder(owner, id, func(_ *playlistFolder, g *deviceFolderGroup) error {
			if !slices.Contains(g.Members, mid) {
				return errFolderData
			}
			if g.Cover == mid {
				g.Cover = ""
			} else {
				g.Cover = mid
			}
			return nil
		})
	}
	if a.folders.device[id].Cover != "" {
		if !a.changeDeviceFolder(owner, id, func(_ *playlistFolder, g *deviceFolderGroup) error { g.Cover = ""; return nil }) {
			return false
		}
		// If this was the previous ordinary choice, it is now restored.
		if a.folders.covers[id] == uri {
			return true
		}
	}
	return a.setPlaylistFolderCover(id, uri)
}
func (a *app) localPlaylistFolderMenu(m *ui.Menu, id string) {
	if !validDevicePlaylistID(id) {
		return
	}
	owner := a.playlistFolderAccount()
	valid := func() bool {
		return a.route.page == pageLocalFiles && (a.route.section == id || a.route.section == localPlaylistsTab) && a.localFiles.localList(id) != nil && owner != "" && owner == a.playlistFolderAccount()
	}
	m.Submenu(l10n.T("Add to Home folder"), func(sub *ui.Menu) {
		if owner == "" {
			sub.Item(l10n.T("Sign in to organize playlists on this device.")).Disabled(true)
			return
		}
		if !valid() {
			return
		}
		v := &a.folders
		if !v.loaded || v.account != owner {
			a.loadPlaylistFolders()
		}
		if v.loadFailed || v.deviceFailed || v.path == "" {
			sub.Item(l10n.T("Local folders could not be opened. Existing data was kept.")).Disabled(true)
			return
		}
		for _, f := range v.store.Folders {
			g := v.device[f.ID]
			member := slices.Contains(g.Members, id)
			item := sub.Item(f.Name).Icon(a.menuIcon(folderIcon)).ID("device-folder:" + owner + ":" + id + ":" + strconv.Itoa(f.ID)).Disabled(member || len(f.Playlists)+a.liveDeviceMemberCount(f.ID) >= maxFolderPlaylists)
			if f.ShowOnHome {
				item.Trailing(l10n.T("Pinned to Home"))
			}
			if item.Chosen() && valid() {
				ok := a.changeDeviceFolder(owner, f.ID, func(folder *playlistFolder, g *deviceFolderGroup) error {
					if slices.Contains(g.Members, id) || len(folder.Playlists)+len(g.Members) >= maxFolderPlaylists {
						return errFolderFull
					}
					g.Members = append(g.Members, id)
					return nil
				})
				if ok {
					a.toast = l10n.T("Playlist added to folder.")
				} else {
					a.toast = l10n.T("Could not add playlist to folder.")
				}
				return
			}
		}
		if len(v.store.Folders) > 0 {
			sub.Separator()
		}
		if sub.Item(l10n.T("Manage folders")).Icon(a.menuIcon(folderIcon)).Chosen() && valid() {
			a.selectPlaylistFolder(0)
			a.goTo(route{page: pagePlaylistFolders})
		}
	}).Icon(a.menuIcon(folderIcon))
}
