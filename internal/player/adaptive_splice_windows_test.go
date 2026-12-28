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
)

// TestLocalAdaptiveSpliceAudioContinuity records actual render-quantum
// energies of exclusively generated tones on native WebView2. Both the
// outgoing-original→rendered-clip and clip→incoming-original seams are
// measured on the production graph. The test routes the graph to a muted
// sink before turning up the synthetic sources; the listener hears none.
func TestLocalAdaptiveSpliceAudioContinuity(t *testing.T) {
	if os.Getenv("VYNERO_KARAOKE_NATIVE") != "1" {
		t.Skip("requires explicit native WebView2 QA")
	}
	const start, resume, duration = 2.7, 3.8, 2.4
	d, e := NewLocalDeck(nil)
	if e != nil {
		t.Fatal(e)
	}
	defer d.Close()
	for i, kind := range []string{"out", "in", "blend"} {
		var sec float64 = 10
		if kind == "blend" {
			sec = duration
		}
		path := spliceFixtureWAV(t, kind, sec, start, resume, duration)
		f, e := os.Open(path)
		if e != nil {
			t.Fatal(e)
		}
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
		v, e := d.win.Page().EvalContext(ctx, js)
		if e != nil {
			t.Fatalf("%s: %v", js, e)
		}
		return v
	}
	wait := func(js string) {
		t.Helper()
		deadline := time.Now().Add(14 * time.Second)
		for time.Now().Before(deadline) {
			if eval(js) == true {
				return
			}
			time.Sleep(15 * time.Millisecond)
		}
		t.Fatalf("condition did not reach: %s", js)
	}
	d.Send("volume", 0)
	d.Send("load", 1, 1, 0, true)
	wait("!!(base && base.currentTime>.05 && !base.paused)")
	d.Send("prepare", 1, 1, 2, 3, start, resume, duration)
	wait("!!(plan && plan.ready)")
	eval(`(()=>{window.p=plan;window.trace=[];const ctx=localAudioContext;
 // ScriptProcessor receives actual output audio blocks and playback
 // timestamps. It is intentionally confined to this opt-in QA harness.
 const probe=ctx.createScriptProcessor(256,2,2);
 blendMaster.disconnect(ctx.destination);blendMaster.connect(probe);probe.connect(ctx.destination);
 probe.onaudioprocess=e=>{
   const l=e.inputBuffer.getChannelData(0),r=e.inputBuffer.getChannelData(1);
   let ss=0;for(let i=0;i<l.length;i++)ss+=l[i]*l[i]+r[i]*r[i];
   trace.push([e.playbackTime,Math.sqrt(ss/(2*l.length))]);
   // output buffer is zero-initialized, never forward tone audio.
 };
 window.probe=probe;return true})()`)
	d.Send("volume", 1)
	wait("!!(mixing && p.source && clipPosition(p)>.08)")
	wait("!!(id===2 && !mixing && !plan && base && !base.paused && base.currentTime>3.9)")
	time.Sleep(250 * time.Millisecond)
	result := eval(`(()=>{
 // Probe times are the real audio playback blocks. ScriptProcessor may
 // buffer one block internally; tolerate that small phase offset, but
 // require continuous nonzero power for both complete seam windows.
 const metric=t=>{
   const near=trace.filter(x=>Math.abs(x[0]-t)<.15);
   const zero=near.filter(x=>x[1]<.015).length;
   let longest=0,run=0,min=1;
   for(const x of near){min=Math.min(min,x[1]);if(x[1]<.015){run++;longest=Math.max(longest,run)}else run=0}
   const quantum=256/localAudioContext.sampleRate;
   return [near.length,zero,longest*quantum*1000,min];
 };
 return [metric(p.when),metric(p.endAt),p.endArmed,p.spliceError,base.currentTime]
 })()`)
	values, ok := result.([]any)
	if !ok || len(values) != 5 {
		t.Fatalf("invalid measurement %v", result)
	}
	for i := 0; i < 2; i++ {
		row, ok := values[i].([]any)
		if !ok || len(row) != 4 {
			t.Fatalf("invalid boundary measurement %v", values[i])
		}
		t.Logf("seam %d: quantum count=%v quiet count=%v longest quiet ms=%v minimum RMS=%v", i+1, row[0], row[1], row[2], row[3])
		blocks, bOK := row[0].(float64)
		longest, lOK := row[2].(float64)
		if !bOK || !lOK || blocks < 12 || longest > 8 {
			t.Fatalf("audible dropout at seam %d: %v", i+1, row)
		}
	}
	drift, dOK := values[3].(float64)
	t.Logf("incoming decoder was running and aligned: %v, splice error %v sec, position %v sec", values[2], values[3], values[4])
	if values[2] != true || !dOK || math.Abs(drift) > .09 {
		t.Fatalf("incoming decoder not aligned: %v", values)
	}
	d.Send("volume", 0)
	// Exercise pause/resume independently of the natural seam measurement.
	d.Send("load", 2, 1, 0, true)
	wait("!!(base && base.currentTime>.08 && !base.paused)")
	d.Send("prepare", 2, 1, 2, 3, start, resume, duration)
	wait("!!(plan && plan.ready)")
	d.Send("seek", 2, start+.4, true)
	wait("!!(mixing && clipPosition(plan)>.45)")
	d.Send("pause", 2)
	wait("!!(mixing && !plan.source && !want)")
	frozen := eval("clipPosition(plan)").(float64)
	time.Sleep(160 * time.Millisecond)
	if math.Abs(eval("clipPosition(plan)").(float64)-frozen) > .015 {
		t.Fatal("paused clip clock advanced")
	}
	d.Send("play", 2)
	wait(fmt.Sprintf("!!(mixing && plan.source && clipPosition(plan)>%f)", frozen+.07))
	d.Send("seek", 2, 1.3, false)
	wait("!!(!mixing&&!plan&&!base.paused&&base.currentTime>=1.3&&base.currentTime<2)")
}

