// Package localmeta reads display metadata from expressly selected local files.
// It has no provider/network client and never modifies a music file.
package localmeta

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode"
	"unicode/utf8"
)

const maxSource = 2 << 30
const maxTag = 16 << 20
const maxText = 384
const maxCredits = 80

// MaxFeaturedArtists bounds private records and the number of inputs in the editor.
const MaxFeaturedArtists = 32

type Credit struct {
	Role string `json:"role"`
	Name string `json:"name"`
}
type Details struct {
	Title           string   `json:"title"`
	Artist          string   `json:"artist"`
	FeaturedArtists []string `json:"featuredArtists,omitempty"`
	Album           string   `json:"album"`
	AlbumArtist     string   `json:"albumArtist"`
	Year            string   `json:"year"`
	TrackNumber     string   `json:"trackNumber"`
	DiscNumber      string   `json:"discNumber"`
	Genre           string   `json:"genre"`
	Composer        string   `json:"composer"`
	Lyricist        string   `json:"lyricist"`
	Songwriter      string   `json:"songwriter"`
	Producer        string   `json:"producer"`
	Performer       string   `json:"performer"`
	Label           string   `json:"label"`
	Copyright       string   `json:"copyright"`
	Credits         []Credit `json:"credits,omitempty"`
}
type Track struct {
	Key string
	Details
	Artwork                        []byte
	ArtworkMIME                    string
	HasOverride, CustomArtwork     bool
	TagWarning                     string
	Format                         string
	DurationMS                     int64
	SampleRate, BitDepth, Channels int
}
type tagCollector struct {
	d       Details
	rawArt  []byte
	artRank int
}

func acceptableRune(r rune) bool {
	return !unicode.IsControl(r) && r != '\u2028' && r != '\u2029' && (r < '\u202a' || r > '\u202e') && (r < '\u2066' || r > '\u2069')
}
func text(s string) string {
	s = strings.TrimSpace(strings.Map(func(r rune) rune {
		if r == '\t' || r == '\n' || r == '\r' {
			return ' '
		}
		if !acceptableRune(r) {
			return -1
		}
		return r
	}, strings.ToValidUTF8(s, "�")))
	r := []rune(s)
	if len(r) > maxText {
		r = r[:maxText]
	}
	return strings.TrimSpace(string(r))
}
func detailValues(d *Details) []*string {
	return []*string{&d.Title, &d.Artist, &d.Album, &d.AlbumArtist, &d.Year, &d.TrackNumber, &d.DiscNumber, &d.Genre, &d.Composer, &d.Lyricist, &d.Songwriter, &d.Producer, &d.Performer, &d.Label, &d.Copyright}
}

// ArtistNames returns the primary name followed by the additional performers in
// credit order. A legacy single artist is always one name: punctuation is not a
// person separator (e.g. Tyler, The Creator, AC/DC or Earth, Wind & Fire).
func (d Details) ArtistNames() []string {
	names := make([]string, 0, len(d.FeaturedArtists)+1)
	if n := strings.TrimSpace(d.Artist); n != "" {
		names = append(names, n)
	}
	for _, n := range d.FeaturedArtists {
		names = appendArtist(names, n)
	}
	return names
}

func appendArtist(names []string, name string) []string {
	name = strings.TrimSpace(name)
	if name == "" {
		return names
	}
	for _, other := range names {
		if strings.EqualFold(name, other) {
			return names
		}
	}
	return append(names, name)
}

