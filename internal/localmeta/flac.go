package localmeta

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"io"
	"strings"
)

func readFLAC(r io.ReaderAt, size int64, c *tagCollector, t *Track) error {
	p, e := readID3(r, 0, size, c, t)
	if e != nil {
		return e
	}
	var h [4]byte
	if _, e = r.ReadAt(h[:], p); e != nil || string(h[:]) != "fLaC" {
		return errors.New("invalid native FLAC header")
	}
	p += 4
	metaStart := p
	for i := 0; i < 256; i++ {
		if _, e = r.ReadAt(h[:], p); e != nil {
			return e
		}
		n := int64(h[1])<<16 | int64(h[2])<<8 | int64(h[3])
		p += 4
		if p+n > size || p+n-metaStart > maxTag {
			return errors.New("FLAC metadata exceeds the preview limit")
		}
		kind := h[0] & 127
		if kind == 0 || kind == 4 || kind == 6 {
			b := make([]byte, n)
			if _, e = r.ReadAt(b, p); e != nil {
				return e
			}
			switch kind {
			case 0:
				if len(b) == 34 {
					t.SampleRate = int(b[10])<<12 | int(b[11])<<4 | int(b[12])>>4
					t.Channels = 1 + int((b[12]>>1)&7)
					t.BitDepth = 1 + (int(b[12]&1)<<4 | int(b[13])>>4)
					samples := int64(b[13]&15)<<32 | int64(binary.BigEndian.Uint32(b[14:18]))
					if t.SampleRate > 0 {
						t.DurationMS = samples * 1000 / int64(t.SampleRate)
					}
				}
			case 4:
				if e = parseComments(b, c); e != nil {
					return e
				}
			case 6:
				parsePictureBlock(b, c)
			}
		}
		p += n
		if h[0]&128 != 0 {
			return nil
		}
	}
	return errors.New("FLAC metadata blocks are too numerous")
}
func takeLV(b *[]byte, order binary.ByteOrder, limit int) ([]byte, bool) {
	if len(*b) < 4 {
		return nil, false
	}
	n := int64(order.Uint32((*b)[:4]))
	*b = (*b)[4:]
	if n > int64(limit) || n > int64(len(*b)) {
		return nil, false
	}
	v := (*b)[:n]
	*b = (*b)[n:]
	return v, true
}
func parseComments(b []byte, c *tagCollector) error {
	if _, ok := takeLV(&b, binary.LittleEndian, 1<<20); !ok || len(b) < 4 {
		return errors.New("truncated FLAC comments")
	}
	count := int(binary.LittleEndian.Uint32(b[:4]))
	b = b[4:]
	if count > 4096 {
		return errors.New("too many FLAC comments")
	}
	for i := 0; i < count; i++ {
		raw, ok := takeLV(&b, binary.LittleEndian, maxTag)
		if !ok {
			return errors.New("truncated FLAC comment")
		}
		eq := bytes.IndexByte(raw, '=')
		if eq <= 0 || eq > 128 {
			continue
		}
		key := string(raw[:eq])
		v := raw[eq+1:]
		if strings.EqualFold(key, "METADATA_BLOCK_PICTURE") {
			if len(v) <= base64.StdEncoding.EncodedLen(maxArtInput) {
				p, e := base64.StdEncoding.DecodeString(string(v))
				if e == nil {
					parsePictureBlock(p, c)
				}
			}
			continue
		}
		if len(v) > 4096 {
			continue
		}
		c.put(key, byteText(v))
	}
	return nil
}
func parsePictureBlock(b []byte, c *tagCollector) {
	if len(b) < 4 {
		return
	}
	kind := int(binary.BigEndian.Uint32(b[:4]))
	b = b[4:]
	mime, ok := takeLV(&b, binary.BigEndian, 96)
	if !ok {
		return
	}
	m := strings.ToLower(string(mime))
	if m != "image/png" && m != "image/jpeg" && m != "image/jpg" {
		return
	} // URL pictures are never resolved
	if _, ok = takeLV(&b, binary.BigEndian, 1<<20); !ok || len(b) < 16 {
		return
	}
	b = b[16:]
	data, ok := takeLV(&b, binary.BigEndian, maxArtInput)
	if ok {
		c.picture(data, kind)
	}
}
