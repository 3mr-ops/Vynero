//go:build windows

package player

import (
	"context"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"
)

// TestLocalKaraokeWebView exercises the actual hidden WebView2 renderer.
// It registers only generated silent-to-listener test tones in a disposable
// profile. No real user file, provider session, or network audio is opened.
func TestLocalKaraokeWebView(t *testing.T) {
	if os.Getenv("VYNERO_KARAOKE_NATIVE") != "1" {
		t.Skip("requires explicit native WebView2 QA run")
	}
	d, e := NewLocalDeck(nil)
	if e != nil {
		t.Fatal(e)
	}
	defer d.Close()
	for i, packed := range []bool{false, true} {
		f := syntheticKaraokeWAV(t, packed)
		if e = d.RegisterFile(i+1, f); e != nil {
			f.Close()
			t.Fatal(e)
		}
	}
	select {
	case <-d.ready:
	case <-time.After(20 * time.Second):
		t.Fatal("native renderer not ready")
	}
	eval := func(js string) any {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		value, e := d.win.Page().EvalContext(ctx, js)
		if e != nil {
			t.Fatalf("%s: %v", js, e)
		}
		return value
	}
	wait := func(js string) {
		t.Helper()
		deadline := time.Now().Add(14 * time.Second)
		for time.Now().Before(deadline) {
			if eval(js) == true {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatalf("native condition: %s", js)
	}
	d.Send("volume", 0)
	d.Send("load", 1, 1, 1, true)
	wait("base && base.currentTime>1 && !base.paused")
	d.Send("karaoke", 1, 1, 2, 1., 1.)
	wait("!!(base && base._karaoke && !base.paused)")
	// Disconnect audible output before unmuting the synthetic media element.
	eval(`(()=>{const ctx=localAudioContext,k=base._karaoke;k.original.disconnect(ctx.destination);k.instrument.disconnect(ctx.destination);
 window.probe=ctx.createAnalyser();probe.fftSize=4096;probe.smoothingTimeConstant=0;
 k.original.connect(probe);k.instrument.connect(probe);const mute=ctx.createGain();mute.gain.value=0;probe.connect(mute);mute.connect(ctx.destination);
 base.volume=1;return true})()`)
	for _, tc := range []struct {
		v, i  float64
		check string
	}{
		{1, 1, "p440>-55&&p880>-55"}, {0, 1, "p880>-55&&p440<p880-30"}, {1, 0, "p440>-60&&p880<p440-30"}, {0, 0, "p440<-80&&p880<-80"},
	} {
		d.Send("karaokeLevels", 1, tc.v, tc.i)
		time.Sleep(420 * time.Millisecond)
		expr := `(()=>{const f=new Float32Array(probe.frequencyBinCount);probe.getFloatFrequencyData(f);const idx=x=>Math.round(x/localAudioContext.sampleRate*probe.fftSize);
 const peak=x=>Math.max(...f.slice(idx(x)-2,idx(x)+3));const p440=peak(440),p880=peak(880);return [p440,p880,` + tc.check + `]})()`
		v := eval(expr)
		t.Logf("vocals %.0f instruments %.0f: %v", tc.v*100, tc.i*100, v)
		a, ok := v.([]any)
		if !ok || len(a) != 3 || a[2] != true {
			t.Fatalf("incorrect native audio graph: %v", v)
		}
	}
	d.Send("volume", 0)
	d.Send("pause", 1)
	wait("base.paused")
	d.Send("seek", 1, 7.)
	wait("Math.abs(base.currentTime-7)<.1")
	d.Send("play", 1)
	wait("base.currentTime>7.1&&!base.paused")
	d.Send("karaokeOff", 1)
	wait("base&&!base._karaoke&&!base.paused&&base.currentTime>7.1")
	d.Send("karaoke", 1, 1, 999, 1., 1.)
	wait("!karaokePending&&base&&!base._karaoke&&want")
	_ = mygo.App.Name() // real app loop remains active for the whole test
}
func syntheticKaraokeWAV(t *testing.T, packed bool) *os.File {
	t.Helper()
	n := 12 * 44100
	ch, header := 2, 44
	if packed {
		ch, header = 4, 68
	}
	b := make([]byte, header+n*ch*2)
	le := binary.LittleEndian
	copy(b, "RIFF")
	le.PutUint32(b[4:], uint32(len(b)-8))
	copy(b[8:], "WAVEfmt ")
	if packed {
		le.PutUint32(b[16:], 40)
		le.PutUint16(b[20:], 0xfffe)
		le.PutUint16(b[36:], 22)
		le.PutUint16(b[38:], 16)
		le.PutUint32(b[40:], 0x33)
		copy(b[44:], []byte{1, 0, 0, 0, 0, 0, 16, 0, 128, 0, 0, 170, 0, 56, 155, 113})
	} else {
		le.PutUint32(b[16:], 16)
		le.PutUint16(b[20:], 1)
	}
	le.PutUint16(b[22:], uint16(ch))
	le.PutUint32(b[24:], 44100)
	le.PutUint32(b[28:], uint32(44100*ch*2))
	le.PutUint16(b[32:], uint16(ch*2))
	le.PutUint16(b[34:], 16)
	copy(b[header-8:], "data")
	le.PutUint32(b[header-4:], uint32(n*ch*2))
	for j := 0; j < n; j++ {
		v := int16(4500 * math.Sin(2*math.Pi*440*float64(j)/44100))
		inst := int16(4500 * math.Sin(2*math.Pi*880*float64(j)/44100))
		samples := [4]int16{v + inst, v + inst, inst, inst}
		for k := 0; k < ch; k++ {
			le.PutUint16(b[header+(j*ch+k)*2:], uint16(samples[k]))
		}
	}
	p := filepath.Join(t.TempDir(), fmt.Sprintf("generated-%d.wav", ch))
	if e := os.WriteFile(p, b, 0600); e != nil {
		t.Fatal(e)
	}
	f, e := os.Open(p)
	if e != nil {
		t.Fatal(e)
	}
	return f
}
