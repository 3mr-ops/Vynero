package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"vinyl/internal/l10n"
	"vinyl/internal/localmeta"
	"vinyl/internal/player"
	"vinyl/internal/spotify"
)

const maxLocalSongs = 400

type localSong struct {
	id         int
	path, name string
	meta       localmeta.Track
	duration   float64
	artSource  string
}

type localTransport interface {
	RegisterFile(int, *os.File) error
	RegisterClip(int, []byte) error
	Remove(int)
	Send(string, ...any)
	Close()
}
type localQueue struct {
	handoff                                                     *localSourceHandoff
	karaoke                                                     localKaraokeState
	mixWorkerRunning, mixPrepared                               bool
	mixAttempt                                                  [3]int
	mixStart, mixDuration                                       float64
	catalog                                                     localCatalog
	songs                                                       []localSong
	current, gen, nextID                                        int
	position, duration, volume                                  float64
	initialized, playing, mixing, picking, mixEnabled, planning bool
	active, mixProbeRequested                                   bool
	presentation                                                *player.LocalPresentation
	presentationTracks, streamingTail                           []spotify.Track
	streamingHandoffID                                          string
	presentationRev, revision                                   uint64
	metadataSem                                                 chan struct{}
	metadataStop                                                chan struct{}
	sentEndGen                                                  int
	sentEndMode                                                 string
	sentEndLead                                                 float64

	observed time.Time
	shuffle  bool
	repeat   player.RepeatMode

	notice, mixStatus string
	mixMode           string
	transport         localTransport
	cancel            context.CancelFunc
	planSeq, clipID   int
	newTransport      func(func(player.LocalDeckEvent)) (localTransport, error)
	post              func(func())
	run               func(context.Context, ...string) ([]byte, error)
	choose            func(*app, func([]string, error))
}
type localMixPlan struct {
	OK           bool   `json:"ok"`
	Action       string `json:"action"`
	Pack         string `json:"pack"`
	AutoMixReady bool   `json:"automixReady"`
	Results      struct {
		PlanVersion     int     `json:"planVersion"`
		ModeID          string  `json:"modeId"`
		BeatMatched     bool    `json:"beatMatched"`
		Confidence      float64 `json:"confidence"`
		IncomingSpeed   float64 `json:"incomingSpeed"`
		IncomingStart   float64 `json:"incomingStartSeconds"`
		Overlap         float64 `json:"overlapSeconds"`
		Release         float64 `json:"tempoReleaseSeconds"`
		OutgoingStart   float64 `json:"clipStartOutgoingSeconds"`
		ResumeIncoming  float64 `json:"clipResumeIncomingSeconds"`
		Transition      float64 `json:"transitionSeconds"`
		EndSpeed        float64 `json:"endSpeed"`
		PreviewLead     float64 `json:"previewLeadSeconds"`
		PreviewTail     float64 `json:"previewTailSeconds"`
		SecondsRendered float64 `json:"secondsRendered"`
	} `json:"results"`
}

func (q *localQueue) selected() (localSong, bool) {
	if q.current < 0 || q.current >= len(q.songs) {
		return localSong{}, false
	}
	return q.songs[q.current], true
}
func (q *localQueue) initialize(volume float64) {
	if !q.initialized {
		q.initialized = true
		q.current = -1
		q.volume = volume
	}
}

// Local-only, enabled by default. The separate startup setup verifies and
// downloads its model pack; initializing queue state never touches media.
func (a *app) initializeLocalQueue() {
	q := &a.localFiles
	if !q.initialized {
		q.initialize(a.pl.Volume())
		q.mixEnabled = !a.settings.LocalAdaptiveTransitionOff
	}
}

