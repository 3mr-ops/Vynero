package localmeta

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
)

const storeFolder = "local-track-overrides-v1"
const maxRecord = 8 << 20

type Store struct {
	profile string
	mu      sync.Mutex
}
type ArtworkEdit struct {
	Path        string
	Reset, Hide bool
	Framed      *FramedArtwork
}
type override struct {
	Details Details `json:"details"`
	// Empty mode inherits embedded artwork. Custom image bytes and details are
	// one atomic record, so interrupted saves never expose half-applied edits.
	ArtMode   string        `json:"artMode,omitempty"`
	Art       []byte        `json:"art,omitempty"`
	MIME      string        `json:"mime,omitempty"`
	ArtSHA    string        `json:"artSHA,omitempty"`
	SourceSHA string        `json:"frameSource,omitempty"`
	Frame     *PictureFrame `json:"frame,omitempty"`
}

func NewStore(profileDir string) *Store { return &Store{profile: profileDir} }
func validKey(key string) bool {
	if len(key) != 64 || key != strings.ToLower(key) {
		return false
	}
	_, e := hex.DecodeString(key)
	return e == nil
}
func (s *Store) root(write bool) (*os.Root, error) {
	if s == nil || !validLocalPath(s.profile) {
		return nil, errors.New("local metadata profile directory unavailable")
	}
	st, e := os.Lstat(s.profile)
	if e != nil {
		return nil, e
	}
	if !st.IsDir() || !localDisk(s.profile) {
		return nil, errors.New("invalid local metadata profile")
	}
	parent, e := os.OpenRoot(s.profile)
	if e != nil {
		return nil, e
	}
	defer parent.Close()
	if write {
		if e = parent.Mkdir(storeFolder, 0700); e != nil && !errors.Is(e, os.ErrExist) {
			return nil, e
		}
	}
	st, e = parent.Lstat(storeFolder)
	if e != nil {
		return nil, e
	}
	if !st.IsDir() {
		return nil, errors.New("invalid local metadata store")
	}
	return parent.OpenRoot(storeFolder)
}
func readRecord(root *os.Root, key string) (override, bool, error) {
	var o override
	if !validKey(key) {
		return o, false, errors.New("invalid local track identity")
	}
	name := key + ".json"
	st, e := root.Lstat(name)
	if errors.Is(e, os.ErrNotExist) {
		return o, false, nil
	}
	if e != nil {
		return o, false, e
	}
	if !st.Mode().IsRegular() || st.Size() > maxRecord {
		return o, false, errors.New("invalid local metadata override")
	}
	f, e := root.Open(name)
	if e != nil {
		return o, false, e
	}
	defer f.Close()
	now, e := f.Stat()
	if e != nil || !os.SameFile(st, now) {
		return o, false, errors.New("local metadata record changed during open")
	}
	raw, e := io.ReadAll(io.LimitReader(f, maxRecord+1))
	if e != nil || len(raw) > maxRecord {
		return o, false, errors.New("invalid local metadata override")
	}
	if e = json.Unmarshal(raw, &o); e != nil || !validDetails(o.Details) {
		return override{}, false, errors.New("invalid local metadata override")
	}
	if o.SourceSHA != "" || o.Frame != nil {
		if o.ArtMode != "custom" || !validKey(o.SourceSHA) || o.Frame == nil || !o.Frame.valid() {
			return override{}, false, errors.New("invalid local artwork frame")
		}
	}
	switch o.ArtMode {
	case "custom":
		if !validStoredArtwork(o.Art, o.MIME) || len(o.Art) == 0 || o.ArtSHA != fmt.Sprintf("%x", sha256.Sum256(o.Art)) {
			return override{}, false, errors.New("local artwork override is damaged")
		}
	case "", "hide":
		if len(o.Art) != 0 || o.MIME != "" || o.ArtSHA != "" {
			return override{}, false, errors.New("invalid local artwork override")
		}
	default:
		return override{}, false, errors.New("unknown local artwork override")
	}
	return o, true, nil
}
func apply(t Track, o override) Track {
	oldTitle := t.Title
	t.Details = o.Details
	if t.Title == "" {
		t.Title = oldTitle
	}
	t.HasOverride = true
	if o.ArtMode == "custom" {
		t.Artwork = append([]byte(nil), o.Art...)
		t.ArtworkMIME = o.MIME
		t.CustomArtwork = true
	}
	if o.ArtMode == "hide" {
		t.Artwork = nil
		t.ArtworkMIME = ""
		t.CustomArtwork = true
	}
	return t
}
func writeRecord(root *os.Root, key string, o override) error {
	if !validKey(key) {
		return errors.New("invalid local track identity")
	}
	b, e := json.Marshal(o)
	if e != nil || len(b) > maxRecord {
		return errors.New("local metadata override too large")
	}
	return writePrivateBlob(root, key+".json", b)
}
func writePrivateBlob(root *os.Root, dest string, b []byte) error {
	// Only our random temporary file and exact hash-prefixed record in this app
	// directory are referenced. A failed write never replaces the previous file.
	var randBytes [12]byte
	if _, e := rand.Read(randBytes[:]); e != nil {
		return e
	}
	tmp := ".pending-" + hex.EncodeToString(randBytes[:])
	f, e := root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return e
	}
	defer root.Remove(tmp)
	defer f.Close()
	if _, e = f.Write(b); e != nil {
		return e
	}
	if e = f.Sync(); e != nil {
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	return root.Rename(tmp, dest)
}

