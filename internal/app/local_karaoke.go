package app

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo/ui"
	"vinyl/internal/l10n"
)

const karaokeMaxFrames = 20 * 60 * 44100

var karaokeMicIcon = strokeIcon(`<rect x="9" y="2.5" width="6" height="12" rx="3"/><path d="M5.5 11.5v1a6.5 6.5 0 0 0 13 0v-1M12 19v3m-3 0h6"/>`)

type localKaraokeState struct {
	running, enabled, switching bool
	job                         *localKaraokeJob
	asset                       int
	dir                         string
	vocals, instruments         float64
	notice                      string
	progress                    int
}
type localKaraokeJob struct {
	cancel context.CancelFunc
	dir    string
	done   chan struct{}
}

func (k *localKaraokeState) busy() bool { return k.running || k.switching }
func (k *localKaraokeState) removeAsset(q *localQueue) {
	if k.asset != 0 && q.transport != nil {
		q.transport.Remove(k.asset)
	}
	k.asset = 0
	if k.dir != "" {
		os.Remove(filepath.Join(k.dir, "mix.wav"))
		os.Remove(k.dir)
		k.dir = ""
	}
	k.enabled, k.switching = false, false
}
func (q *localQueue) clearKaraoke() {
	k := &q.karaoke
	if k.job != nil {
		k.job.cancel()
		select {
		case <-k.job.done:
			os.Remove(filepath.Join(k.job.dir, "mix.wav"))
			os.Remove(k.job.dir)
		default:
		}
	}
	k.removeAsset(q)
	k.notice = ""
	k.progress = 0
}
func (a *app) stopLocalKaraoke() {
	q := &a.localFiles
	k := &q.karaoke
	if k.running && k.job != nil {
		k.job.cancel()
		k.notice = "Cancelling Karaoke…"
		return
	}
	if k.asset != 0 && q.transport != nil {
		k.switching = true
		k.notice = "Restoring the original…"
		q.transport.Send("karaokeOff", q.gen)
	} else {
		q.clearKaraoke()
	}
}

func validateFullKaraoke(path string, raw []byte) (*os.File, error) {
	var r struct {
		OK           bool
		Action, Pack string
		KaraokeReady bool
		Results      struct{ Frames, Stems int }
	}
	if json.Unmarshal(raw, &r) != nil || !r.OK || r.Action != "karaoke-full" || r.Pack != "karaoke" || !r.KaraokeReady || r.Results.Stems != 4 || r.Results.Frames < 44100 || r.Results.Frames > karaokeMaxFrames {
		return nil, fmt.Errorf("invalid full Karaoke response")
	}
	f, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	ok := false
	defer func() {
		if !ok {
			f.Close()
		}
	}()
	st, e := f.Stat()
	if e != nil {
		return nil, e
	}
	var h [68]byte
	n := r.Results.Frames * 8
	if !st.Mode().IsRegular() || st.Size() != int64(68+n) {
		return nil, fmt.Errorf("invalid Karaoke file size")
	}
	if _, e = io.ReadFull(f, h[:]); e != nil {
		return nil, e
	}
	le := binary.LittleEndian
	if string(h[:4]) != "RIFF" || le.Uint32(h[4:]) != uint32(60+n) || string(h[8:16]) != "WAVEfmt " || le.Uint32(h[16:]) != 40 || le.Uint16(h[20:]) != 0xfffe || le.Uint16(h[22:]) != 4 || le.Uint32(h[24:]) != 44100 || le.Uint32(h[28:]) != 352800 || le.Uint16(h[32:]) != 8 || le.Uint16(h[34:]) != 16 || le.Uint16(h[36:]) != 22 || le.Uint16(h[38:]) != 16 || le.Uint32(h[40:]) != 0x33 || string(h[44:60]) != string([]byte{1, 0, 0, 0, 0, 0, 16, 0, 128, 0, 0, 170, 0, 56, 155, 113}) || string(h[60:64]) != "data" || le.Uint32(h[64:]) != uint32(n) {
		return nil, fmt.Errorf("invalid synchronized Karaoke PCM format")
	}
	ok = true
	return f, nil
}

