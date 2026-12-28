package player

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"vinyl/internal/spotify"
)

func TestLocalHandoffRendererBarrier(t *testing.T) {
	p := New(func(func()) {})
	p.Cue([]spotify.Track{{ID: "synthetic", Name: "Fixture"}})
	p.pending = 23 * time.Second
	p.playing, p.loading = true, true
	w := &Web{addr: "127.0.0.1:9922", cmds: make(chan string, 8)}
	p.Web = w
	defer func() {
		if p.idle != nil {
			p.idle.Stop()
		}
	}()
	tick := p.PauseForLocalFiles()
	token := w.localPauseTicket
	emit := func(msg string) {
		req := httptest.NewRequest("POST", "http://"+w.addr+"/event", strings.NewReader(fmt.Sprintf(`{"type":"local-pause-ready","msg":%q}`, msg)))
		w.ServeHTTP(httptest.NewRecorder(), req)
	}
	if token == "" || p.Playing() || p.Loading() || p.Position() != 23*time.Second {
		t.Fatal("unresolved provider load not parked")
	}
	if got := <-w.cmds; got != fmt.Sprintf("vinyl.yieldToLocal(%q)", token) {
		t.Fatalf("unexpected renderer command %s", got)
	}
	emit("stale-token")
	if ok, _ := tick(); ok {
		t.Fatal("accepted out-of-date renderer acknowledgement")
	}
	emit(token)
	if ok, sup := tick(); !ok || sup {
		t.Fatal("real acknowledgement missed")
	}
	p.playing = true
	if ok, sup := tick(); ok || !sup {
		t.Fatal("stale handoff overrode resumed provider")
	}
}