func (q *localQueue) cancelMix() {
	q.planSeq++
	q.mixAttempt = [3]int{}
	if q.cancel != nil {
		q.cancel()
		q.cancel = nil
	}
	q.planning = false
}
func (q *localQueue) clearClip() {
	if q.transport != nil && q.clipID != 0 {
		q.transport.Remove(q.clipID)
	}
	q.clipID = 0
	q.mixPrepared = false
	q.mixMode = ""
	q.mixStart, q.mixDuration = 0, 0
}
func (q *localQueue) clearPlan() {
	q.cancelMix()
	if q.transport != nil {
		q.transport.Send("clearPlan", q.gen)
	}
	if !q.mixing {
		q.clearClip()
	}
}
func (q *localQueue) pauseForProvider() {
	if q.karaoke.job != nil {
		q.karaoke.job.cancel()
	}
	// Keep a prepared asset available for resume at the same song. It is
	// still local and is not playing when the provider takes presentation.
	q.active = false
	if !q.playing {
		return
	}
	q.playing = false
	q.cancelMix()
	if q.transport != nil {
		q.transport.Send("pause", q.gen)
	}
	q.notice = "Streaming playback started; local listening paused."
}
func (q *localQueue) close() {
	job := q.karaoke.job
	q.clearKaraoke()
	if job != nil { // cancellation kills the isolated child; bounded close cleanup
		select {
		case <-job.done:
			os.Remove(filepath.Join(job.dir, "mix.wav"))
			os.Remove(job.dir)
		case <-time.After(1500 * time.Millisecond):
		}
	}

	q.cancelHandoff()
	q.cancelMix()
	if q.transport != nil {
		q.transport.Close()
		q.transport = nil
	}
	q.catalog.registered = nil
	q.clearClip()
	q.playing, q.mixing, q.active = false, false, false
}
func chooseLocalSongs(a *app, got func([]string, error)) {
	parent := a.win
	title := l10n.T("Add local songs")
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: parent, Title: title, Multiple: true, Filters: []mygo.FileFilter{{Name: "Audio (WAV, MP3, FLAC)", Extensions: []string{"wav", "mp3", "flac"}}}})
		a.post(func() { got(paths, err) })
	}()
}
func (a *app) addLocalSongs() {
	q := &a.localFiles
	a.initializeLocalQueue()
	if q.picking {
		return
	}
	q.picking = true
	choose := q.choose
	if choose == nil {
		choose = chooseLocalSongs
	}
	listID := a.route.section
	choose(a, func(paths []string, err error) {
		q.picking = false
		if err != nil {
			q.notice = "Could not open the file chooser."
			return
		}
		if len(paths) == 0 {
			return
		}
		a.addLocalPaths(paths, listID, false)
	})
}
func (a *app) addLocalPaths(paths []string, listID string, validated bool) {
	q := &a.localFiles
	known := map[string]bool{}
	for _, s := range q.songs {
		known[localPathKey(s.path)] = true
	}
	bad := 0
	list := q.localList(listID)
	members := map[string]bool{}
	if list != nil {
		for _, p := range list.Paths {
			members[localPathKey(p)] = true
		}
	}
	for _, path := range paths {
		if !localFileAllowed(path) {
			bad++
			continue
		}
		key := localPathKey(path)
		if !known[key] {
			if len(q.songs) >= maxLocalSongs {
				bad++
				continue
			}
			if !validated && !validLocalLibraryFile(path) {
				bad++
				continue
			}
			q.nextID++
			s := localSong{id: q.nextID, path: path, name: strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))}
			q.songs = append(q.songs, s)
			known[key] = true
			q.revision++
			a.loadLocalMetadata(s.id, path)
		}
		if list != nil && !members[key] {
			list.Paths = append(list.Paths, path)
			members[key] = true
			q.revision++
		}
	}
	if q.current < 0 && len(q.songs) > 0 {
		q.current = 0
	}
	q.notice = ""
	if bad > 0 {
		q.notice = "Some files could not be added. Select local WAV, MP3 or FLAC audio (up to 400 songs)."
	}
	a.saveLocalCatalog()
	if q.playing && !q.planning && !q.mixing && q.clipID == 0 {
		a.planLocalMix()
	}
}
func validLocalLibraryFile(path string) bool {
	if !localFileAllowed(path) || !localPreviewDisk(path) {
		return false
	}
	st, e := os.Lstat(path)
	if e != nil || !st.Mode().IsRegular() || localReparse(st) || st.Size() <= 0 {
		return false
	}
	real, e := filepath.EvalSymlinks(path)
	return e == nil && localPathKey(real) == localPathKey(path)
}
func registerLocalSong(t localTransport, s localSong) error {
	if !validLocalLibraryFile(s.path) {
		return fmt.Errorf("not a local audio file")
	}
	f, err := os.Open(s.path)
	if err != nil {
		return err
	}
	if err = t.RegisterFile(s.id, f); err != nil {
		f.Close()
		return err
	}
	return nil
}
func (a *app) ensureLocalRenderer() bool {
	q := &a.localFiles
	if q.transport != nil {
		return true
	}
	make := q.newTransport
	if make == nil {
		make = func(cb func(player.LocalDeckEvent)) (localTransport, error) { return player.NewLocalDeck(cb) }
	}
	post := q.post
	if post == nil {
		post = a.post
	}
	t, err := make(func(e player.LocalDeckEvent) { post(func() { a.localDeckEvent(e) }) })
	if err != nil {
		q.notice = "Local player could not start."
		return false
	}
	q.transport = t
	t.Send("volume", q.volume)
	return true
}
func (a *app) providerPlaying() bool { return a.pl.Playing() || a.pl.OutputPlaying() }
func (a *app) loadLocal(i int) {
	q := &a.localFiles
	a.initializeLocalQueue()
	if i < 0 || i >= q.limit() {
		return
	}
	if a.providerPlaying() {
		return
	}
	if !a.ensureLocalRenderer() || !a.registerLocalAt(i) {
		return
	}
	a.localModel.stopAudition()
	a.pl.StopAutoMixPreview()
	q.streamingHandoffID = ""
	q.clearKaraoke()
	q.cancelMix()
	q.clearClip()
	q.gen++
	q.current = i
	q.position, q.duration = 0, 0
	q.playing, q.mixing, q.active = true, false, true
	a.volume = q.volume
	q.observed = time.Now()
	q.notice, q.mixStatus = "", ""
	q.transport.Send("load", q.gen, q.songs[i].id, 0, true)
	a.syncLocalDeckPresentation()
	a.planLocalMix()
}
func (a *app) toggleLocal() {
	q := &a.localFiles
	if q.playing {
		q.playing = false
		q.transport.Send("pause", q.gen)
		return
	}
	if _, ok := q.selected(); !ok {
		return
	}
	a.afterProviderPause(a.resumeLocal)
}
func (a *app) resumeLocal() {
	q := &a.localFiles
	if q.transport == nil || q.gen == 0 {
		a.loadLocal(q.current)
		return
	}
	if _, ok := q.selected(); !ok {
		return
	}
	a.localModel.stopAudition()
	a.pl.StopAutoMixPreview()
	q.streamingHandoffID = ""
	if q.duration > 0 && q.position >= q.duration-.15 {
		a.loadLocal(q.current)
		return
	}
	q.playing, q.active = true, true
	a.volume = q.volume
	q.observed = time.Now()
	q.notice = ""
	q.transport.Send("play", q.gen)
	if !q.mixing && q.clipID == 0 {
		a.planLocalMix()
	}
}
func (a *app) localSkip(delta int) {
	q := &a.localFiles
	i := q.current + delta
	if i >= 0 && i < q.limit() {
		a.loadLocal(i)
	} else if delta > 0 && i >= q.limit() {
		a.playLocalStreamingTail(i - q.limit())
	}
}
func (a *app) localSeek(t float64) {
	q := &a.localFiles
	if q.transport == nil || q.gen == 0 || math.IsNaN(t) || math.IsInf(t, 0) {
		return
	}
	t = max(0, min(q.duration, t))
	// The rendered cue depends on the two files, not on the current playhead.
	// Keep an in-flight analysis or already buffered cue across seeks within
	// the eligible timeline. Seeking to the last seconds used to silently
	// destroy every planned transition, even when it was ready.
	keep := !q.mixing && (q.planning || (q.clipID != 0 && t < q.mixStart+q.mixDuration-.04))
	if !keep {
		q.cancelMix()
		q.clearClip()
		q.mixStatus = ""
	}
	q.position = t
	q.observed = time.Now()
	q.transport.Send("seek", q.gen, t, keep)
	q.mixing = false
	if !keep {
		a.planLocalMix()
	}
}
func (a *app) removeLocal(i int) {
	q := &a.localFiles
	if q.mixing || i < 0 || i >= len(q.songs) {
		return
	}
	old := q.songs[i]
	wasCurrent := q.current == i
	wasPlaying := q.playing
	if wasCurrent {
		q.clearKaraoke()
		if q.transport != nil {
			q.transport.Send("stop", q.gen)
		}
		q.gen = 0
		q.playing, q.mixing, q.active = false, false, false
		q.position, q.duration = 0, 0
	}
	q.clearPlan()
	if old.artSource != "" && a.art != nil {
		delete(a.art.localReaders, old.artSource)
	}
	if q.catalog.scoped && i < q.catalog.playCount {
		q.catalog.playCount--
	}
	delete(q.catalog.registered, old.id)
	for k := range q.catalog.lists {
		v := &q.catalog.lists[k]
		v.Paths = slices.DeleteFunc(v.Paths, func(p string) bool { return localPathKey(p) == localPathKey(old.path) })
	}
	q.songs = append(q.songs[:i], q.songs[i+1:]...)
	a.saveLocalCatalog()
	q.revision++
	if q.transport != nil {
		q.transport.Remove(old.id)
	}
	if len(q.songs) == 0 {
		q.current = -1
		return
	}
	if i < q.current {
		q.current--
	}
	q.current = min(q.current, len(q.songs)-1)
	if wasCurrent && wasPlaying && q.limit() > 0 {
		a.loadLocal(min(q.current, q.limit()-1))
	} else if q.playing && !q.mixing {
		a.planLocalMix()
	}
}
func (a *app) clearLocalQueue() {
	q := &a.localFiles
	q.close()
	q.catalog.scoped = false
	q.catalog.original = nil
	q.catalog.playCount = 0
	q.catalog.playTitle = ""
	a.clearLocalStreamingTail()
	q.shuffle = false
	q.current = -1
	q.revision++
	q.gen = 0
	q.position, q.duration = 0, 0
	q.notice, q.mixStatus = "", ""
}
func (a *app) localDeckEvent(e player.LocalDeckEvent) {
	q := &a.localFiles
	if e.Kind == "renderer-error" {
		q.notice = "Local player did not respond."
		q.playing = false
		q.close()
		q.gen = 0
		return
	}
	s, ok := q.selected()
	if !ok || e.Gen != q.gen {
		return
	}
	if e.ID == s.id {
		switch e.Kind {
		case "karaoke-ready":
			if q.karaoke.asset != 0 {
				q.karaoke.enabled = true
				q.karaoke.switching = false
				q.karaoke.notice = ""
			}
		case "karaoke-error", "karaoke-off":
			q.karaoke.removeAsset(q)
			if e.Kind == "karaoke-error" {
				q.karaoke.notice = "Could not play prepared Karaoke audio; original playback continues."
			} else {
				q.karaoke.notice = ""
			}
			a.planLocalMix()
		}
	}
	if !q.active {
		return
	}
	if e.Kind == "advanced" && q.current+1 < q.limit() && e.ID == q.songs[q.current+1].id && q.mixing {
		q.current++
		q.mixing = false
		q.clearClip()
		q.position, q.duration = e.Position, e.Duration
		q.observed = time.Now()
		q.songs[q.current].duration = q.duration
		q.playing = e.Playing
		q.mixStatus = "Model transition completed."
		a.syncLocalDeckPresentation()
		a.planLocalMix()
		return
	}
	if e.ID != s.id {
		return
	}
	if math.IsNaN(e.Position) || math.IsNaN(e.Duration) || math.IsInf(e.Position, 0) || math.IsInf(e.Duration, 0) {
		return
	}
	q.position, q.duration = max(0, e.Position), max(0, e.Duration)
	q.observed = time.Now()
	if q.duration > 0 {
		q.songs[q.current].duration = q.duration
	}
	q.playing = e.Playing
	switch e.Kind {
	case "system-next":
		a.localSkip(1)
		return
	case "system-prev":
		if q.position > 3 {
			a.localSeek(0)
		} else {
			a.localSkip(-1)
		}
		return
	case "system-play":
		if !q.playing {
			a.toggleLocal()
		}
		return
	case "system-pause":
		if q.playing {
			a.toggleLocal()
		}
		return
	case "system-seek":
		a.localSeek(e.Position)
		return

	case "plan-ready":
		if q.clipID != 0 {
			q.mixPrepared = true
			switch q.mixMode {
			case "phrase-blend":
				q.mixStatus = "Phrase-aware transition ready; original tempo preserved."
			case "smooth-fallback":
				q.mixStatus = "Adaptive fallback ready; no reliable shared beat grid."
			default:
				q.mixStatus = "DJ transition ready for the next track."
			}
		}
	case "mixing":
		q.mixPrepared = true
		q.mixing = true
		switch q.mixMode {
		case "phrase-blend":
			q.mixStatus = "Playing phrase-aware transition at the original tempo."
		case "smooth-fallback":
			q.mixStatus = "Playing smooth adaptive fallback at the original tempo."
		default:
			q.mixStatus = "Playing model-powered DJ transition."
		}
	case "plan-missed":
		q.mixing = false
		q.clearClip()
		q.mixStatus = "Transition was not ready; keeping original playback."
	case "ended":
		q.clearKaraoke()
		q.playing, q.mixing = false, false
		q.cancelMix()
		q.clearClip()
		if q.repeat == player.RepeatOne {
			a.loadLocal(q.current)
		} else if q.current+1 < q.limit() {
			a.loadLocal(q.current + 1)
		} else if len(q.streamingTail) > 0 {
			a.playLocalStreamingTail(0)
		} else if q.repeat == player.RepeatAll {
			a.loadLocal(0)
		}
	case "error":
		q.playing, q.mixing = false, false
		q.clearPlan()
		q.notice = "This local file could not be played."
	}
	if q.playing && a.providerPlaying() {
		q.pauseForProvider()
	} else if e.Kind == "state" && q.playing {
		// Metadata/playing can arrive after the initial model-status probe.
		// A pair is attempted once so periodic state updates cannot spin workers.
		a.planLocalMix()
	}
}
func runLocalSegment(ctx context.Context, run func(context.Context, ...string) ([]byte, error), a, b string, windows ...int) (localMixPlan, []byte, error) {
	var plan localMixPlan
	dir, err := os.MkdirTemp("", "vynero-local-transition-")
	if err != nil {
		return plan, nil, err
	}
	dst := filepath.Join(dir, "segment.wav")
	defer func() { os.Remove(dst); os.Remove(dir) }()
	args := []string{"mix-segment", a, b, dst}
	if len(windows) > 0 && windows[0] > 0 {
		args = append(args, strconv.Itoa(min(30, max(12, windows[0]))))
	}
	raw, err := run(ctx, args...)
	if err != nil {
		return plan, nil, err
	}
	if err = json.Unmarshal(raw, &plan); err != nil {
		return plan, nil, err
	}
	if !plan.OK || plan.Action != "mix-segment" || plan.Pack != "automix" || !plan.AutoMixReady || plan.Results.PlanVersion != 2 {
		return plan, nil, fmt.Errorf("unknown transition plan")
	}
	r := plan.Results
	switch r.ModeID {
	case "beat-blend":
		if !r.BeatMatched || r.Confidence < .55 || r.Confidence > 1 {
			return plan, nil, fmt.Errorf("invalid beat-matched transition")
		}
	case "phrase-blend", "smooth-fallback":
		// Fallbacks deliberately retain the original rate, and must be
		// a real audible bounded overlap (not the older de-click cut).
		if r.BeatMatched || r.Confidence < 0 || r.Confidence > 1 ||
			(r.ModeID == "phrase-blend" && r.Confidence < .55) ||
			r.IncomingSpeed != 1 || r.Release != 0 ||
			r.Transition < 1 || r.Transition > 2.5 ||
			r.IncomingStart < 0 || r.IncomingStart > .8 ||
			math.Abs(r.Overlap-r.Transition) > .0001 ||
			math.Abs(r.IncomingStart+r.Transition-r.ResumeIncoming) > .0001 {
			return plan, nil, fmt.Errorf("invalid adaptive fallback transition")
		}
	default:
		// Do not adopt unrecognized worker modes, including old 18ms cuts.
		return plan, nil, nil
	}
	if r.OutgoingStart < 0 || r.ResumeIncoming <= 0 || r.Transition <= 0 || r.Transition > 16 || r.EndSpeed != 1 || r.PreviewLead != 0 || r.PreviewTail != 0 || math.Abs(r.SecondsRendered-r.Transition) > .0001 {
		return plan, nil, fmt.Errorf("invalid transition cue")
	}
	f, err := os.Open(dst)
	if err != nil {
		return plan, nil, err
	}
	bytes, err := io.ReadAll(io.LimitReader(f, maxLocalPreviewBytes+1))
	f.Close()
	if err != nil {
		return plan, nil, err
	}
	dur, err := checkLocalPreviewWAV(bytes)
	if err != nil || math.Abs(dur.Seconds()-r.Transition) > .025 {
		return plan, nil, fmt.Errorf("invalid transition output")
	}
	return plan, bytes, nil
}
func (a *app) localKeepsAlbumTransition() bool {
	q := &a.localFiles
	if q.current < 0 || q.current+1 >= q.limit() {
		return false
	}
	s, n := q.songs[q.current], q.songs[q.current+1]
	if q.shuffle || strings.TrimSpace(s.meta.Album) == "" || strings.TrimSpace(n.meta.Album) == "" || a.localTrack(s).Album.ID != a.localTrack(n).Album.ID {
		return false
	}
	// Protect an actual consecutive album transition, not arbitrary songs
	// from the same album selected out of order or in shuffle.
	number := func(v string) int {
		first, _, _ := strings.Cut(strings.TrimSpace(v), "/")
		n, _ := strconv.Atoi(strings.TrimSpace(first))
		return n
	}
	track, nextTrack := number(s.meta.TrackNumber), number(n.meta.TrackNumber)
	disc, nextDisc := number(s.meta.DiscNumber), number(n.meta.DiscNumber)
	if track > 0 && nextTrack > 0 {
		return (disc == nextDisc || disc == 0 || nextDisc == 0) && nextTrack == track+1
	}
	// Unknown numbering: preserve the album's original adjacent order.
	return true
}