func (a *app) prepareLocalKaraoke() {
	q := &a.localFiles
	k := &q.karaoke
	s, ok := q.selected()
	if !ok || !q.active || q.transport == nil || q.gen == 0 || k.busy() || k.asset != 0 || q.mixing || q.mixWorkerRunning || a.localModel.processing || a.modelPacks.operation != "" || !a.modelPacks.karaokeReady {
		return
	}
	if !validLocalLibraryFile(s.path) || q.duration < 1 || q.duration > 20*60 {
		k.notice = "Karaoke requires a local song between 1 second and 20 minutes."
		return
	}
	dir, err := os.MkdirTemp("", "vynero-karaoke-")
	if err != nil {
		k.notice = "Could not prepare Karaoke; original playback continues."
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Minute)
	job := &localKaraokeJob{cancel: cancel, dir: dir, done: make(chan struct{})}
	k.job, k.running, k.notice, k.progress = job, true, "Preparing vocals and instruments for the full song…", 0
	k.vocals, k.instruments = 100, 100
	q.clearPlan()
	gen, id, duration := q.gen, s.id, q.duration
	post := q.post
	if post == nil {
		post = a.post
	}
	run := q.run
	if run == nil {
		run = invokeModelWorker
	}
	dst := filepath.Join(dir, "mix.wav")
	go func() {
		tickerDone := make(chan struct{})
		go func() {
			ticker := time.NewTicker(time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-tickerDone:
					return
				case <-ctx.Done():
					return
				case <-ticker.C:
					if st, e := os.Stat(dst); e == nil {
						pct := int(math.Min(99, 100*float64(max(0, st.Size()-68))/(duration*44100*8)))
						post(func() {
							if k.job == job && k.running {
								k.progress = pct
							}
						})
					}
				}
			}
		}()
		raw, e := run(ctx, "karaoke-full", s.path, dst)
		close(tickerDone)
		ctxErr := ctx.Err()
		var f *os.File
		if e == nil && ctxErr == nil {
			f, e = validateFullKaraoke(dst, raw)
			if f != nil {
				f.Close()
			}
		}
		// Cancellation is not a successful preparation even when close finishes.
		if ctxErr != nil || e != nil || f == nil {
			if f != nil {
				f.Close()
			}
			os.Remove(dst)
			os.Remove(dir)
		}
		close(job.done)
		post(func() {
			defer cancel()
			k.running = false
			k.job = nil
			current, valid := q.selected()
			if ctx.Err() != nil || ctxErr != nil || !valid || !q.active || q.gen != gen || current.id != id || q.transport == nil || e != nil || f == nil {
				if f != nil {
					f.Close()
				}
				os.Remove(dst)
				os.Remove(dir)
				if ctxErr == context.Canceled || ctx.Err() == context.Canceled {
					if q.active && q.gen == gen && valid && current.id == id {
						k.notice = "Karaoke cancelled."
					} else {
						k.notice = ""
					}
				} else {
					k.notice = "Could not prepare Karaoke; original playback continues."
				}
				a.planLocalMix()
				return
			}
			f, e = validateFullKaraoke(dst, raw)
			if e != nil {
				os.Remove(dst)
				os.Remove(dir)
				k.notice = "Could not prepare Karaoke; original playback continues."
				a.planLocalMix()
				return
			}
			q.nextID++
			asset := q.nextID
			if e = q.transport.RegisterFile(asset, f); e != nil {
				f.Close()
				os.Remove(dst)
				os.Remove(dir)
				k.notice = "Could not prepare Karaoke; original playback continues."
				a.planLocalMix()
				return
			}
			k.asset, k.dir, k.switching = asset, dir, true
			k.notice = "Opening prepared Karaoke audio…"
			q.transport.Send("karaoke", gen, id, asset, k.vocals/100, k.instruments/100)
		})
	}()
}

