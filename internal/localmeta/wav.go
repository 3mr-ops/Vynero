package localmeta

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
)

func readWAV(r io.ReaderAt, size int64, c *tagCollector, t *Track) error {
	var h [12]byte
	if _, e := r.ReadAt(h[:], 0); e != nil || string(h[:4]) != "RIFF" || string(h[8:]) != "WAVE" {
		return errors.New("invalid local WAV header")
	}
	end := 8 + int64(binary.LittleEndian.Uint32(h[4:8]))
	if end < 12 || end > size {
		return errors.New("truncated WAV")
	}
	fallback := tagCollector{}
	var data, byteRate int64
	totalMeta := int64(0)
	for n, p := 0, int64(12); p < end && n < 1024; n++ {
		var a [8]byte
		if _, e := r.ReadAt(a[:], p); e != nil {
			return e
		}
		p += 8
		ln := int64(binary.LittleEndian.Uint32(a[4:]))
		if p+ln > end {
			return errors.New("truncated WAV chunk")
		}
		switch string(a[:4]) {
		case "fmt ":
			if ln >= 16 {
				var fmt [16]byte
				if _, e := r.ReadAt(fmt[:], p); e != nil {
					return e
				}
				t.Channels = int(binary.LittleEndian.Uint16(fmt[2:]))
				t.SampleRate = int(binary.LittleEndian.Uint32(fmt[4:]))
				t.BitDepth = int(binary.LittleEndian.Uint16(fmt[14:]))
				byteRate = int64(binary.LittleEndian.Uint32(fmt[8:]))
			}
		case "data":
			data = ln
		case "LIST":
			if ln <= 1<<20 {
				totalMeta += ln
				if totalMeta > maxTag {
					return errors.New("oversized WAV tags")
				}
				b := make([]byte, ln)
				if _, e := r.ReadAt(b, p); e != nil {
					return e
				}
				parseInfo(b, &fallback)
			}
		case "id3 ", "ID3 ":
			totalMeta += ln
			if totalMeta > maxTag {
				return errors.New("oversized WAV tags")
			}
			if _, e := readID3(r, p, ln, c, t); e != nil {
				return e
			}
		}
		p += ln + (ln & 1)
	}
	mergeMissing(&c.d, fallback.d)
	if byteRate > 0 && data > 0 {
		t.DurationMS = data * 1000 / byteRate
	}
	return nil
}
func parseInfo(b []byte, c *tagCollector) {
	if len(b) < 4 || string(b[:4]) != "INFO" {
		return
	}
	b = b[4:]
	for n := 0; n < 128 && len(b) >= 8; n++ {
		key := string(b[:4])
		l := int(binary.LittleEndian.Uint32(b[4:8]))
		b = b[8:]
		if l <= 0 || l > len(b) {
			return
		}
		raw := bytes.TrimRight(b[:l], "\x00 ")
		if len(raw) <= 4096 {
			c.put(key, byteText(raw))
		}
		l += l & 1
		if l > len(b) {
			return
		}
		b = b[l:]
	}
}
