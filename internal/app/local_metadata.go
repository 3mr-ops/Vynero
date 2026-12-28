package app

import (
	"errors"
	"fmt"
	"image"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"vinyl/internal/l10n"
	"vinyl/internal/localmeta"
)

const localMediaArtPrefix = "localmeta-art:"

func localMediaArtSource(s string) bool { return strings.HasPrefix(s, localMediaArtPrefix) }

type localArtReader func() ([]byte, error)
type localDetailsEdit struct {
	open, busy     bool
	id             int
	key, notice    string
	draft          localmeta.Details
	art            localmeta.ArtworkEdit
	tags           *localTagIndex
	tagQueries     map[*string]localTagQuery
	tagsDirty      bool
	nextTagRefresh time.Time
	crop           *localCoverEdit
	artThumb       *localCoverAsset
	instance       uint64
}

func (a *app) localStore() *localmeta.Store {
	if a.localMeta == nil {
		if a.settings.path == "" {
			return nil
		}
		a.localMeta = localmeta.NewStore(filepath.Dir(a.settings.path))
	}
	return a.localMeta
}
func readLocalDetails(store *localmeta.Store, path string) (localmeta.Track, error) {
	if store != nil {
		return store.Read(path)
	}
	return localmeta.Read(path)
}
func (a *app) loadLocalMetadata(id int, path string) {
	// Test fixtures without a native window have no filesystem side effects.
	if a.win == nil {
		return
	}
	store := a.localStore()
	q := &a.localFiles
	if q.metadataSem == nil {
		q.metadataSem = make(chan struct{}, 2)
	}
	if q.metadataStop == nil {
		q.metadataStop = make(chan struct{})
	}
	sem, stop := q.metadataSem, q.metadataStop
	go func() {
		select {
		case sem <- struct{}{}:
		case <-stop:
			return
		}
		defer func() { <-sem }()
		select {
		case <-stop:
			return
		default:
		}
		meta, err := readLocalDetails(store, path)
		a.post(func() {
			if err != nil {
				return
			}
			a.applyLocalDetails(id, path, meta, store)
			if e := &a.localDetails; e.open && e.id == id && e.key == "" {
				e.key = meta.Key
				e.draft = editableLocalDetails(meta.Details)
				e.notice = ""
			}
		})
	}()
}
func (a *app) applyLocalDetails(id int, path string, meta localmeta.Track, store *localmeta.Store) {
	q := &a.localFiles
	idx := localIndex(q, localID(id))
	if idx < 0 || q.songs[idx].path != path {
		return
	}
	s := &q.songs[idx]
	if s.artSource != "" && a.art != nil {
		delete(a.art.localReaders, s.artSource)
	}
	s.artSource = ""
	q.revision++
	if len(meta.Artwork) > 0 && a.art != nil {
		source := localMediaArtPrefix + strconv.Itoa(id) + ":" + strconv.FormatUint(q.revision, 10)
		expected := meta.Key
		if a.art.localReaders == nil {
			a.art.localReaders = map[string]localArtReader{}
		}
		a.art.localReaders[source] = func() ([]byte, error) {
			fresh, err := readLocalDetails(store, path)
			if err != nil {
				return nil, err
			}
			if fresh.Key != expected || len(fresh.Artwork) == 0 {
				return nil, errors.New("selected local artwork changed")
			}
			return fresh.Artwork, nil
		}
		s.artSource = source
	}
	// Artwork bytes are decoded on demand through the existing bounded
	// cache, never retained for the whole library or forwarded to Spotify.
	meta.Artwork = nil
	s.meta = meta
	if a.localDetails.open {
		a.localDetails.tagsDirty = true
	}
	a.syncLocalDeckPresentation()
}
func (a *app) openLocalDetails(id string) {
	q := &a.localFiles
	i := localIndex(q, id)
	if i < 0 {
		return
	}
	s := q.songs[i]
	a.localDetails = localDetailsEdit{open: true, instance: a.localDetails.instance + 1, id: s.id, key: s.meta.Key, draft: editableLocalDetails(s.meta.Details), tags: buildLocalTagIndex(a.eachLocalLibraryDetails)}
	if a.localDetails.draft.Title == "" {
		a.localDetails.draft.Title = s.name
	}
	if s.meta.Key == "" {
		a.localDetails.notice = "Reading selected audio file…"
		a.loadLocalMetadata(s.id, s.path)
	}
}
func (a *app) saveLocalDetails(reset bool) {
	s := &a.localDetails
	if s.busy || s.key == "" {
		return
	}
	i := localIndex(&a.localFiles, localID(s.id))
	if i < 0 {
		return
	}
	song := a.localFiles.songs[i]
	store := a.localStore()
	if store == nil {
		s.notice = "Local profile settings could not be opened."
		return
	}
	id, key, draft, art := s.id, s.key, s.draft, s.art
	s.busy = true
	s.notice = ""
	// Copy the slice before sending to the worker; no concurrent UI mutation.
	draft = editableLocalDetails(draft)
	post := a.localFiles.post
	if post == nil {
		post = a.post
	}
	go func() {
		var m localmeta.Track
		var err error
		if reset {
			m, err = store.Reset(song.path, key)
		} else {
			m, err = store.Save(song.path, key, draft, art)
		}
		post(func() {
			s := &a.localDetails
			if s.id != id {
				return
			}
			s.busy = false
			if err != nil {
				s.notice = "Could not save local details. The original file is unchanged."
				return
			}
			a.applyLocalDetails(id, song.path, m, store)
			s.key = m.Key
			s.draft = editableLocalDetails(m.Details)
			s.art = localmeta.ArtworkEdit{}
			s.artThumb = nil
			s.notice = "Local details saved."
		})
	}()
}
func (a *app) localDetailsDialog(c *ui.Context) {
	s := &a.localDetails
	p := a.pal
	if !s.open {
		s.tags, s.tagQueries = nil, nil
		s.crop = nil
		s.artThumb = nil
		s.art = localmeta.ArtworkEdit{}
		return
	}
	// Include new imports and just-saved overrides without re-reading files
	// or rebuilding the index for each arriving track during a folder import.
	if s.tagsDirty && !c.Now().Before(s.nextTagRefresh) {
		s.tags = buildLocalTagIndex(a.eachLocalLibraryDetails)
		s.tagQueries = nil
		s.tagsDirty = false
		s.nextTagRefresh = c.Now().Add(500 * time.Millisecond)
	}
	ui.DialogBase(c.Key("local-details"), &s.open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, .45))
		w, h := c.Size()
		panel.Background(p.bg).Radius(16).Border(1, p.hairline).Width(min(660, w-32)).MaxHeight(max(240, h-32)).Padding(18).Gap(12)
		a.localDialogSkin(c, panel)
		if s.crop != nil {
			a.localCoverFrameEditor(c.Key("local-crop"))
			return
		}
		ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Text(c, l10n.T("Local track details")).FontSize(23).FontWeight(700).Grow(1)
			if motionButton(c.Key("local-close-details"), l10n.T("Close")).Disabled(s.busy).Clicked() {
				s.open = false
			}
		})
		ui.Text(c, l10n.T("Change the display information, credit names and artwork for this selected file. The original audio and streaming metadata are never modified.")).FontSize(13).TextColor(p.muted)
		ui.Scroll(c.Key("local-detail-scroll")).MaxHeight(460).Gap(12).Children(func() {
			if i := localIndex(&a.localFiles, localID(s.id)); i >= 0 {
				track := a.localTrack(a.localFiles.songs[i])
				ui.Row(c.Key("local-image-row")).AlignItems(ui.Center).Gap(10).Wrap().Children(func() {
					if s.art.Framed != nil && s.artThumb != nil {
						drawLocalCoverFrame(c.Key("local-pending-art"), s.artThumb, s.art.Framed.Frame, 90, p.bg)
					} else if s.art.Hide {
						ui.Box(c.Key("local-hidden-art")).Size(90, 90).Radius(8).Background(p.bg)
					} else {
						a.cover(c.Key("local-art-display"), track.Album.PicURL, 180, 90, 8)
					}
					if motionButton(c.Key("choose-image"), l10n.T("Choose local cover artwork")).Disabled(s.busy).Clicked() {
						a.chooseLocalDetailArtwork()
					}
					if (track.Album.PicURL != "" || s.artThumb != nil) && !s.art.Hide && !s.art.Reset {
						if motionButton(c.Key("reframe-image"), l10n.T("Frame artwork")).Disabled(s.busy).Clicked() {
							a.reframeLocalDetailArtwork()
						}
					}
					if motionButton(c.Key("reset-image"), l10n.T("Use embedded artwork")).Disabled(s.busy).Clicked() {
						s.artThumb = nil
						s.art = localmeta.ArtworkEdit{Reset: true}
						s.notice = "Embedded artwork will be restored on save."
					}
					if motionButton(c.Key("hide-image"), l10n.T("Hide artwork")).Disabled(s.busy).Clicked() {
						s.artThumb = nil
						s.art = localmeta.ArtworkEdit{Hide: true}
						s.notice = "Artwork will be hidden on save."
					}
				})
			}
			for _, f := range []struct {
				label string
				ptr   *string
			}{
				{"Title", &s.draft.Title}, {"Artist", &s.draft.Artist}, {"Album", &s.draft.Album}, {"Album artist", &s.draft.AlbumArtist}, {"Year", &s.draft.Year}, {"Track number", &s.draft.TrackNumber}, {"Disc number", &s.draft.DiscNumber}, {"Genre", &s.draft.Genre}, {"Composer", &s.draft.Composer}, {"Lyricist", &s.draft.Lyricist}, {"Songwriter", &s.draft.Songwriter}, {"Producer", &s.draft.Producer}, {"Performer", &s.draft.Performer}, {"Label", &s.draft.Label}, {"Copyright", &s.draft.Copyright},
			} {
				ui.Row(c.Key(f.label)).AlignItems(ui.Center).Gap(10).Children(func() {
					ui.Text(c, l10n.T(f.label)).FontSize(13).Width(128).TextColor(p.muted)
					s.tagInput(c.Key("value"), f.label, f.ptr, 300).Label(l10n.T(f.label)).Grow(1).MinWidth(0).Disabled(s.busy)
				})
				if f.ptr == &s.draft.Artist {
					s.featuredArtistInputs(c.Key("featured-artists"), p.muted)
				}
			}
			a.section(c, l10n.T("Credits"))
			remove := -1
			for j := range s.draft.Credits {
				credit := &s.draft.Credits[j]
				ui.Row(c.Key(j)).Gap(8).Children(func() {
					s.tagInput(c.Key("role"), "Role", &credit.Role, 100).Placeholder(l10n.T("Role")).Label(l10n.T("Role")).Grow(1).MinWidth(0).Disabled(s.busy)
					s.tagInput(c.Key("name"), "Name", &credit.Name, 150).Placeholder(l10n.T("Name")).Label(l10n.T("Name")).Grow(2).MinWidth(0).Disabled(s.busy)
					if motionButton(c.Key("remove"), l10n.T("Remove credit")).Disabled(s.busy).Clicked() {
						remove = j
					}
				})
			}
			if remove >= 0 {
				s.draft.Credits = append(s.draft.Credits[:remove], s.draft.Credits[remove+1:]...)
			}
			if motionButton(c.Key("credit-add"), l10n.T("Add credit")).Disabled(s.busy || len(s.draft.Credits) >= 32).Clicked() {
				s.draft.Credits = append(s.draft.Credits, localmeta.Credit{})
			}
		})
		if s.notice != "" {
			ui.Text(c, l10n.T(s.notice)).FontSize(13).TextColor(p.muted)
		}
		ui.Row(c).Gap(10).Wrap().Children(func() {
			if motionPrimaryButton(c.Key("save"), l10n.T("Save local details")).Disabled(s.busy || s.key == "").Clicked() {
				a.saveLocalDetails(false)
			}
			if motionButton(c.Key("reset-all"), l10n.T("Reset local edits")).Disabled(s.busy || s.key == "").Clicked() {
				a.saveLocalDetails(true)
			}
		})
	})
}