func (a *app) localKaraokeControl(c *ui.Context, scope string, color ui.Color) {
	q, p := &a.localFiles, a.pal
	k := &q.karaoke
	local := a.localPresentationActive()
	if !crossfadeHere {
		return
	}
	if scope == "bar" && a.nowPlaying {
		return
	}
	b := iconButton(c.Key("karaoke-"+scope), karaokeMicIcon, 16, color, l10n.T("Karaoke"))
	if local && (k.enabled || k.busy()) {
		b.TextColor(p.accent)
	}
	open := ui.Local(b, "karaoke-popover-"+scope, func() bool { return false })
	if b.Clicked() {
		*open = !*open
	}
	if (scope == "bar" && a.nowPlaying) || (scope == "np" && !a.nowPlaying) {
		*open = false
		return
	}
	ui.PopoverBase(c.Key("karaoke-panel-"+scope), b, open, func(panel ui.Element) {
		if scope == "bar" {
			panel.AttachTo(b, ui.AnchorTop, ui.AnchorBottom)
		} else {
			panel.AttachTo(b, ui.AnchorBottom, ui.AnchorTop)
		}
		panel.Width(280).Radius(12).Padding(12).Gap(8).Background(p.sidebar).Border(1, p.hairline).TextColor(p.text).Label(l10n.T("Karaoke"))
		ui.Text(c, l10n.T("Karaoke")).FontSize(16).FontWeight(700)
		volumeLabel := l10n.T("Volume")
		if !local {
			volumeLabel = l10n.T("Master volume")
		}
		mix := a.volume * 100
		ui.Row(c.Key("mix-level")).AlignItems(ui.Center).Children(func() {
			ui.Text(c, volumeLabel).Grow(1).FontSize(12)
			ui.Textf(c, "%d%%", int(mix)).FontSize(12).FontFeatures("tnum")
		})
		if ui.Slider(c.Key("mix-slider"), &mix, 0, 100).Step(1).FillWidth().Label(volumeLabel).Changed() {
			a.setVolume(mix / 100)
			a.changed()
		}
		if !local {
			// These are view-local demonstration controls, not streaming DSP.
			// Never pass them to the player, worker, or local stem state.
			levels := ui.Local(b, "karaoke-display-levels-"+scope, func() [2]float64 { return [2]float64{100, 100} })
			for i, label := range []string{"Vocals", "Instruments"} {
				value := &(*levels)[i]
				ui.Row(c.Key("display-" + label)).AlignItems(ui.Center).Children(func() {
					ui.Text(c, l10n.T(label)).Grow(1).FontSize(12)
					ui.Textf(c, "%d%%", int(*value)).FontSize(12).FontFeatures("tnum")
				})
				ui.Slider(c.Key("display-"+label+"-slider"), value, 0, 100).Step(1).FillWidth().Label(l10n.T(label))
			}
			ui.Text(c, l10n.T("Stem separation applies to prepared local songs. Streaming audio is unchanged.")).FontSize(11).TextColor(p.muted)
			return
		}
		if k.enabled {
			levels := []struct {
				label string
				v     *float64
			}{{"Vocals", &k.vocals}, {"Instruments", &k.instruments}}
			for _, level := range levels {
				ui.Row(c.Key(level.label)).AlignItems(ui.Center).Children(func() {
					ui.Text(c, l10n.T(level.label)).Grow(1).FontSize(12)
					ui.Textf(c, "%d%%", int(*level.v)).FontSize(12).FontFeatures("tnum")
				})
				if ui.Slider(c.Key(level.label+"-slider"), level.v, 0, 100).Step(1).FillWidth().Label(l10n.T(level.label)).Disabled(k.switching).Changed() {
					q.transport.Send("karaokeLevels", q.gen, k.vocals/100, k.instruments/100)
				}
			}
			ui.Text(c, l10n.T("Adaptive transitions resume when Karaoke is turned off.")).FontSize(11).TextColor(p.muted)
			if motionButton(c.Key("off"), l10n.T("Turn off Karaoke")).Disabled(k.switching).Clicked() {
				a.stopLocalKaraoke()
			}
		} else if k.running {
			ui.Text(c, l10n.T("Preparing vocals and instruments for the full song…")).FontSize(12).TextColor(p.muted)
			ui.Textf(c, "%d%%", k.progress).FontSize(14).FontWeight(650)
			if motionButton(c.Key("cancel"), l10n.T("Cancel")).Clicked() {
				a.stopLocalKaraoke()
			}
		} else if k.switching {
			if motionButton(c.Key("cancel-opening"), l10n.T("Cancel")).Clicked() {
				a.stopLocalKaraoke()
			}
		} else if !a.modelPacks.karaokeReady {
			ui.Text(c, l10n.T("Requires the verified Karaoke model pack.")).FontSize(12).TextColor(p.muted)
			if motionButton(c.Key("check"), l10n.T("Check model status")).Disabled(a.modelPacks.operation != "" || q.mixWorkerRunning).Clicked() {
				a.modelCommand("status", "")
			}
			if a.modelPacks.known && !a.modelPacks.karaokeReady && motionButton(c.Key("install"), l10n.T("Download karaoke models")).Disabled(a.modelPacks.operation != "" || q.mixWorkerRunning).Clicked() {
				a.modelCommand("install", "karaoke")
			}
		} else {
			ui.Text(c, l10n.T("Prepare this entire local song before adjusting vocals and instruments. Playback continues while the model works.")).FontSize(12).TextColor(p.muted)
			blocked := k.switching || q.mixing || q.mixWorkerRunning || a.localModel.processing || a.modelPacks.operation != "" || q.duration < 1 || q.duration > 20*60
			if motionPrimaryButton(c.Key("prepare"), l10n.T("Prepare Karaoke")).Disabled(blocked).Clicked() {
				a.prepareLocalKaraoke()
			}
			if q.mixWorkerRunning || q.mixing {
				ui.Text(c, l10n.T("Wait for the current model transition to finish.")).FontSize(11).TextColor(p.muted)
			}
		}
		if k.notice != "" {
			ui.Text(c, l10n.T(k.notice)).FontSize(12).TextColor(p.muted)
		}
		if a.modelPacks.operation != "" {
			ui.Text(c, l10n.T("Working…")).FontSize(11).TextColor(p.muted)
		}
	})
}
