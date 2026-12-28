package app

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math/rand"
	"slices"
	"strconv"
	"strings"
	"time"

	"vinyl/internal/l10n"
	"vinyl/internal/player"
	"vinyl/internal/spotify"
)

func (a *app) localPresentationActive() bool {
	return a.localFiles.active && a.localFiles.gen > 0 && len(a.localFiles.songs) > 0
}
func localID(id int) string { return "local:" + strconv.Itoa(id) }
func localIndex(q *localQueue, id string) int {
	for i, s := range q.songs {
		if localID(s.id) == id || "vynero:local:"+localID(s.id) == id || "vynero:local:artist:"+localID(s.id) == id || "vynero:local:album:"+localID(s.id) == id {
			return i
		}
	}
	return -1
}
func (a *app) playbackPlayer() *player.Player {
	if !a.localPresentationActive() {
		return a.pl
	}
	q := &a.localFiles
	if q.presentation == nil {
		q.presentation = player.NewLocalPresentation(a.localTransportControl)
	}
	if q.presentationRev != q.revision || len(q.presentationTracks) != q.limit()+len(q.streamingTail) {
		q.presentationTracks = make([]spotify.Track, q.limit(), q.limit()+len(q.streamingTail))
		q.presentationRev = q.revision
		for i, s := range q.songs[:q.limit()] {
			q.presentationTracks[i] = a.localTrack(s)
		}
		q.presentationTracks = append(q.presentationTracks, q.streamingTail...)
	}
	q.presentation.Update(q.presentationTracks, q.revision, q.current, time.Duration(q.position*float64(time.Second)), time.Duration(q.duration*float64(time.Second)), q.observed, q.playing, q.shuffle, q.repeat, q.volume)
	return q.presentation.Player()
}
func (a *app) localTrack(s localSong) spotify.Track {
	d := s.meta.Details
	title := strings.TrimSpace(d.Title)
	if title == "" {
		title = s.name
	}
	names := d.ArtistNames()
	artists := make([]spotify.Artist, 0, max(1, len(names)))
	for _, name := range names {
		artists = append(artists, spotify.Artist{ID: "vynero:local:" + localArtistGroupID(name), Name: name})
	}
	if len(artists) == 0 {
		artists = append(artists, spotify.Artist{ID: "vynero:local:" + localArtistGroupID(""), Name: l10n.T("Unknown artist")})
	}
	album := strings.TrimSpace(d.Album)
	if album == "" {
		album = l10n.T("Local files")
	}
	id := localID(s.id)
	albumID := "vynero:local:album:" + id
	if d.Album != "" {
		albumArtist := strings.TrimSpace(d.AlbumArtist)
		if albumArtist == "" {
			albumArtist = strings.TrimSpace(d.Artist)
		}
		h := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(d.Album) + "\x00" + albumArtist)))
		albumID = "vynero:local:album:" + hex.EncodeToString(h[:12])
	}
	dur := s.meta.DurationMS
	if s.duration > 0 {
		dur = int64(s.duration * 1000)
	}
	return spotify.Track{Local: true, ID: id, UID: id, Name: title, Artists: artists, Album: spotify.Album{ID: albumID, Name: album, PicURL: s.artSource}, Duration: dur, Released: d.Year}
}
func (a *app) localTransportControl(action string, value any) bool {
	q := &a.localFiles
	if !a.localPresentationActive() {
		return true
	}
	switch action {
	case "toggle":
		a.toggleLocal()
	case "skip_next":
		a.localSkip(1)
	case "prev_track":
		a.localSkip(-1)
	case "skip_prev":
		if q.position > 3 {
			a.localSeek(0)
		} else {
			a.localSkip(-1)
		}
	case "seek":
		if t, ok := value.(time.Duration); ok {
			a.localSeek(t.Seconds())
		}
	case "volume":
		if v, ok := value.(float64); ok {
			a.volume = max(0, min(1, v))
			q.volume = max(0, min(1, v))
			if q.transport != nil {
				q.transport.Send("volume", q.volume)
			}
		}
	case "jump":
		if i, ok := value.(int); ok {
			if i < q.limit() {
				a.loadLocal(i)
			} else {
				a.playLocalStreamingTail(i - q.limit())
			}
		}
	case "shuffle":
		if v, ok := value.(bool); ok && !q.mixing {
			a.shuffleLocal(v)
		}
	case "repeat":
		if v, ok := value.(player.RepeatMode); ok {
			q.repeat = v
			if v == player.RepeatOne {
				q.clearPlan()
			} else {
				a.planLocalMix()
			}
		}
	case "reorder":
		if move, ok := value.(player.QueueMove); ok && !q.mixing {
			order := make([]int, q.limit())
			for i := range order {
				order[i] = i
			}
			if moved := player.MovedOrder(order, q.current, move.From, move.To); moved != nil {
				old, _ := q.selected()
				next := make([]localSong, len(moved))
				for i, k := range moved {
					next[i] = q.songs[k]
				}
				q.songs = append(next, q.songs[q.limit():]...)
				q.current = slices.IndexFunc(q.songs, func(s localSong) bool { return s.id == old.id })
				q.revision++
				q.clearPlan()
				a.planLocalMix()
			}
		}
	}
	return true
}
func (a *app) shuffleLocal(on bool) {
	q := &a.localFiles
	if q.shuffle == on || q.mixing {
		return
	}
	old, ok := q.selected()
	if !ok {
		return
	}
	q.shuffle = on
	if on {
		rand.Shuffle(q.limit(), func(i, j int) { q.songs[i], q.songs[j] = q.songs[j], q.songs[i] })
		i := slices.IndexFunc(q.songs, func(s localSong) bool { return s.id == old.id })
		q.songs[0], q.songs[i] = q.songs[i], q.songs[0]
		q.current = 0
	} else {
		rank := map[int]int{}
		for i, id := range q.catalog.original {
			rank[id] = i + 1
		}
		slices.SortFunc(q.songs[:q.limit()], func(a, b localSong) int {
			if rank[a.id] != rank[b.id] {
				return rank[a.id] - rank[b.id]
			}
			return a.id - b.id
		})
		q.current = slices.IndexFunc(q.songs, func(s localSong) bool { return s.id == old.id })
	}
	q.revision++
	q.clearPlan()
	a.planLocalMix()
}
func (a *app) localCurrentEditor() {
	if s, ok := a.localFiles.selected(); ok {
		a.openLocalDetails(localID(s.id))
	}
}
func (a *app) localPresentationDetails(tr *spotify.Track) bool {
	if tr != nil && tr.Local {
		a.openLocalDetails(tr.ID)
		return true
	}
	return false
}