func (a *app) setLocalAdaptiveTransition(enabled bool) {
	q, m := &a.localFiles, &a.modelPacks
	wasOff := a.settings.LocalAdaptiveTransitionOff
	q.mixEnabled = enabled
	a.settings.LocalAdaptiveTransitionOff = !enabled
	if enabled && wasOff {
		// An explicit re-enable authorizes setup again after cancel or opt-out.
		a.settings.LocalAdaptiveModelDownloadOff = false
		m.autoAttempted = false
	}
	a.settings.save()
	if !enabled {
		if m.automatic {
			m.abort()
		}
		q.clearPlan()
		q.mixStatus = ""
		return
	}
	a.prepareDefaultAdaptiveModels()
	a.planLocalMix()
}

func (a *app) planLocalMix() {
	q := &a.localFiles
	if !q.mixEnabled || q.mixing || !q.playing || q.transport == nil || q.current < 0 {
		return
	}
	if q.karaoke.busy() || q.karaoke.enabled || q.karaoke.asset != 0 {
		q.mixStatus = "Adaptive Transition paused while Karaoke is active."
		return
	}
	if q.repeat == player.RepeatOne {
		q.mixStatus = "Keeping the original transition for this track."
		return
	}
	if q.current+1 >= q.limit() {
		q.mixStatus = "Waiting for the next local track."
		return
	}
	if q.mixWorkerRunning || q.planning || q.clipID != 0 {
		return
	}
	if a.localKeepsAlbumTransition() {
		if q.planning || q.clipID != 0 {
			q.clearPlan()
		}
		q.mixStatus = "Keeping the original transition for this track."
		return
	}
	if !q.mixProbeRequested && !a.modelPacks.known && !a.modelPacks.mixReady && a.modelPacks.operation == "" && !a.localModel.processing && (a.win != nil || a.modelPacks.run != nil) {
		q.mixProbeRequested = true
		a.modelCommand("status", "")
	}
	if a.modelPacks.operation != "" {
		q.mixStatus = "Checking Adaptive Transition models…"
		return
	}
	if !a.modelPacks.mixReady || a.localModel.processing {
		q.mixStatus = "Adaptive Transition model not ready; original tracks will play."
		return
	}
	old, next := q.songs[q.current], q.songs[q.current+1]
	attempt := [3]int{q.gen, old.id, next.id}
	if q.mixAttempt == attempt {
		return
	}
	q.cancelMix()
	q.mixAttempt = attempt
	q.planning = true
	q.mixWorkerRunning = true
	q.mixStatus = "Analyzing next local transition…"
	seq, gen := q.planSeq, q.gen
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	q.cancel = cancel
	run := q.run
	if run == nil {
		run = invokeModelWorker
	}
	post := q.post
	if post == nil {
		post = a.post
	}
	window := int(a.settings.LocalMixWindow)
	go func() {
		plan, b, err := runLocalSegment(ctx, run, old.path, next.path, window)
		cancel()
		post(func() {
			q.mixWorkerRunning = false
			if q.planSeq != seq || q.gen != gen {
				a.planLocalMix()
				return
			}
			q.planning = false
			q.cancel = nil
			s, ok := q.selected()
			if !ok || s.id != old.id || q.current+1 >= q.limit() || q.songs[q.current+1].id != next.id || !q.mixEnabled || q.karaoke.busy() || q.karaoke.enabled || q.karaoke.asset != 0 {
				return
			}
			if err != nil {
				q.mixStatus = "Model transition unavailable; keeping original playback."
				return
			}
			if len(b) == 0 {
				q.mixStatus = "Model transition unavailable; keeping original playback."
				return
			}
			r := plan.Results
			confidence := a.settings.LocalMixConfidence
			tempo := a.settings.LocalMixTempoLimit
			if (a.settings.LocalMixNoFallback && r.ModeID == "smooth-fallback") ||
				(r.ModeID != "smooth-fallback" && r.Confidence*100 < confidence) ||
				(a.settings.LocalMixPhraseOnly && r.ModeID != "phrase-blend") ||
				(tempo > 0 && (r.IncomingSpeed < 1-tempo/100 || r.IncomingSpeed > 1+tempo/100)) {
				q.mixStatus = "Keeping the original transition for this track."
				return
			}
			if q.position >= r.OutgoingStart-.5 || (q.duration > 0 && r.OutgoingStart >= q.duration) {
				q.mixStatus = "Transition was not ready; keeping original playback."
				return
			}
			q.nextID++
			clip := q.nextID
			if err := q.transport.RegisterClip(clip, b); err != nil {
				q.mixStatus = "Model transition unavailable; keeping original playback."
				return
			}
			q.clipID = clip
			q.mixMode = r.ModeID
			q.mixStart, q.mixDuration = r.OutgoingStart, r.Transition
			q.mixPrepared = false
			q.mixStatus = "Preparing next local transition…"
			if !a.registerLocalAt(q.current + 1) {
				q.clearClip()
				q.mixStatus = "Model transition unavailable; keeping original playback."
				return
			}
			q.transport.Send("prepare", q.gen, old.id, next.id, clip, r.OutgoingStart, r.ResumeIncoming, r.Transition)
		})
	}()
}

