package player

import (
	"strings"
	"testing"
	"vinyl/internal/spotify"
)

// Ending settings follow the actual target and are invalidated immediately on
// repeated/same-album handoffs, including queue wrap and a remote takeover.
func TestAutoMixPlansAndBypass(t *testing.T) {
	a := spotify.Track{ID: "a", Album: spotify.Album{ID: "one"}}
	b := spotify.Track{ID: "b", Album: spotify.Album{ID: "two"}}
	p := &Player{autoMix: MixEcho, track: &a, queue: []spotify.Track{a, b}, order: []int{0, 1}, at: 0}
	w := &Web{cmds: make(chan string, 16)}
	p.out = &webOut{gen: 21, w: w}
	p.syncAutoMix()
	p.syncAutoMix()
	if got := strings.Join(sent(w), " "); got != "vinyl.mix(21,\"echo\",3)" {
		t.Fatalf("active ending %q", got)
	}
	p.SetAutoMixLead(10)
	if got := strings.Join(sent(w), " "); got != "vinyl.mix(21,\"echo\",10)" {
		t.Fatalf("new lead %q", got)
	}
	p.queue[1].Album = a.Album
	p.syncAutoMix()
	if got := strings.Join(sent(w), " "); got != "vinyl.mix(21,\"\",10)" {
		t.Fatalf("album not bypassed: %q", got)
	}
	p.repeat = RepeatOne
	p.queue[1] = b
	if p.mixPlan() != MixOff {
		t.Fatal("repeat-one altered")
	}
	p.at = 1
	p.track = &b
	p.queue[0].Album = b.Album
	p.repeat = RepeatAll
	if p.mixPlan() != MixOff {
		t.Fatal("queue wrap changed album ending")
	}
	p.repeat = RepeatOff
	if got := p.mixPlan(); got != MixEcho {
		t.Fatalf("last ending %s", got)
	}
	p.out = &remoteOutput{}
	if p.mixPlan() != MixOff || p.AutoMixRoute() != "remote" {
		t.Fatal("remote renderer targeted")
	}
	p.SetAutoMix("unknown")
	if p.autoMix != MixOff {
		t.Fatal("unsafe invalid setting")
	}
}