// Dry quadrature oscillators prevent normal zero crossings from being
// misclassified as dropouts. The fixture clip starts at the exact outgoing
// sample position and ends at the exact incoming resume sample position.
func spliceFixtureWAV(t *testing.T, kind string, sec, start, resume, duration float64) string {
	t.Helper()
	const rate = 44100
	n := int(math.Round(sec * rate))
	b := make([]byte, 44+4*n)
	le := binary.LittleEndian
	copy(b, "RIFF")
	le.PutUint32(b[4:], uint32(len(b)-8))
	copy(b[8:], "WAVEfmt ")
	le.PutUint32(b[16:], 16)
	le.PutUint16(b[20:], 1)
	le.PutUint16(b[22:], 2)
	le.PutUint32(b[24:], rate)
	le.PutUint32(b[28:], rate*4)
	le.PutUint16(b[32:], 4)
	le.PutUint16(b[34:], 16)
	copy(b[36:], "data")
	le.PutUint32(b[40:], uint32(n*4))
	osc := func(f, x float64, c int) float64 { return .22 * math.Sin(2*math.Pi*f*x+float64(c)*math.Pi/2) }
	for j := 0; j < n; j++ {
		x := float64(j) / rate
		for c := 0; c < 2; c++ {
			var v float64
			switch kind {
			case "out":
				v = osc(310, x, c)
			case "in":
				v = osc(620, x, c)
			case "blend":
				w := math.Max(0, math.Min(1, (x-.3)/(duration-.6)))
				w = w * w * (3 - 2*w)
				v = (1-w)*osc(310, start+x, c) + w*osc(620, resume-duration+x, c)
			}
			le.PutUint16(b[44+j*4+c*2:], uint16(int16(v*32767)))
		}
	}
	p := filepath.Join(t.TempDir(), kind+".wav")
	if e := os.WriteFile(p, b, 0600); e != nil {
		t.Fatal(e)
	}
	return p
}
