package app

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"vinyl/internal/l10n"
)

const maxLocalPreviewBytes = 8 * 1024 * 1024

type localPreviewResult struct {
	Action  string `json:"action"`
	OK      bool   `json:"ok"`
	Pack    string `json:"pack"`
	Results struct {
		SecondsRendered float64 `json:"secondsRendered"`
		SecondsAnalyzed float64 `json:"secondsAnalyzed"`
		OverlapSeconds  float64 `json:"overlapSeconds"`
		OutgoingBPM     float64 `json:"outgoingBpm"`
		IncomingBPM     float64 `json:"incomingBpm"`
		IncomingSpeed   float64 `json:"incomingSpeed"`
		Mode            string  `json:"mode"`
		ModeID          string  `json:"modeId"`
		Confidence      float64 `json:"confidence"`
		OutputStem      string  `json:"outputStem"`
		PlanVersion     int     `json:"planVersion"`
		Stems           int     `json:"stems"`
	} `json:"results"`
	AutoMixReady bool `json:"automixReady"`
	KaraokeReady bool `json:"karaokeReady"`
}

type localModelPreview struct {
	outgoing, incoming, karaoke string
	vocalsOnly                  bool
	picking, processing, saving bool
	cancelling                  bool
	cancel                      context.CancelFunc
	notice                      string
	result                      localPreviewResult
	data                        []byte
	duration                    time.Duration
	auditioning                 bool
	stopSound                   func()
	playID                      uint64
	timer                       *time.Timer
	// These are injectable boundaries for the real UI regression tests.
	run    func(context.Context, ...string) ([]byte, error)
	choose func(*app, string, func(string, error))
	save   func(*app, []byte, func(bool, error))
	sound  func([]byte, float64) (func(), error)
	post   func(func())
}

func (p *localModelPreview) stopAudition() {
	p.playID++
	if p.timer != nil {
		p.timer.Stop()
		p.timer = nil
	}
	if p.stopSound != nil {
		p.stopSound()
		p.stopSound = nil
	}
	p.auditioning = false
}
func (p *localModelPreview) clear() {
	p.stopAudition()
	p.data = nil
	p.duration = 0
	p.result = localPreviewResult{}
}
func (p *localModelPreview) abort() {
	if p.cancel != nil {
		p.cancelling = true
		p.cancel()
	}
}
func (p *localModelPreview) close()     { p.abort(); p.clear() }
func (p *localModelPreview) busy() bool { return p.picking || p.processing || p.saving }

