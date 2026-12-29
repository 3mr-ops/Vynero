//go:build (windows || linux) && amd64

package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/signal"
	"time"
)

type response struct {
	OK      bool           `json:"ok"`
	Action  string         `json:"action"`
	Pack    string         `json:"pack"`
	Auto    bool           `json:"automixReady"`
	Karaoke bool           `json:"karaokeReady"`
	Message string         `json:"message"`
	Results map[string]any `json:"results,omitempty"`
}

func dispatch(ctx context.Context, args []string, notices string) (r response, err error) {
	dir, e := baseDir()
	if e != nil {
		return r, e
	}
	if len(args) == 0 {
		return r, errors.New("use status, install, test, analyze, or karaoke-preview")
	}
	r.Action = args[0]
	defer func() {
		rt := runtimeReady(dir)
		r.Auto = rt && ready(dir, "automix")
		r.Karaoke = rt && ready(dir, "karaoke")
		r.OK = err == nil
		if err != nil {
			r.Message = err.Error()
		}
	}()
	if r.Action == "status" {
		if len(args) != 1 {
			return r, errors.New("status does not take arguments")
		}
		r.Message = "Optional model status checked on disk."
		return r, nil
	}
	if r.Action == "install" {
		if len(args) != 2 {
			return r, errors.New("choose automix or karaoke")
		}
		r.Pack = args[1]
		if e := install(ctx, dir, r.Pack, notices); e != nil {
			return r, e
		}
		r.Message = "Verified optional model pack installed."
		return r, nil
	}
	var a pcm
	var out string
	stem := "accompaniment"
	switch r.Action {
	case "test":
		if len(args) != 2 {
			return r, errors.New("choose automix or karaoke")
		}
		r.Pack = args[1]
		if _, e = pack(r.Pack); e != nil {
			return r, e
		}
		n := 12 * rate
		if r.Pack == "karaoke" {
			n = stemSamples
		}
		a = generated(n)
	case "mix-preview", "mix-segment", "queue-transition":
		if len(args) != 4 && (r.Action != "mix-segment" || len(args) != 5) {
			return r, errors.New("select two local WAV, MP3 or FLAC tracks and a new preview WAV destination")
		}
		r.Pack = "automix"
	case "analyze":
		if len(args) != 2 {
			return r, errors.New("select an authorized local WAV, MP3 or FLAC")
		}
		r.Pack = "automix"
		a, _, e = audioWindow(args[1], 20*rate, false)
	case "karaoke-full":
		if len(args) != 3 {
			return r, errors.New("select a local song and new temporary WAV destination")
		}
		r.Pack = "karaoke"
	case "karaoke-preview":
		if len(args) == 4 && args[2] == "vocals" {
			stem = "vocals"
		} else if len(args) != 3 {
			return r, errors.New("select a local WAV, MP3 or FLAC and a new preview WAV destination")
		}
		r.Pack = "karaoke"
		a, _, e = audioWindow(args[1], stemSamples, false)
		out = args[len(args)-1]
	default:
		return r, errors.New("unknown command")
	}
	if e != nil {
		return r, e
	}
	if !ready(dir, r.Pack) {
		return r, fmt.Errorf("install the %s pack first", r.Pack)
	}
	t, done, e := native(dir)
	if e != nil {
		return r, e
	}
	defer done()
	start := time.Now()
	if r.Action == "mix-preview" || r.Action == "mix-segment" || r.Action == "queue-transition" {
		r.Results, r.Message, e = mixResult(t, dir, args[1:], r.Action == "mix-preview")
		if e != nil {
			return r, e
		}
		r.Results["elapsedMs"] = time.Since(start).Milliseconds()
		return r, nil
	}
	if r.Action == "karaoke-full" {
		n, e := renderKaraokeFull(ctx, args[1], args[2], func(a pcm) (pcm, error) {
			_, instrument, e := karaoke(t, dir, a)
			return instrument, e
		})
		if e != nil {
			return r, e
		}
		r.Results = map[string]any{"frames": n, "secondsAnalyzed": float64(n) / rate, "stems": 4, "elapsedMs": time.Since(start).Milliseconds()}
		r.Message = "Prepared synchronized full-song accompaniment and original."
		return r, nil
	}
	seconds := float64(len(a.l)) / rate
	r.Results = map[string]any{"secondsAnalyzed": seconds}
	if r.Pack == "automix" {
		x, e := automix(t, dir, a)
		if e != nil {
			return r, e
		}
		mx := 0.
		for _, v := range x.voice {
			mx = math.Max(mx, v)
		}
		r.Results["beatCount"] = len(x.beats)
		r.Results["downbeatCount"] = len(x.down)
		r.Results["bpm"] = x.bpm
		r.Results["vocalMax"] = mx
		if r.Action == "analyze" {
			r.Results["beatSeconds"] = x.beats
			r.Results["downbeatSeconds"] = x.down
			r.Results["vocalCurve"] = x.voice
			r.Results["vocalHopSeconds"] = 1024. / rate
		}
		name := "local audio"
		if r.Action == "test" {
			name = "synthetic 120 BPM click track"
		}
		r.Message = fmt.Sprintf("Analyzed %.1f s of %s: %d beats, %d downbeats, %.1f BPM; vocal activity %.0f%% peak.", seconds, name, len(x.beats), len(x.down), x.bpm, 100*mx)
	} else {
		v, i, e := karaoke(t, dir, a)
		if e != nil {
			return r, e
		}
		vr, ir := rms(v), rms(i)
		r.Results["stems"] = 4
		r.Results["vocalRMS"] = vr
		r.Results["instrumentalRMS"] = ir
		if out != "" {
			r.Results["outputStem"] = stem
			mix := i
			if stem == "vocals" {
				mix = v
			}
			if e = writeNewWAV(out, mix); e != nil {
				return r, e
			}
			r.Message = fmt.Sprintf("Created a %.1f-second %s preview; source unchanged.", seconds, stem)
		} else {
			r.Message = fmt.Sprintf("Four-stem model ran on %.1f s of synthetic percussion; reconstructed vocals and instrumental.", seconds)
		}
	}
	r.Results["elapsedMs"] = time.Since(start).Milliseconds()
	return r, nil
}

// Run starts one bounded worker command. The caller supplies the embedded notice
// and an output pipe; no UI/profile/updater is started.
func Run(args []string, out io.Writer, notices string) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	r, e := dispatch(ctx, args, notices)
	if e != nil && r.Message == "" {
		r.Message = e.Error()
	}
	if err := json.NewEncoder(out).Encode(r); err != nil || e != nil {
		return 1
	}
	return 0
}