// Local artist links address one person, independently of the song that
// linked them. Never pass an unknown or stale local ID to a provider.
func (a *app) localGroupForMediaID(id string) string {
	if group, ok := strings.CutPrefix(id, "vynero:local:"); ok && strings.HasPrefix(group, "artist:") {
		if _, found := a.localGroups()[group]; found {
			return group
		}
		// Retain links from older presentations, which identified the primary
		// artist by the individual song ID.
		if old, ok := strings.CutPrefix(group, "artist:local:"); ok {
			if i := localIndex(&a.localFiles, "local:"+old); i >= 0 {
				return a.localGroupID(a.localFiles.songs[i], true)
			}
		}
		return ""
	}
	for _, s := range a.localFiles.songs {
		if a.localTrack(s).Album.ID == id {
			return a.localGroupID(s, false)
		}
	}
	return ""
}
func (a *app) localAlbumDetails(id string) bool {
	if !strings.HasPrefix(id, "vynero:local:") {
		return false
	}
	if group := a.localGroupForMediaID(id); group != "" {
		a.goTo(route{page: pageLocalFiles, section: group})
	}
	return true
}
func localUnknownError(id string) error { return fmt.Errorf("unknown selected local recording %q", id) }

func (a *app) localRoute(r route) bool {
	for _, id := range []string{r.artist, r.playlist} {
		if strings.HasPrefix(id, "vynero:local:") {
			if group := a.localGroupForMediaID(id); group != "" {
				a.open(route{page: pageLocalFiles, section: group})
			}
			return true
		}
	}
	if strings.HasPrefix(r.track, "local:") {
		a.openLocalDetails(r.track)
		return true
	}
	return false
}

func (a *app) playbackIsRemote() bool { return !a.localPresentationActive() && a.isRemote() }
func (a *app) presentationCollection() string {
	if a.localPresentationActive() {
		return ""
	}
	return a.activeCollectionURI()
}
func (a *app) leaveLocalPresentation() {
	a.localFiles.pauseForProvider()
	a.localFiles.notice = ""
	a.nowPlaying = false
	if a.pl != nil {
		a.volume = a.pl.Volume()
	}
}