func localPreviewPath(path string) bool {
	return filepath.IsAbs(path) && !strings.HasPrefix(path, "//") && !strings.HasPrefix(path, `\`) && !strings.Contains(path, "://")
}
func localFileAllowed(path string) bool {
	if !localPreviewPath(path) {
		return false
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".wav", ".mp3", ".flac":
		return true
	}
	return false
}

func chooseLocalWAV(a *app, title string, got func(string, error)) {
	parent := a.win
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: parent, Title: title, Filters: []mygo.FileFilter{{Name: "Audio (WAV, MP3, FLAC)", Extensions: []string{"wav", "mp3", "flac"}}}})
		path := ""
		if err == nil && len(paths) == 1 {
			path = paths[0]
		}
		a.post(func() { got(path, err) })
	}()
}
func saveLocalWAV(a *app, data []byte, got func(bool, error)) {
	parent := a.win
	title := l10n.T("Save preview WAV")
	go func() {
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: parent, Title: title, DefaultPath: "Vynero-preview.wav", Filters: []mygo.FileFilter{{Name: "WAV", Extensions: []string{"wav"}}}})
		if err == nil && path != "" {
			err = writeLocalPreviewWAV(path, data)
		}
		a.post(func() { got(path != "" && err == nil, err) })
	}()
}

// The worker writes only its own validated PCM16 stereo RIFF output. Accept
// exactly that short bounded format before passing a memory buffer to WinMM.
func checkLocalPreviewWAV(b []byte) (time.Duration, error) {
	if len(b) < 44 || len(b) > maxLocalPreviewBytes ||
		string(b[:4]) != "RIFF" || string(b[8:16]) != "WAVEfmt " || string(b[36:40]) != "data" ||
		binary.LittleEndian.Uint32(b[4:8]) != uint32(len(b)-8) || binary.LittleEndian.Uint32(b[16:20]) != 16 ||
		binary.LittleEndian.Uint16(b[20:22]) != 1 || binary.LittleEndian.Uint16(b[22:24]) != 2 ||
		binary.LittleEndian.Uint32(b[24:28]) != 44100 || binary.LittleEndian.Uint32(b[28:32]) != 176400 ||
		binary.LittleEndian.Uint16(b[32:34]) != 4 || binary.LittleEndian.Uint16(b[34:36]) != 16 ||
		int(binary.LittleEndian.Uint32(b[40:44])) != len(b)-44 || (len(b)-44)%4 != 0 || len(b) == 44 {
		return 0, errors.New("invalid preview PCM16 WAV")
	}
	return time.Duration(int64(len(b)-44) * int64(time.Second) / 176400), nil
}
func writeLocalPreviewWAV(path string, b []byte) error {
	if _, err := checkLocalPreviewWAV(b); err != nil {
		return err
	}
	if filepath.Ext(path) == "" {
		path += ".wav"
	}
	if !localPreviewPath(path) || !strings.EqualFold(filepath.Ext(path), ".wav") || !localPreviewDisk(path) {
		return errors.New("select a new local WAV destination")
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	if n, err := f.Write(b); err != nil || n != len(b) {
		f.Close()
		os.Remove(path)
		if err != nil {
			return err
		}
		return io.ErrShortWrite
	}
	if err := f.Close(); err != nil {
		os.Remove(path)
		return err
	}
	return nil
}
func parseLocalPreview(raw []byte, action string, b []byte) (localPreviewResult, time.Duration, error) {
	var r localPreviewResult
	dur, err := checkLocalPreviewWAV(b)
	if err != nil {
		return r, 0, err
	}
	if err = json.Unmarshal(raw, &r); err != nil {
		return r, 0, err
	}
	if !r.OK || r.Action != action {
		return r, 0, errors.New("worker response mismatch")
	}
	var sec float64
	if action == "mix-preview" {
		sec = r.Results.SecondsRendered
		if r.Pack != "automix" || !r.AutoMixReady || r.Results.OverlapSeconds <= 0 || r.Results.OverlapSeconds > sec ||
			(r.Results.PlanVersion != 2 || (r.Results.ModeID != "beat-blend" && r.Results.ModeID != "phrase-cut" && r.Results.ModeID != "clean-cut" && r.Results.ModeID != "phrase-blend" && r.Results.ModeID != "smooth-fallback")) {
			return r, 0, errors.New("invalid model transition result")
		}
	} else if action == "karaoke-preview" {
		sec = r.Results.SecondsAnalyzed
		if r.Pack != "karaoke" || !r.KaraokeReady || r.Results.Stems != 4 {
			return r, 0, errors.New("invalid stem result")
		}
	} else {
		return r, 0, errors.New("unknown preview action")
	}
	if math.Abs(sec-dur.Seconds()) > .02 || sec <= 0 || sec > 45 {
		return r, 0, errors.New("preview length mismatch")
	}
	return r, dur, nil
}
func runLocalModel(ctx context.Context, run func(context.Context, ...string) ([]byte, error), action string, paths []string) (localPreviewResult, []byte, time.Duration, error) {
	var none localPreviewResult
	// Private worker output, never written beside input media or to a user path.
	dir, err := os.MkdirTemp("", "vynero-model-preview-")
	if err != nil {
		return none, nil, 0, err
	}
	dst := filepath.Join(dir, "preview.wav")
	defer func() { os.Remove(dst); os.Remove(dir) }()
	args := append([]string{action}, paths...)
	args = append(args, dst)
	raw, err := run(ctx, args...)
	if err != nil {
		var r struct{ Message string }
		if json.Unmarshal(raw, &r) == nil && r.Message != "" {
			return none, nil, 0, errors.New(r.Message)
		}
		return none, nil, 0, err
	}
	f, err := os.Open(dst)
	if err != nil {
		return none, nil, 0, err
	}
	b, err := io.ReadAll(io.LimitReader(f, maxLocalPreviewBytes+1))
	f.Close()
	if err != nil {
		return none, nil, 0, err
	}
	r, dur, err := parseLocalPreview(raw, action, b)
	if err != nil {
		return none, nil, 0, err
	}
	return r, b, dur, nil
}
func (a *app) chooseModelFile(slot *string, title string) {
	p := &a.localModel
	if p.busy() {
		return
	}
	p.picking = true
	pick := p.choose
	if pick == nil {
		pick = chooseLocalWAV
	}
	pick(a, title, func(path string, err error) {
		p.picking = false
		if err != nil {
			p.notice = "Could not open the file chooser."
			return
		}
		if path == "" {
			return
		}
		if !localFileAllowed(path) {
			p.notice = "Choose a local WAV, MP3 or FLAC file."
			return
		}
		if *slot != path {
			p.clear()
			*slot = path
		}
		p.notice = ""
	})
}
func (a *app) generateModelPreview(action string) {
	p := &a.localModel
	if p.busy() || (a.localFiles.planning || a.localFiles.mixWorkerRunning || a.localFiles.karaoke.busy()) || a.modelPacks.operation != "" {
		return
	}
	var paths []string
	switch action {
	case "mix-preview":
		if !a.modelPacks.mixReady {
			return
		}
		paths = []string{p.outgoing, p.incoming}
	case "karaoke-preview":
		if !a.modelPacks.karaokeReady {
			return
		}
		paths = []string{p.karaoke}
	default:
		return
	}
	for _, path := range paths {
		if !localFileAllowed(path) {
			return
		}
	}
	if action == "karaoke-preview" && p.vocalsOnly {
		paths = append(paths, "vocals")
	}
	p.clear()
	p.processing = true
	p.cancelling = false
	p.notice = ""
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	p.cancel = cancel
	run := p.run
	if run == nil {
		run = invokeModelWorker
	}
	post := p.post
	if post == nil {
		post = a.post
	}
	go func() {
		r, b, dur, err := runLocalModel(ctx, run, action, paths)
		cancelled, timedOut := ctx.Err() == context.Canceled, ctx.Err() == context.DeadlineExceeded
		cancel()
		post(func() {
			cancelled = cancelled || p.cancelling
			p.processing, p.cancelling, p.cancel = false, false, nil
			defer a.planLocalMix()
			if cancelled {
				p.notice = "Local preview cancelled."
				return
			}
			if timedOut {
				p.notice = "Local preview timed out."
				return
			}
			if err != nil {
				p.notice = modelPreviewError(err)
				return
			}
			p.result, p.data, p.duration = r, b, dur
			p.notice = ""
		})
	}()
}
func (a *app) auditionModelPreview() {
	p := &a.localModel
	if p.busy() || a.localFiles.playing || len(p.data) == 0 {
		return
	}
	selected := &p.data[0]
	a.afterProviderPause(func() {
		if !p.busy() && len(p.data) > 0 && &p.data[0] == selected && !a.localFiles.playing {
			a.startModelAudition()
		}
	})
}
func (a *app) startModelAudition() {
	p := &a.localModel
	if len(p.data) == 0 {
		return
	}
	p.stopAudition()
	a.pl.StopAutoMixPreview()
	play := p.sound
	if play == nil {
		play = playLocalPreviewWAV
	}
	stop, err := play(p.data, a.pl.Volume())
	if err != nil {
		p.notice = "Could not play the local preview."
		return
	}
	p.stopSound, p.auditioning, p.notice = stop, true, ""
	id := p.playID
	post := p.post
	if post == nil {
		post = a.post
	}
	p.timer = time.AfterFunc(p.duration+150*time.Millisecond, func() {
		post(func() {
			if p.playID == id {
				p.stopAudition()
			}
		})
	})
}
func (a *app) saveModelPreview() {
	p := &a.localModel
	if p.busy() || len(p.data) == 0 {
		return
	}
	p.saving = true
	save := p.save
	if save == nil {
		save = saveLocalWAV
	}
	save(a, p.data, func(ok bool, err error) {
		p.saving = false
		if err != nil {
			p.notice = "Could not save preview. Choose a new local WAV filename."
		} else if ok {
			p.notice = "Preview saved."
		}
	})
}

func (a *app) localModelRows(c *ui.Context, row func(string, string, func())) {
	p := &a.localModel
	blocked := p.busy() || (a.localFiles.planning || a.localFiles.mixWorkerRunning || a.localFiles.karaoke.busy()) || a.modelPacks.operation != ""
	row(l10n.T("Local audio previews"), l10n.T("Choose local WAV, MP3 or FLAC files. Generate a preview while listening, then choose Listen to preview. Nothing is uploaded."), func() {})
	row(l10n.T("Adaptive Transition preview"), l10n.T("Analyzes the outgoing and incoming cue regions. Renders a phrase-aligned DJ blend with complementary bass exchange, or a deliberate cut when the beat grids are unreliable."), func() {})
	for _, item := range []struct {
		id, label, button string
		slot              *string
	}{
		{"out", "Outgoing song", "Choose outgoing audio", &p.outgoing}, {"in", "Incoming song", "Choose incoming audio", &p.incoming},
	} {
		status := l10n.T("No file selected")
		if *item.slot != "" {
			status = filepath.Base(*item.slot)
		}
		row(l10n.T(item.label), status, func() {
			if motionButton(c.Key("local-pick-"+item.id), l10n.T(item.button)).Disabled(p.busy()).Clicked() {
				a.chooseModelFile(item.slot, l10n.T(item.button))
			}
		})
	}
	row(l10n.T("Build transition"), l10n.T("Requires the verified Adaptive Transition model pack."), func() {
		if motionButton(c.Key("local-gen-mix"), l10n.T("Generate transition preview")).Disabled(blocked || !a.modelPacks.mixReady || p.outgoing == "" || p.incoming == "").Clicked() {
			a.generateModelPreview("mix-preview")
		}
	})
	row(l10n.T("Model-powered Karaoke"), l10n.T("Separates four stems and creates an accompaniment preview of up to 7.8 seconds from the start of the selected file. Vocal removal may leave artifacts."), func() {})
	status := l10n.T("No file selected")
	if p.karaoke != "" {
		status = filepath.Base(p.karaoke)
	}
	row(l10n.T("Karaoke song"), status, func() {
		if motionButton(c.Key("local-pick-karaoke"), l10n.T("Choose karaoke audio")).Disabled(p.busy()).Clicked() {
			a.chooseModelFile(&p.karaoke, l10n.T("Choose karaoke audio"))
		}
	})
	row(l10n.T("Preview output"), "", func() { a.karaokeOutputButtons(c) })
	row(l10n.T("Build accompaniment"), l10n.T("Requires the verified Karaoke model pack."), func() {
		if motionButton(c.Key("local-gen-karaoke"), l10n.T("Generate karaoke preview")).Disabled(blocked || !a.modelPacks.karaokeReady || p.karaoke == "").Clicked() {
			a.generateModelPreview("karaoke-preview")
		}
	})
	if p.processing {
		hint := l10n.T("Analyzing selected audio locally…")
		if p.cancelling {
			hint = l10n.T("Cancelling model operation…")
		}
		row(l10n.T("Local model progress"), hint, func() {
			if motionButton(c.Key("local-cancel"), l10n.T("Cancel")).Disabled(p.cancelling).Clicked() {
				p.abort()
			}
		})
	}
	if len(p.data) > 0 {
		hint := fmt.Sprintf(l10n.T("Instrumental preview · %.1f seconds · 4 stems"), p.duration.Seconds())
		if p.result.Results.OutputStem == "vocals" {
			hint = fmt.Sprintf(l10n.T("Vocals preview · %.1f seconds"), p.duration.Seconds())
		}
		if p.result.Action == "mix-preview" {
			mode := l10n.T("Beat-aligned DJ blend (bass exchange)")
			switch p.result.Results.ModeID {
			case "phrase-blend":
				mode = l10n.T("Phrase-aware filtered blend (original tempo)")
			case "smooth-fallback":
				mode = l10n.T("Smooth fallback blend (original tempo)")
			case "phrase-cut":
				mode = l10n.T("Phrase-aligned cut (tempo differs)")
			case "clean-cut":
				mode = l10n.T("Clean cut (weak grid)")
			}
			hint = fmt.Sprintf(l10n.T("%s · %.1f seconds · %.1f to %.1f BPM · %.1f s overlap"), mode, p.duration.Seconds(), p.result.Results.OutgoingBPM, p.result.Results.IncomingBPM, p.result.Results.OverlapSeconds)
		}
		row(l10n.T("Local preview ready"), hint, func() {
			if p.auditioning {
				if motionButton(c.Key("local-stop"), l10n.T("Stop preview")).Clicked() {
					p.stopAudition()
				}
			} else if motionButton(c.Key("local-audition"), l10n.T("Listen to preview")).Disabled(blocked || a.localFiles.playing).Clicked() {
				a.auditionModelPreview()
			}
			if motionButton(c.Key("local-save"), l10n.T("Save preview WAV")).Disabled(p.busy()).Clicked() {
				a.saveModelPreview()
			}
			if motionButton(c.Key("local-clear"), l10n.T("Clear preview")).Disabled(p.busy()).Clicked() {
				p.clear()
			}
		})
	}
	if p.notice != "" {
		row(l10n.T("Local audio previews"), l10n.T(p.notice), func() {})
	}
}
