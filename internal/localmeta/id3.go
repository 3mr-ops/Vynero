package localmeta

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

func synchsafe(b []byte) (int, bool) {
	if len(b) != 4 {
		return 0, false
	}
	v := 0
	for _, x := range b {
		if x > 127 {
			return 0, false
		}
		v = v<<7 | int(x)
	}
	return v, true
}
func latin1(b []byte) string {
	r := make([]rune, len(b))
	for j, x := range b {
		r[j] = rune(x)
	}
	return string(r)
}
func byteText(b []byte) string {
	if utf8.Valid(b) {
		return string(b)
	}
	return latin1(b)
}
func idText(enc byte, b []byte) string {
	switch enc {
	case 0:
		return latin1(b)
	case 3:
		return strings.ToValidUTF8(string(b), "�")
	case 1, 2:
		var order binary.ByteOrder = binary.BigEndian
		if enc == 1 && len(b) >= 2 {
			if b[0] == 0xff && b[1] == 0xfe {
				order = binary.LittleEndian
				b = b[2:]
			} else if b[0] == 0xfe && b[1] == 0xff {
				b = b[2:]
			}
		}
		u := make([]uint16, len(b)/2)
		for j := range u {
			u[j] = order.Uint16(b[2*j:])
		}
		return string(utf16.Decode(u))
	}
	return ""
}
func textFields(enc byte, b []byte) []string {
	// The ID3 UTF-16 BOM selects endian for subsequent NUL-separated
	// strings as well, so split the decoded text, not raw code units.
	return strings.Split(idText(enc, b), "\x00")
}
func textValue(enc byte, b []byte) string {
	var values []string
	for _, v := range textFields(enc, b) {
		if s := text(v); s != "" {
			values = append(values, s)
		}
		if len(values) >= 24 {
			break
		}
	}
	return text(strings.Join(values, " / "))
}
func splitDescription(enc byte, b []byte) (string, []byte, bool) {
	step := 1
	if enc == 1 || enc == 2 {
		step = 2
	}
	for i := 0; i+step <= len(b) && i < 4096; i += step {
		if b[i] == 0 && (step == 1 || b[i+1] == 0) {
			return text(idText(enc, b[:i])), b[i+step:], true
		}
	}
	return "", nil, false
}
func deunsync(b []byte) []byte {
	r := make([]byte, 0, len(b))
	for i := 0; i < len(b); i++ {
		r = append(r, b[i])
		if b[i] == 0xff && i+1 < len(b) && b[i+1] == 0 {
			i++
		}
	}
	return r
}
func readID3(r io.ReaderAt, pos, available int64, c *tagCollector, t *Track) (int64, error) {
	var h [10]byte
	if available < 10 {
		return 0, nil
	}
	if _, e := r.ReadAt(h[:], pos); e != nil {
		return 0, e
	}
	if string(h[:3]) != "ID3" {
		return 0, nil
	}
	v := h[3]
	if v < 2 || v > 4 || h[4] == 0xff {
		return 0, errors.New("unsupported ID3 version")
	}
	n, ok := synchsafe(h[6:])
	if !ok || n > maxTag || int64(n)+10 > available {
		return 0, errors.New("oversized or truncated ID3 tag")
	}
	tag := make([]byte, n)
	if _, e := r.ReadAt(tag, pos+10); e != nil {
		return 0, e
	}
	if v == 2 && h[5]&0x40 != 0 {
		return 0, errors.New("compressed ID3 tags unsupported")
	}
	if h[5]&0x80 != 0 && v < 4 {
		tag = deunsync(tag)
	}
	if h[5]&0x40 != 0 && v >= 3 {
		if len(tag) < 4 {
			return 0, io.ErrUnexpectedEOF
		}
		n := 0
		if v == 4 {
			n, ok = synchsafe(tag[:4])
			if !ok {
				return 0, errors.New("invalid ID3 extended header")
			}
		} else {
			n = int(binary.BigEndian.Uint32(tag[:4])) + 4
		}
		if n < 4 || n > len(tag) {
			return 0, errors.New("truncated ID3 extended header")
		}
		tag = tag[n:]
	}
	for frames := 0; frames < 512 && len(tag) > 0; frames++ {
		header, idLen := 10, 4
		if v == 2 {
			header, idLen = 6, 3
		}
		if len(tag) < header || tag[0] == 0 {
			break
		}
		id := string(tag[:idLen])
		valid := true
		for _, x := range id {
			if !(x >= 'A' && x <= 'Z' || x >= '0' && x <= '9') {
				valid = false
			}
		}
		if !valid {
			break
		}
		frameSize := 0
		switch v {
		case 2:
			frameSize = int(tag[3])<<16 | int(tag[4])<<8 | int(tag[5])
		case 3:
			frameSize = int(binary.BigEndian.Uint32(tag[4:8]))
		case 4:
			frameSize, ok = synchsafe(tag[4:8])
			if !ok {
				return 0, errors.New("invalid ID3 frame length")
			}
		}
		if frameSize < 1 || frameSize > len(tag)-header {
			break
		}
		var flags byte
		if v >= 3 {
			flags = tag[9]
		}
		b := tag[header : header+frameSize]
		tag = tag[header+frameSize:]
		// Do not decompress, decrypt, or interpret unknown grouped ID3 payloads.
		if v == 3 && flags&0xe0 != 0 || v == 4 && flags&0x4c != 0 {
			continue
		}
		if v == 4 {
			if flags&2 != 0 || h[5]&0x80 != 0 {
				b = deunsync(b)
			}
			if flags&1 != 0 {
				if len(b) < 4 {
					continue
				}
				b = b[4:]
			}
		}
		parseID3Frame(id, b, c, t)
	}
	advance := int64(n) + 10
	if v == 4 && h[5]&0x10 != 0 && advance+10 <= available {
		advance += 10
	}
	return advance, nil
}
func parseID3Frame(id string, b []byte, c *tagCollector, t *Track) {
	if len(b) < 2 {
		return
	}
	if id != "PIC" && id != "APIC" && len(b) > 16<<10 {
		return
	}
	enc := b[0]
	if enc > 3 {
		return
	}
	switch id {
	case "APIC", "PIC":
		p := b[1:]
		if id == "PIC" {
			if len(p) < 4 {
				return
			}
			typ := strings.ToUpper(string(p[:3]))
			if typ != "JPG" && typ != "PNG" {
				return
			}
			p = p[3:]
		} else {
			z := bytes.IndexByte(p, 0)
			if z < 0 || z > 96 {
				return
			}
			mime := strings.ToLower(string(p[:z]))
			if mime != "image/png" && mime != "image/jpeg" && mime != "image/jpg" {
				return
			}
			p = p[z+1:]
		}
		if len(p) < 2 {
			return
		}
		kind := int(p[0])
		_, data, ok := splitDescription(enc, p[1:])
		if ok {
			c.picture(data, kind)
		}
	case "TPE1", "TP1":
		for name := range strings.SplitSeq(idText(enc, b[1:]), "\x00") {
			c.put(id, name)
			if len(c.d.FeaturedArtists) >= MaxFeaturedArtists {
				break
			}
		}
	case "TXXX", "TXX":
		fields := textFields(enc, b[1:])
		if len(fields) < 2 {
			return
		}
		switch cleanTagKey(fields[0]) {
		case "ARTIST", "FEATUREDARTIST", "FEATURED ARTIST", "FEATURED ARTISTS", "FEATURING":
			for _, name := range fields[1:min(len(fields), MaxFeaturedArtists+2)] {
				c.put(fields[0], name)
			}
			return
		}
		v := text(strings.Join(fields[1:], " / "))
		c.put(fields[0], v)
	case "TIPL", "TMCL", "IPLS", "IPL":
		fields := textFields(enc, b[1:])
		for j := 0; j+1 < len(fields) && j < maxCredits*2; j += 2 {
			c.credit(fields[j], fields[j+1])
		}
	case "TLEN", "TLE":
		if n, e := strconv.ParseInt(textValue(enc, b[1:]), 10, 64); e == nil && n > 0 && n <= 24*60*60*1000 {
			t.DurationMS = n
		}
	default:
		if strings.HasPrefix(id, "T") {
			c.put(id, textValue(enc, b[1:]))
		}
	}
}
func readMP3(r io.ReaderAt, size int64, c *tagCollector, t *Track) error {
	_, e := readID3(r, 0, size, c, t)
	if size >= 128 {
		var b [128]byte
		if _, er := r.ReadAt(b[:], size-128); er == nil && string(b[:3]) == "TAG" {
			v := func(a, z int) string { return text(latin1(bytes.TrimRight(b[a:z], "\x00 "))) }
			fill(&c.d.Title, v(3, 33))
			fill(&c.d.Artist, v(33, 63))
			fill(&c.d.Album, v(63, 93))
			fill(&c.d.Year, v(93, 97))
			if b[125] == 0 && b[126] > 0 {
				fill(&c.d.TrackNumber, strconv.Itoa(int(b[126])))
			}
		}
	}
	return e
}
