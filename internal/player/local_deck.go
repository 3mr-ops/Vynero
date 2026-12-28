package player

import (
	"bytes"
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
)

//go:embed web/local_deck.html
var localDeckPage []byte

//go:embed web/automix.js
var localEndingJS []byte

// LocalDeck never resolves provider music; its entire input is registered
// regular file handles explicitly selected by the listener, or a bounded
// model-rendered clip. It has no provider cookies, keys, or network client.
type LocalDeckEvent struct {
	Kind     string  `json:"kind"`
	Gen      int     `json:"gen"`
	ID       int     `json:"id"`
	Next     int     `json:"next"`
	Position float64 `json:"position"`
	Duration float64 `json:"duration"`
	Playing  bool    `json:"playing"`
}
type deckAsset struct {
	file *os.File
	clip []byte
	typ  string
	size int64
}
type LocalDeck struct {
	mu              sync.Mutex
	assets          map[int]deckAsset
	key, addr       string
	server          *http.Server
	win             *mygo.Window
	cmds            chan string
	ready, done     chan struct{}
	once, closeOnce sync.Once
	event           func(LocalDeckEvent)
}

// NewLocalDeck must run on the UI thread, like NewWeb.
func NewLocalDeck(event func(LocalDeckEvent)) (*LocalDeck, error) {
	d, err := listenLocalDeck(event)
	if err != nil {
		return nil, err
	}
	d.win = mygo.NewWindow(mygo.WindowOptions{Title: "Vynero Local Files", Width: 320, Height: 240, Hidden: true, SkipTaskbar: true, URL: "http://" + d.addr + "/" + d.key + "/"})
	keepAwake(d.win)
	go d.run()
	return d, nil
}
func listenLocalDeck(event func(LocalDeckEvent)) (*LocalDeck, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	var secret [32]byte
	if _, err = rand.Read(secret[:]); err != nil {
		ln.Close()
		return nil, err
	}
	d := &LocalDeck{assets: map[int]deckAsset{}, key: hex.EncodeToString(secret[:]), addr: ln.Addr().String(), cmds: make(chan string, 256), ready: make(chan struct{}), done: make(chan struct{}), event: event}
	d.server = &http.Server{Handler: d, ReadHeaderTimeout: 5 * time.Second}
	go d.server.Serve(ln)
	return d, nil
}
func (d *LocalDeck) run() {
	select {
	case <-d.done:
		return
	case <-d.ready:
	}
	for {
		select {
		case <-d.done:
			return
		case cmd := <-d.cmds:
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			_, err := d.win.Page().EvalContext(ctx, cmd)
			cancel()
			if err != nil && d.event != nil {
				d.event(LocalDeckEvent{Kind: "renderer-error"})
			}
		}
	}
}

// RegisterFile takes ownership of an authorized already-open file. No
// subsequent disk search or path parsing is done inside the HTTP handler.
func (d *LocalDeck) RegisterFile(id int, f *os.File) error {
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() || st.Size() <= 0 {
		return fmt.Errorf("not a regular audio file")
	}
	ext := strings.ToLower(filepath.Ext(f.Name()))
	typ := map[string]string{".wav": "audio/wav", ".mp3": "audio/mpeg", ".flac": "audio/flac"}[ext]
	if typ == "" {
		return fmt.Errorf("unsupported local format")
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if _, exists := d.assets[id]; exists {
		return fmt.Errorf("asset already registered")
	}
	d.assets[id] = deckAsset{file: f, size: st.Size(), typ: typ}
	return nil
}
func (d *LocalDeck) RegisterClip(id int, b []byte) error {
	if len(b) < 44 || len(b) > 8*1024*1024 || string(b[:4]) != "RIFF" || string(b[8:12]) != "WAVE" {
		return fmt.Errorf("invalid local transition")
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if _, exists := d.assets[id]; exists {
		return fmt.Errorf("asset already registered")
	}
	d.assets[id] = deckAsset{clip: append([]byte(nil), b...), size: int64(len(b)), typ: "audio/wav"}
	return nil
}
func (d *LocalDeck) Remove(id int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if a, ok := d.assets[id]; ok {
		delete(d.assets, id)
		if a.file != nil {
			a.file.Close()
		}
	}
}
func (d *LocalDeck) Send(action string, args ...any) {
	switch action {
	case "load", "play", "pause", "seek", "volume", "prepare", "clearPlan", "stop", "ending", "meta", "karaoke", "karaokeLevels", "karaokeOff":
	default:
		return
	}
	b, err := json.Marshal(args)
	if err != nil {
		return
	}
	js := "localDeck." + action + "(..." + string(b) + ")"
	select {
	case <-d.done:
		return
	case d.cmds <- js:
	default:
		if d.event != nil {
			d.event(LocalDeckEvent{Kind: "renderer-error"})
		}
	}
}
func (d *LocalDeck) Close() {
	d.closeOnce.Do(func() {
		close(d.done)
		d.server.Close()
		if d.win != nil {
			d.win.Close()
		}
		d.mu.Lock()
		for _, a := range d.assets {
			if a.file != nil {
				a.file.Close()
			}
		}
		d.assets = nil
		d.mu.Unlock()
	})
}
func (d *LocalDeck) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self' 'unsafe-inline'; media-src 'self'; connect-src 'self'")
	if r.Host != d.addr || !strings.HasPrefix(r.URL.Path, "/"+d.key+"/") {
		http.NotFound(w, r)
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/"+d.key+"/")
	switch {
	case path == "" && r.Method == "GET":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(localDeckPage)
	case path == "automix.js" && r.Method == "GET":
		w.Header().Set("Content-Type", "text/javascript")
		w.Write(localEndingJS)
	case path == "event" && r.Method == "POST":
		if r.Header.Get("Origin") != "http://"+d.addr {
			http.Error(w, "forbidden", 403)
			return
		}
		var e LocalDeckEvent
		if json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&e) != nil {
			http.Error(w, "bad event", 400)
			return
		}
		if e.Kind == "ready" {
			d.once.Do(func() { close(d.ready) })
		} else if d.event != nil {
			d.event(e)
		}
		w.WriteHeader(204)
	case strings.HasPrefix(path, "audio/") && (r.Method == "GET" || r.Method == "HEAD"):
		id, err := strconv.Atoi(strings.TrimPrefix(path, "audio/"))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		d.mu.Lock()
		a, ok := d.assets[id]
		d.mu.Unlock()
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", a.typ)
		var reader io.ReadSeeker
		if a.file != nil {
			reader = io.NewSectionReader(a.file, 0, a.size)
		} else {
			reader = bytes.NewReader(a.clip)
		}
		ext, _ := mime.ExtensionsByType(a.typ)
		name := "local"
		if len(ext) > 0 {
			name += ext[0]
		}
		http.ServeContent(w, r, name, time.Time{}, reader)
	default:
		http.NotFound(w, r)
	}
}