func (a *app) localFilesPage(c *ui.Context) {
	q := &a.localFiles
	a.initializeLocalQueue()
	a.restoreLocalCatalog()
	list := a.localPageList()
	p := a.pal
	a.scrollPage(c, "local-files-"+a.route.section, func() {
		a.localLibraryHeader(c, list)
		a.localLibraryNav(c, list)
		if q.notice != "" {
			ui.Text(c, l10n.T(q.notice)).TextColor(p.text).FontSize(13)
		}
		if a.localBrowseGroups(c) {
			return
		}
		if a.route.section != "" && list == nil {
			ui.Text(c, l10n.T("No songs in this collection.")).TextColor(p.muted)
			return
		}
		a.localCatalogControls(c, list)

		view := a.localSearchSongs(list)
		ui.Text(c, l10n.Count("songCount", len(view))).Margin(12, 0, 6, 0).FontSize(12).TextColor(p.muted)
		if len(view) == 0 {
			msg := "Choose local songs to get started."
			if list != nil && q.localList(list.ID) != nil {
				msg = "Add songs from your local library to this playlist."
			}
			if a.localSearchActive() {
				msg = "No matching local songs."
			}
			ui.Text(c, l10n.T(msg)).TextColor(p.muted)
			return
		}
		shape := a.localShape()
		// Right-click actions may reorder the active playback snapshot while
		// this frame is building. Render the original row identities instead
		// of reading later indices from the mutated queue.
		rows := make([]localSong, len(view))
		for rowNum, i := range view {
			rows[rowNum] = q.songs[i]
		}
		selected, hasCurrent := q.selected()
		for rowNum, s := range rows {
			tr := a.localTrack(s)
			current := q.active && hasCurrent && s.id == selected.id
			ui.Row(c.Key(s.id)).Gap(6).Height(shape.row).PaddingX(shape.inset).Radius(shape.edge).AlignItems(ui.Center).Children(func() {
				row := ui.ButtonBase(c.Key("local-play-row")).Grow(1).MinWidth(0).Height(shape.row).Gap(shape.gap).PaddingX(4).Radius(shape.edge).AlignItems(ui.Center).FocusRing(true).Label(tr.Name).
					PopoverMenu(a.songItems(&tr, ""), a.frostedContextMenu())
				hovered := row.Hovered()
				bg := ui.Transparent
				if current {
					bg = p.accent.Alpha(.09)
				} else if hovered {
					bg = p.hover
				}
				a.glassHighlight(row, row.AnimateColor("bg", bg, ui.Animation{Duration: 100 * time.Millisecond}))
				row.Children(func() {
					ui.Box(c).Width(26).Center().Children(func() {
						if current && q.playing {
							a.nowPlayingBars(c)
						} else if hovered {
							identityIcon(c, iconPlay).Size(13, 13).TextColor(p.text)
						} else {
							ui.Textf(c, "%d", rowNum+1).FontSize(13).FontFeatures("tnum").TextColor(p.faint)
						}
					})
					a.cover(c.Key("local-art"), tr.Album.PicURL, 96, min(42, shape.row-10), shape.radius)
					ui.Column(c).Grow(3).Basis(0).MinWidth(0).Gap(3).Children(func() {
						name := p.text
						if current {
							name = p.accent
						}
						ui.Text(c, tr.Name).FontWeight(500).TextColor(name).FontSize(14).SingleLine()
						ui.Text(c, tr.ArtistNames()).FontSize(12.5).TextColor(p.muted).SingleLine()
					})
					w, _ := c.Size()
					if w-a.sidebarSize() > 730 {
						ui.Text(c, tr.Album.Name).FontSize(12.5).TextColor(p.muted).Grow(2).Basis(0).MinWidth(0).SingleLine()
					}
					if tr.Duration > 0 {
						ui.Text(c, localTime(float64(tr.Duration)/1000)).Width(44).FontSize(12).TextColor(p.muted).TextAlign(ui.End)
					}
				})
				if row.Clicked() {
					if i := localIndex(q, localID(s.id)); i >= 0 {
						a.playLocalView(list, i, false)
					}
				}
				a.songMenu(c.Key("local-more"), &tr, 14, p.muted)
			})
		}

	})
}
func localTime(sec float64) string { n := int(max(0, sec)); return fmt.Sprintf("%d:%02d", n/60, n%60) }

func (a *app) syncLocalDeckPresentation() {
	q := &a.localFiles
	s, ok := q.selected()
	if !ok || q.transport == nil || q.gen == 0 {
		return
	}
	tr := a.localTrack(s)
	q.transport.Send("meta", q.gen, tr.Name, tr.ArtistNames(), tr.Album.Name)
	mode := player.AutoMixMode(a.settings.AutoMix).Valid()
	if a.localKeepsAlbumTransition() {
		mode = player.MixOff
		if q.mixEnabled && !q.mixing && (q.planning || q.clipID != 0) {
			q.clearPlan()
			q.mixStatus = "Keeping the original transition for this track."
		}
	}
	if q.repeat == player.RepeatOne || q.karaoke.asset != 0 {
		mode = player.MixOff
	}
	lead := player.NormalizeAutoMixLead(a.settings.AutoMixLead)
	if q.sentEndGen != q.gen || q.sentEndMode != string(mode) || q.sentEndLead != lead {
		q.sentEndGen, q.sentEndMode, q.sentEndLead = q.gen, string(mode), lead
		q.transport.Send("ending", q.gen, string(mode), lead)
	}
}
