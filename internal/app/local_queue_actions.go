package app

import (
	"slices"

	"vinyl/internal/l10n"
)

// Queue entries are a unique-ID snapshot at the front of the catalog, just as
// the provider player rejects duplicate queue entries. Moving a catalog song
// into the queue must not duplicate library rows or change the current file.
func (a *app) addLocalQueueSong(id string, next bool) {
	q := &a.localFiles
	a.initializeLocalQueue()
	i := localIndex(q, id)
	if i < 0 {
		return
	}
	song := q.songs[i]
	if q.mixing && next {
		a.toast = l10n.T("Wait for the current model transition to finish.")
		return
	}
	// A new local queue must not commandeer an ongoing provider session.
	// With no other listening context, match the ordinary player: a first
	// queue action starts the chosen song.
	if q.gen == 0 && !q.catalog.scoped {
		if !a.providerPlaying() && a.pl.Current() == nil && !a.isRemote() {
			a.playLocalView(&localPlaylist{ID: "queue-start:" + id, Paths: []string{song.path}}, i, false)
			return
		}
		q.songs = slices.Delete(q.songs, i, i+1)
		q.songs = slices.Insert(q.songs, 0, song)
		q.catalog.scoped, q.catalog.playCount = true, 1
		q.catalog.original = []int{song.id}
		q.catalog.playTitle = ""
		q.current, q.shuffle = 0, false
		q.revision++
		a.toast = l10n.T("Added to local queue")
		return
	}
	limit := q.limit()
	if next && q.gen != 0 && i == q.current || !next && i < limit {
		a.toast = l10n.T("This song is already in the queue")
		return
	}
	oldCurrent, hadCurrent := q.selected()
	oldNext := 0
	if q.current >= 0 && q.current+1 < limit {
		oldNext = q.songs[q.current+1].id
	}
	if len(q.catalog.original) == 0 {
		q.catalog.original = make([]int, 0, limit)
		for _, s := range q.songs[:limit] {
			q.catalog.original = append(q.catalog.original, s.id)
		}
	}
	// Remove and insert the same catalog record. A previously played song can
	// be moved to play next (matching the ordinary provider player).
	q.songs = slices.Delete(q.songs, i, i+1)
	newLimit := limit
	if i >= limit {
		newLimit++
	}
	at := newLimit - 1 // append to the active queue, not the underlying library
	if next {
		at = 0
		if q.gen != 0 && hadCurrent {
			at = slices.IndexFunc(q.songs, func(s localSong) bool { return s.id == oldCurrent.id }) + 1
		}
	}
	at = max(0, min(at, len(q.songs)))
	q.songs = slices.Insert(q.songs, at, song)
	q.catalog.scoped, q.catalog.playCount = true, newLimit
	if q.gen == 0 {
		q.current = 0
	} else if hadCurrent {
		q.current = slices.IndexFunc(q.songs, func(s localSong) bool { return s.id == oldCurrent.id })
	}
	// Preserve the listener's manual edit when shuffle is later disabled.
	original := slices.DeleteFunc(q.catalog.original, func(v int) bool { return v == song.id })
	if next {
		k := 0
		if q.gen != 0 && hadCurrent {
			k = slices.Index(original, oldCurrent.id) + 1
		}
		original = slices.Insert(original, k, song.id)
	} else {
		original = append(original, song.id)
	}
	q.catalog.original = original
	q.revision++
	newNext := 0
	if q.current >= 0 && q.current+1 < q.limit() {
		newNext = q.songs[q.current+1].id
	}
	// Only invalidate AI preparation if the actual next track changed.
	// Appending during a running transition leaves its outgoing/incoming
	// identity and registered clip intact.
	if oldNext != newNext && !q.mixing && q.gen != 0 {
		q.clearPlan()
		a.planLocalMix()
	}
	switch {
	case !q.active:
		a.toast = l10n.T("Added to local queue")
	case next:
		a.toast = l10n.T("Playing next")
	default:
		a.toast = l10n.T("Added to queue")
	}
}

func (a *app) playPendingLocalQueue() {
	q := &a.localFiles
	if !q.catalog.scoped || q.limit() == 0 {
		return
	}
	a.afterProviderPause(func() {
		if q.gen != 0 {
			a.resumeLocal()
		} else {
			a.loadLocal(0)
		}
	})
}
