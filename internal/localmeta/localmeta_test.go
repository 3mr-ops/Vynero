package localmeta

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"
)

func pngFixture(t *testing.T, alpha uint8) []byte {
	t.Helper()
	x := image.NewNRGBA(image.Rect(0, 0, 12, 8))
	for j := 0; j < 8; j++ {
		for i := 0; i < 12; i++ {
			x.SetNRGBA(i, j, color.NRGBA{250, 20, 110, alpha})
		}
	}
	var b bytes.Buffer
	if e := png.Encode(&b, x); e != nil {
		t.Fatal(e)
	}
	return b.Bytes()
}
func sync4(n int) []byte {
	return []byte{byte(n>>21) & 127, byte(n>>14) & 127, byte(n>>7) & 127, byte(n) & 127}
}
func frame(id string, data []byte, ver byte) []byte {
	b := append([]byte(id), 0, 0, 0, 0, 0, 0)
	if ver == 4 {
		copy(b[4:8], sync4(len(data)))
	} else {
		binary.BigEndian.PutUint32(b[4:8], uint32(len(data)))
	}
	return append(b, data...)
}
func utf16tag(s string) []byte {
	b := []byte{1, 255, 254}
	for _, u := range utf16.Encode([]rune(s)) {
		b = append(b, byte(u), byte(u>>8))
	}
	return b
}
func id3tag(t *testing.T, version byte, art []byte) []byte {
	t.Helper()
	var b []byte
	for _, f := range []struct {
		id   string
		body []byte
	}{
		{"TIT2", utf16tag("أغنية اختبار")}, {"TPE1", []byte("\x03Artist A")}, {"TPE2", []byte("\x03Album Artist")}, {"TALB", []byte("\x03Local Album")}, {"TDRC", []byte("\x032026")}, {"TRCK", []byte("\x034/12")}, {"TPOS", []byte("\x031/2")}, {"TCOM", []byte("\x03Local Composer")}, {"TEXT", []byte("\x03Local Poet")}, {"TXXX", []byte("\x03PRODUCER\x00Local Producer")}, {"IPLS", []byte("\x03Mix Engineer\x00Engineer Name")}, {"APIC", append([]byte("\x03image/png\x00\x03\x00"), art...)},
	} {
		b = append(b, frame(f.id, f.body, version)...)
	}
	tag := []byte{'I', 'D', '3', version, 0, 0}
	tag = append(tag, sync4(len(b))...)
	return append(tag, b...)
}
func sourceFixture(t *testing.T, name string) []byte {
	t.Helper()
	b, e := os.ReadFile(filepath.Join("..", "..", "tools", "transitionmodels", "testdata", name))
	if e != nil {
		t.Fatal(e)
	}
	return b
}
func selected(t *testing.T, ext string, b []byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "selected"+ext)
	if e := os.WriteFile(p, b, 0600); e != nil {
		t.Fatal(e)
	}
	return p
}
func mp3Fixture(t *testing.T, version byte, art []byte) string {
	original := sourceFixture(t, "synthetic-tone.mp3")
	if string(original[:3]) == "ID3" {
		n, _ := synchsafe(original[6:10])
		original = original[10+n:]
	}
	tag := id3tag(t, version, art)
	return selected(t, ".mp3", append(tag, original...))
}
func assertAlpha(t *testing.T, track Track, want uint8) {
	t.Helper()
	if track.ArtworkMIME != "image/png" {
		t.Fatalf("expected alpha-preserving PNG, not %s", track.ArtworkMIME)
	}
	x, e := png.Decode(bytes.NewReader(track.Artwork))
	if e != nil {
		t.Fatal(e)
	}
	if a := color.NRGBAModel.Convert(x.At(2, 2)).(color.NRGBA).A; a != want {
		t.Fatalf("actual alpha %d, want %d", a, want)
	}
}
func TestMP3ID3v23v24UnicodeTrackAndCredits(t *testing.T) {
	for _, v := range []byte{3, 4} {
		p := mp3Fixture(t, v, pngFixture(t, 120))
		x, e := Read(p)
		if e != nil {
			t.Fatal(e)
		}
		if x.Title != "أغنية اختبار" || x.Artist != "Artist A" || x.Album != "Local Album" || x.AlbumArtist != "Album Artist" || x.Year != "2026" || x.TrackNumber != "4/12" || x.DiscNumber != "1/2" || x.Composer != "Local Composer" || x.Producer != "Local Producer" || x.Lyricist != "Local Poet" || len(x.Credits) != 1 || x.Credits[0].Role != "Mix Engineer" || !validKey(x.Key) {
			t.Fatalf("missing tags: %+v", x.Details)
		}
		assertAlpha(t, x, 120)
	}
}
func leLV(b []byte) []byte {
	r := make([]byte, 4)
	binary.LittleEndian.PutUint32(r, uint32(len(b)))
	return append(r, b...)
}
func beLV(b []byte) []byte {
	r := make([]byte, 4)
	binary.BigEndian.PutUint32(r, uint32(len(b)))
	return append(r, b...)
}
func flacBlock(kind byte, last bool, b []byte) []byte {
	if last {
		kind |= 128
	}
	return append([]byte{kind, byte(len(b) >> 16), byte(len(b) >> 8), byte(len(b))}, b...)
}
func TestFLACVorbisCommentsAndPicture(t *testing.T) {
	base := sourceFixture(t, "synthetic-tone.flac")
	if string(base[:4]) != "fLaC" || base[4]&127 != 0 {
		t.Fatal("synthetic FLAC fixture invalid")
	}
	info := base[8:42]
	p := 4
	for {
		last := base[p]&128 != 0
		n := int(base[p+1])<<16 | int(base[p+2])<<8 | int(base[p+3])
		p += 4 + n
		if last {
			break
		}
	}
	c := leLV([]byte("generated fixture"))
	fields := []string{"TITLE=Local FLAC", "ARTIST=One", "ARTIST=Two", "ALBUM=Collection", "ALBUMARTIST=Artists", "DATE=2024-06-07", "TRACKNUMBER=7", "DISCNUMBER=2", "COMPOSER=Composer", "PRODUCER=Producer", "SONGWRITER=Writer", "MIXER=Mixer"}
	var count [4]byte
	binary.LittleEndian.PutUint32(count[:], uint32(len(fields)))
	c = append(c, count[:]...)
	for _, v := range fields {
		c = append(c, leLV([]byte(v))...)
	}
	data := []byte{0, 0, 0, 3}
	data = append(data, beLV([]byte("image/png"))...)
	data = append(data, beLV([]byte("front cover"))...)
	data = append(data, make([]byte, 16)...)
	data = append(data, beLV(pngFixture(t, 82))...)
	b := []byte("fLaC")
	b = append(b, flacBlock(0, false, info)...)
	b = append(b, flacBlock(4, false, c)...)
	b = append(b, flacBlock(6, true, data)...)
	b = append(b, base[p:]...)
	x, e := Read(selected(t, ".flac", b))
	if e != nil {
		t.Fatal(e)
	}
	if x.Title != "Local FLAC" || x.Artist != "One" || len(x.FeaturedArtists) != 1 || x.FeaturedArtists[0] != "Two" || x.Year != "2024-06-07" || x.Songwriter != "Writer" || x.DurationMS != 2400 || x.SampleRate != 48000 || x.BitDepth != 24 || x.TrackNumber != "7" || len(x.Credits) != 1 {
		t.Fatalf("unexpected FLAC metadata: %+v", x.Details)
	}
	assertAlpha(t, x, 82)
}
func waveChunk(id string, b []byte) []byte {
	out := append([]byte(id), 0, 0, 0, 0)
	binary.LittleEndian.PutUint32(out[4:8], uint32(len(b)))
	out = append(out, b...)
	if len(b)&1 != 0 {
		out = append(out, 0)
	}
	return out
}
func wavFixture(t *testing.T, withID3 bool, art []byte) string {
	var fmt [16]byte
	binary.LittleEndian.PutUint16(fmt[0:], 1)
	binary.LittleEndian.PutUint16(fmt[2:], 1)
	binary.LittleEndian.PutUint32(fmt[4:], 8000)
	binary.LittleEndian.PutUint32(fmt[8:], 16000)
	binary.LittleEndian.PutUint16(fmt[12:], 2)
	binary.LittleEndian.PutUint16(fmt[14:], 16)
	b := append([]byte("RIFF\x00\x00\x00\x00WAVE"), waveChunk("fmt ", fmt[:])...)
	tone := make([]byte, 16000*2)
	for j := 0; j < len(tone)/2; j++ {
		binary.LittleEndian.PutUint16(tone[2*j:], uint16(int16(1500*math.Sin(2*math.Pi*440*float64(j)/8000))))
	}
	b = append(b, waveChunk("data", tone)...)
	list := []byte("INFO")
	for _, v := range [][2]string{{"INAM", "WAV Info title"}, {"IART", "WAV Artist"}, {"IPRD", "Local WAV Album"}, {"ICRD", "2022"}, {"ITRK", "9"}} {
		list = append(list, waveChunk(v[0], []byte(v[1]+"\x00"))...)
	}
	b = append(b, waveChunk("LIST", list)...)
	if withID3 {
		b = append(b, waveChunk("id3 ", id3tag(t, 3, art))...)
	}
	binary.LittleEndian.PutUint32(b[4:8], uint32(len(b)-8))
	return selected(t, ".wav", b)
}
func TestWAVInfoAfterAudioAndID3Cover(t *testing.T) {
	x, e := Read(wavFixture(t, false, nil))
	if e != nil || x.Title != "WAV Info title" || x.Artist != "WAV Artist" || x.Album != "Local WAV Album" || x.TrackNumber != "9" || x.Year != "2022" || x.DurationMS != 2000 {
		t.Fatal(x.Details, e, x.DurationMS)
	}
	x, e = Read(wavFixture(t, true, pngFixture(t, 75)))
	if e != nil || x.Title != "أغنية اختبار" || x.Artist != "Artist A" {
		t.Fatal(x.Details, e)
	}
	assertAlpha(t, x, 75)
}
func TestProfileOverridesPersistAndLeaveMusicUntouched(t *testing.T) {
	p := mp3Fixture(t, 4, pngFixture(t, 80))
	original, e := os.ReadFile(p)
	if e != nil {
		t.Fatal(e)
	}
	digest := sha256.Sum256(original)
	root := t.TempDir()
	s := NewStore(root)
	x, e := s.Read(p)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = os.Stat(filepath.Join(root, storeFolder)); !os.IsNotExist(e) {
		t.Fatal("read created a store")
	}
	custom := selected(t, ".png", pngFixture(t, 42))
	d := x.Details
	d.Title = "My preferred title"
	d.Artist = "My artist, band & friends"
	d.FeaturedArtists = []string{"ضيف", "Guest / Friends", "my artist, BAND & friends", "  ضيف  ", ""}
	d.Album = "My library album"
	d.Producer = "Edited producer"
	d.Credits = []Credit{{"Additional writing", "My credit"}}
	x, e = s.Save(p, x.Key, d, ArtworkEdit{Path: custom})
	if e != nil || !x.HasOverride || !x.CustomArtwork || x.Title != d.Title {
		t.Fatal(x.Details, e)
	}
	assertAlpha(t, x, 42)
	reopened := NewStore(root)
	y, e := reopened.Read(p)
	if e != nil || y.Album != d.Album || y.Artist != d.Artist || !slices.Equal(y.FeaturedArtists, []string{"ضيف", "Guest / Friends"}) || len(y.Credits) != 1 || y.Credits[0] != d.Credits[0] {
		t.Fatal(y.Details, e)
	}
	assertAlpha(t, y, 42)
	d.Title = "Another title"
	d.FeaturedArtists = nil
	y, e = reopened.Save(p, x.Key, d, ArtworkEdit{})
	if e != nil || len(y.FeaturedArtists) != 0 {
		t.Fatal(y.FeaturedArtists, e)
	}
	assertAlpha(t, y, 42)
	y, e = reopened.Save(p, x.Key, d, ArtworkEdit{Hide: true})
	if e != nil || len(y.Artwork) != 0 {
		t.Fatal(e, "hide")
	}
	y, e = reopened.Save(p, x.Key, d, ArtworkEdit{Reset: true})
	if e != nil {
		t.Fatal(e)
	}
	assertAlpha(t, y, 80)
	y, e = reopened.Reset(p, x.Key)
	if e != nil || y.HasOverride || y.Title == d.Title {
		t.Fatal(e, y.Details)
	}
	bytes, e := os.ReadFile(p)
	if e != nil || sha256.Sum256(bytes) != digest {
		t.Fatal("original music bytes changed")
	}
	entries, e := os.ReadDir(filepath.Join(root, storeFolder))
	if e != nil || len(entries) != 0 {
		t.Fatal("orphan override files", len(entries), e)
	}
}
func TestBadArtworkAndChangedTrackDoNotReplaceLastOverride(t *testing.T) {
	p := mp3Fixture(t, 3, pngFixture(t, 88))
	s := NewStore(t.TempDir())
	x, e := s.Read(p)
	if e != nil {
		t.Fatal(e)
	}
	d := x.Details
	d.Title = "Keep me"
	if _, e = s.Save(p, x.Key, d, ArtworkEdit{}); e != nil {
		t.Fatal(e)
	}
	d.Title = "Must not save"
	bad := selected(t, ".png", []byte("not an image"))
	if _, e = s.Save(p, x.Key, d, ArtworkEdit{Path: bad}); e == nil {
		t.Fatal("invalid image accepted")
	}
	y, e := s.Read(p)
	if e != nil || y.Title != "Keep me" {
		t.Fatal(y.Details, e)
	}
	b, e := os.ReadFile(p)
	if e != nil {
		t.Fatal(e)
	}
	b[len(b)-1] ^= 1
	if e = os.WriteFile(p, b, 0600); e != nil {
		t.Fatal(e)
	}
	z, e := s.Read(p)
	if e != nil || z.Key == x.Key || z.HasOverride {
		t.Fatal("file replacement reused stale metadata")
	}
	if _, e = s.Save(p, x.Key, d, ArtworkEdit{}); e == nil {
		t.Fatal("stale edit accepted")
	}
}
func TestLimitsAndUnsafePaths(t *testing.T) {
	if _, e := Read("https://example.invalid/track.mp3"); e == nil {
		t.Fatal("accepted remote URL")
	}
	bad := []byte{'I', 'D', '3', 4, 0, 0, 127, 127, 127, 127}
	bad = append(bad, make([]byte, 20)...)
	x, e := Read(selected(t, ".mp3", bad))
	if e != nil || x.Title != "selected" || x.TagWarning == "" {
		t.Fatal(x.Details, e, "expected safe filename fallback")
	}
	p := mp3Fixture(t, 3, pngFixture(t, 100))
	link := filepath.Join(t.TempDir(), "link.mp3")
	if e = os.Symlink(p, link); e == nil {
		if _, e = Read(link); e == nil {
			t.Fatal("accepted symlink")
		}
	}
	oversized := image.NewRGBA(image.Rect(0, 0, 8193, 1))
	var pngBits bytes.Buffer
	if e = png.Encode(&pngBits, oversized); e != nil {
		t.Fatal(e)
	}
	if _, _, e = normalizeArtwork(pngBits.Bytes()); e == nil {
		t.Fatal("accepted oversized image dimensions")
	}
	d := Details{Title: strings.Repeat("x", maxText+1)}
	if validDetails(d) {
		t.Fatal("accepted excessive display text")
	}
}

// ID3 artist boundaries are NUL separators or repeated frames, not
// punctuation inside a single artist; UTF-16 endian must survive splitting.
func TestStructuredID3Artists(t *testing.T) {
	var payload []byte
	payload = append(payload, frame("TXXX", []byte("\x03FEATUREDARTIST\x00Guest, Inc."), 4)...)
	payload = append(payload, frame("TPE1", utf16tag("Duo / Name\x00ضيف\x00AC/DC"), 4)...)
	payload = append(payload, frame("TPE1", []byte("\x03guest, inc."), 4)...)
	tag := append([]byte{'I', 'D', '3', 4, 0, 0}, sync4(len(payload))...)
	path := selected(t, ".mp3", append(tag, payload...))
	track, err := Read(path)
	if err != nil || track.Artist != "Duo / Name" || !slices.Equal(track.FeaturedArtists, []string{"Guest, Inc.", "ضيف", "AC/DC"}) {
		t.Fatalf("structured ID3 artist names: %+v; err %v", track.Details, err)
	}
}