func sanitize(d Details) Details {
	for _, p := range detailValues(&d) {
		*p = text(*p)
	}
	names := d.ArtistNames()
	// Keep an intentionally blank primary field rather than promoting a guest.
	if d.Artist != "" {
		names = names[1:]
	}
	d.FeaturedArtists = names
	var c []Credit
	for _, v := range d.Credits {
		v = Credit{text(v.Role), text(v.Name)}
		if v.Role != "" && v.Name != "" {
			exists := false
			for _, old := range c {
				if old == v {
					exists = true
					break
				}
			}
			if !exists {
				c = append(c, v)
			}
			if len(c) == maxCredits {
				break
			}
		}
	}
	d.Credits = c
	return d
}
func validDetails(d Details) bool {
	for _, p := range detailValues(&d) {
		if !utf8.ValidString(*p) || utf8.RuneCountInString(*p) > maxText || strings.ContainsFunc(*p, func(r rune) bool { return !acceptableRune(r) }) {
			return false
		}
	}
	if len(d.FeaturedArtists) > MaxFeaturedArtists {
		return false
	}
	for _, name := range d.FeaturedArtists {
		if !utf8.ValidString(name) || utf8.RuneCountInString(name) > maxText || strings.ContainsFunc(name, func(r rune) bool { return !acceptableRune(r) }) {
			return false
		}
	}
	if len(d.Credits) > maxCredits {
		return false
	}
	for _, c := range d.Credits {
		if text(c.Role) != c.Role || text(c.Name) != c.Name || c.Role == "" || c.Name == "" {
			return false
		}
	}
	return true
}
func fill(p *string, s string) {
	if *p == "" {
		*p = text(s)
	}
}
func addTag(p *string, s string) {
	s = text(s)
	if s == "" {
		return
	}
	if *p == "" {
		*p = s
		return
	}
	for _, old := range strings.Split(*p, " / ") {
		if old == s {
			return
		}
	}
	*p = text(*p + " / " + s)
}
func mergeMissing(d *Details, other Details) {
	if d.Artist == "" && len(d.FeaturedArtists) == 0 {
		d.FeaturedArtists = other.FeaturedArtists
	}
	a, b := detailValues(d), detailValues(&other)
	for i := range a {
		fill(a[i], *b[i])
	}
	for _, v := range other.Credits {
		if len(d.Credits) < maxCredits {
			d.Credits = append(d.Credits, v)
		}
	}
}
func (c *tagCollector) credit(role, name string) {
	role, name = text(role), text(name)
	if role == "" || name == "" {
		return
	}
	r := strings.ToLower(role)
	switch r {
	case "composer", "composed by":
		fill(&c.d.Composer, name)
	case "lyricist", "lyrics by", "words by":
		fill(&c.d.Lyricist, name)
	case "songwriter", "written by", "writer":
		fill(&c.d.Songwriter, name)
	case "producer", "produced by", "production":
		fill(&c.d.Producer, name)
	case "performer", "performed by":
		fill(&c.d.Performer, name)
	}
	if len(c.d.Credits) < maxCredits {
		c.d.Credits = append(c.d.Credits, Credit{role, name})
	}
}
func cleanTagKey(s string) string {
	return strings.ToUpper(strings.NewReplacer("_", " ", "-", " ").Replace(strings.TrimSpace(s)))
}
func (c *tagCollector) featured(name string) {
	if len(c.d.FeaturedArtists) < MaxFeaturedArtists && !strings.EqualFold(name, c.d.Artist) {
		c.d.FeaturedArtists = appendArtist(c.d.FeaturedArtists, name)
	}
}
func (c *tagCollector) put(key, value string) {
	v := text(value)
	if v == "" {
		return
	}
	switch cleanTagKey(key) {
	case "TITLE", "TIT2", "TT2", "INAM":
		fill(&c.d.Title, v)
	case "ARTIST", "TPE1", "TP1", "IART":
		// One occurrence is one credited name; repeated Vorbis comments
		// and NUL-separated ID3 values preserve their actual boundaries.
		if c.d.Artist == "" {
			c.d.Artist = v
		} else {
			c.featured(v)
		}
	case "FEATUREDARTIST", "FEATURED ARTIST", "FEATURED ARTISTS", "FEATURING":
		c.featured(v)
	case "ALBUM", "TALB", "TAL", "IPRD":
		fill(&c.d.Album, v)
	case "ALBUMARTIST", "ALBUM ARTIST", "TPE2", "TP2":
		addTag(&c.d.AlbumArtist, v)
	case "YEAR", "DATE", "TDRC", "TYER", "TYE", "ICRD", "ORIGINALDATE", "ORIGINAL YEAR":
		fill(&c.d.Year, v)
	case "TRACK", "TRACKNUMBER", "TRACK NUMBER", "TRCK", "TRK", "ITRK", "IPRT":
		fill(&c.d.TrackNumber, v)
	case "DISC", "DISCNUMBER", "DISC NUMBER", "TPOS", "TPA":
		fill(&c.d.DiscNumber, v)
	case "GENRE", "TCON", "TCO", "IGNR":
		fill(&c.d.Genre, v)
	case "COMPOSER", "TCOM", "TCM", "IMUS":
		addTag(&c.d.Composer, v)
	case "LYRICIST", "TEXT", "TXT":
		addTag(&c.d.Lyricist, v)
	case "WRITER", "SONGWRITER", "SONGWRITERS", "WRITTEN BY":
		addTag(&c.d.Songwriter, v)
	case "PRODUCER", "PRODUCED BY", "PRODUCTION":
		addTag(&c.d.Producer, v)
	case "PERFORMER", "PERFORMED BY":
		addTag(&c.d.Performer, v)
	case "LABEL", "RECORD LABEL", "PUBLISHER", "ORGANIZATION", "TPUB", "TPB":
		fill(&c.d.Label, v)
	case "COPYRIGHT", "TCOP", "TCR", "ICOP":
		fill(&c.d.Copyright, v)
	case "CONDUCTOR", "TPE3", "TP3":
		c.credit("Conductor", v)
	case "REMIXER", "TPE4", "TP4":
		c.credit("Remixer", v)
	case "ARRANGER", "ARRANGED BY":
		c.credit("Arranger", v)
	case "ENGINEER", "IENG", "MIXER", "MIX ENGINEER", "MASTERING ENGINEER", "MASTERING", "VOCALS", "GUITAR", "BASS", "DRUMS", "PIANO", "EXECUTIVE PRODUCER":
		c.credit(key, v)
	}
}
func (c *tagCollector) picture(b []byte, kind int) {
	rank := 1
	if kind == 3 {
		rank = 2
	}
	if rank <= c.artRank || !validArtworkConfig(b) {
		return
	}
	c.rawArt = append([]byte(nil), b...)
	c.artRank = rank
}
func isAudioExt(ext string) bool { return ext == ".mp3" || ext == ".flac" || ext == ".wav" }
func validLocalPath(p string) bool {
	return filepath.IsAbs(p) && !strings.HasPrefix(p, `\\`) && !strings.HasPrefix(p, "//") && !strings.Contains(p, "://")
}