// Read combines original embedded metadata with an app-private display override.
// If a record is unreadable, return the original track and the error (the UI
// can continue normal playback and warn that custom metadata is unavailable).
func (s *Store) Read(path string) (Track, error) {
	t, e := Read(path)
	if e != nil {
		return t, e
	}
	if s == nil {
		return t, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	root, e := s.root(false)
	if errors.Is(e, os.ErrNotExist) {
		return t, nil
	}
	if e != nil {
		return t, e
	}
	defer root.Close()
	o, ok, e := readRecord(root, t.Key)
	if e != nil {
		return t, e
	}
	if ok {
		return apply(t, o), nil
	}
	return t, nil
}

// Save stores display changes in the app profile only, not in the audio file.
// expectedKey comes from the earlier explicit selection. If that path now
// refers to a different file, do not apply old metadata to the replacement.
func (s *Store) Save(path, expectedKey string, d Details, art ArtworkEdit) (Track, error) {
	t, e := Read(path)
	if e != nil {
		return t, e
	}
	if !validKey(expectedKey) || t.Key != expectedKey {
		return t, errors.New("selected track changed; reopen its details first")
	}
	if !validDetails(d) {
		return t, errors.New("title, details or credits contain unsupported or oversized text")
	}
	d = sanitize(d)
	if d.Title == "" {
		d.Title = t.Title
	}
	options := 0
	if art.Path != "" {
		options++
	}
	if art.Framed != nil {
		options++
	}
	if art.Reset {
		options++
	}
	if art.Hide {
		options++
	}
	if options > 1 {
		return t, errors.New("choose only one artwork operation")
	}
	var imageBytes []byte
	var mime string
	if art.Path != "" {
		imageBytes, mime, e = selectedArtwork(art.Path)
		if e != nil {
			return t, e
		}
	}
	if art.Framed != nil {
		imageBytes, mime, e = renderFramedArtwork(art.Framed)
		if e != nil {
			return t, e
		}
	}
	if s == nil {
		return t, errors.New("local metadata store unavailable")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	root, e := s.root(true)
	if e != nil {
		return t, e
	}
	defer root.Close()
	o, ok, e := readRecord(root, t.Key)
	if e != nil {
		return t, e
	}
	if !ok {
		o = override{}
	}
	previousSource := o.SourceSHA
	if options != 0 {
		o.Frame = nil
		o.SourceSHA = ""
	}
	o.Details = d
	if art.Reset || art.Hide {
		mode := ""
		if art.Hide {
			mode = "hide"
		}
		o.ArtMode = mode
		o.Art = nil
		o.MIME = ""
		o.ArtSHA = ""
	}
	if art.Framed != nil {
		o.SourceSHA, e = stageFrameSource(root, t.Key, art.Framed.Source)
		if e != nil {
			return t, e
		}
		pose := art.Framed.Frame
		o.Frame = &pose
	}
	if art.Path != "" || art.Framed != nil {
		o.ArtMode = "custom"
		o.Art = imageBytes
		o.MIME = mime
		o.ArtSHA = fmt.Sprintf("%x", sha256.Sum256(imageBytes))
	}
	if e = writeRecord(root, t.Key, o); e != nil {
		if o.SourceSHA != previousSource {
			discardFrameSource(root, t.Key, o.SourceSHA)
		}
		return t, e
	}
	if previousSource != o.SourceSHA {
		discardFrameSource(root, t.Key, previousSource)
	}
	return apply(t, o), nil
}

// Reset only removes the override for this explicitly selected file.
func (s *Store) Reset(path, expectedKey string) (Track, error) {
	t, e := Read(path)
	if e != nil {
		return t, e
	}
	if !validKey(expectedKey) || t.Key != expectedKey {
		return t, errors.New("selected track changed; reopen its details first")
	}
	if s == nil {
		return t, errors.New("local metadata store unavailable")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	root, e := s.root(false)
	if errors.Is(e, os.ErrNotExist) {
		return t, nil
	}
	if e != nil {
		return t, e
	}
	defer root.Close()
	name := t.Key + ".json"
	st, e := root.Lstat(name)
	if errors.Is(e, os.ErrNotExist) {
		return t, nil
	}
	if e != nil {
		return t, e
	}
	if !st.Mode().IsRegular() {
		return t, errors.New("invalid local metadata record")
	}
	old, _, _ := readRecord(root, t.Key) // Reset still repairs a corrupt legacy record.
	if e = root.Remove(name); e != nil && !errors.Is(e, os.ErrNotExist) {
		return t, e
	}
	discardFrameSource(root, t.Key, old.SourceSHA)
	return t, nil
}