// Only expand the guest entries when needed; the common one-artist form
// stays compact. Draft entries remain free text even with no suggestions.
func (s *localDetailsEdit) featuredArtistInputs(c *ui.Context, muted ui.Color) {
	remove := -1
	for i := range s.draft.FeaturedArtists {
		value := &s.draft.FeaturedArtists[i]
		ui.Row(c.Key("featured-row-" + strconv.Itoa(i))).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, l10n.T("Featured artist")).FontSize(13).Width(128).TextColor(muted)
			s.tagInput(c.Key("name"), "Featured artist", value, 300).Label(l10n.T("Featured artist")).Grow(1).MinWidth(0).Disabled(s.busy)
			if motionButton(c.Key("remove"), l10n.T("Remove")).Label(l10n.T("Remove featured artist") + " " + *value).Disabled(s.busy).Clicked() {
				remove = i
			}
		})
	}
	if remove >= 0 {
		s.draft.FeaturedArtists = append(s.draft.FeaturedArtists[:remove], s.draft.FeaturedArtists[remove+1:]...)
		s.tagQueries = nil
	}
	if motionButton(c.Key("add"), l10n.T("Add featured artist")).AlignSelf(ui.Start).Disabled(s.busy || len(s.draft.FeaturedArtists) >= localmeta.MaxFeaturedArtists).Clicked() {
		s.draft.FeaturedArtists = append(s.draft.FeaturedArtists, "")
		s.tagQueries = nil
	}
}
func localArtDecode(read localArtReader, sized string) (*ui.Bitmap, image.Image, error) {
	if read == nil {
		return nil, nil, fmt.Errorf("local artwork not registered")
	}
	b, err := read()
	if err != nil {
		return nil, nil, err
	}
	_, suffix, _ := strings.Cut(sized, "#")
	want, _ := strconv.Atoi(suffix)
	if want <= 0 {
		want = 640
	}
	return decodeArt(b, want)
}