// Accept only an explicitly selected, ordinary, fully local file. Reject links,
// online-only placeholders, network volumes and substitution during opening.
func openLocal(p string, limit int64) (*os.File, os.FileInfo, error) {
	if !validLocalPath(p) || !localDisk(p) {
		return nil, nil, errors.New("select an ordinary local file")
	}
	st, e := os.Lstat(p)
	if e != nil {
		return nil, nil, e
	}
	if !st.Mode().IsRegular() || st.Size() <= 0 || st.Size() > limit {
		return nil, nil, errors.New("invalid or oversized local file")
	}
	f, e := os.Open(p)
	if e != nil {
		return nil, nil, e
	}
	now, e := f.Stat()
	if e != nil || !now.Mode().IsRegular() || !os.SameFile(st, now) {
		f.Close()
		return nil, nil, errors.New("selected file changed during open")
	}
	return f, now, nil
}
func trackKey(p string, f *os.File, info os.FileInfo) (string, error) {
	resolved, e := filepath.EvalSymlinks(p)
	if e != nil {
		return "", e
	}
	resolved = filepath.Clean(resolved)
	if runtime.GOOS == "windows" {
		resolved = strings.ToLower(resolved)
	}
	h := sha256.New()
	io.WriteString(h, "Vynero/local-track/v1\x00"+resolved+"\x00")
	var v [16]byte
	binary.LittleEndian.PutUint64(v[:], uint64(info.Size()))
	binary.LittleEndian.PutUint64(v[8:], uint64(info.ModTime().UnixNano()))
	h.Write(v[:])
	// Fingerprint small bounded ends, rather than reading or hashing a whole
	// song. A different file replacing the selected path gets a fresh identity.
	n := min(int64(64<<10), info.Size())
	b := make([]byte, n)
	if _, e = f.ReadAt(b, 0); e != nil {
		return "", e
	}
	h.Write(b)
	if info.Size() > n {
		if _, e = f.ReadAt(b, info.Size()-n); e != nil {
			return "", e
		}
		h.Write(b)
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

// Read returns ordinary embedded tags and a normalized cover image. A missing
// or broken tag falls back to the selected filename, not a catalog lookup.
// Call on a background goroutine when reading multiple user-selected files.
func Read(path string) (Track, error) {
	ext := strings.ToLower(filepath.Ext(path))
	if !isAudioExt(ext) {
		return Track{}, errors.New("choose WAV, MP3 or FLAC audio")
	}
	f, st, e := openLocal(path, maxSource)
	if e != nil {
		return Track{}, e
	}
	defer f.Close()
	key, e := trackKey(path, f, st)
	if e != nil {
		return Track{}, e
	}
	t := Track{Key: key, Format: strings.ToUpper(ext[1:])}
	c := tagCollector{}
	switch ext {
	case ".mp3":
		e = readMP3(f, st.Size(), &c, &t)
	case ".flac":
		e = readFLAC(f, st.Size(), &c, &t)
	case ".wav":
		e = readWAV(f, st.Size(), &c, &t)
	}
	if e != nil {
		t.TagWarning = "Some embedded metadata could not be read."
	}
	t.Details = sanitize(c.d)
	if t.Title == "" {
		t.Title = text(strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)))
	}
	if t.Title == "" {
		t.Title = "Untitled"
	}
	if len(c.rawArt) > 0 {
		t.Artwork, t.ArtworkMIME, e = normalizeArtwork(c.rawArt)
		if e != nil {
			t.Artwork = nil
			t.ArtworkMIME = ""
			t.TagWarning = "Embedded artwork could not be decoded."
		}
	}
	return t, nil
}
