package lyrics

import (
	"strings"
	"time"
)

// Authored section cues only. A lyric containing "music" or "instrumental"
// is not itself a cue. Bare text is intentionally not classified.
func restCue(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return false
	}
	onlyNotes := true
	for _, r := range s {
		switch r {
		case '♪', '♫', '♬', '♩', '🎵', '🎶', ' ', '\t', '\ufe0f':
		default:
			onlyNotes = false
		}
	}
	if onlyNotes && strings.ContainsAny(s, "♪♫♬♩🎵🎶") {
		return true
	}
	switch {
	case strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]"), strings.HasPrefix(s, "(") && strings.HasSuffix(s, ")"):
		s = strings.TrimSpace(s[1 : len(s)-1])
		for _, label := range [...]string{"instrumental", "instrumental break", "instrumental interlude", "musical interlude", "موسيقى", "فاصل موسيقي", "間奏", "间奏"} {
			if strings.EqualFold(s, label) {
				return true
			}
		}
	}
	return false
}

// Compact the original parser slice, preserving placement of positive cues
// without changing the indexes of actual sung lines or adding fake words.
func retainRestCues(lines []Line) []Line {
	out := lines[:0]
	firstCue := time.Duration(-1)
	for _, l := range lines {
		if l.Text == "" {
			continue
		}
		if restCue(l.Text) {
			if firstCue < 0 {
				firstCue = l.At
			}
			if n := len(out); n > 0 && out[n-1].RestAt == 0 && l.At > out[n-1].At {
				out[n-1].RestAt = l.At
			}
			continue
		}
		out = append(out, l)
	}
	if len(out) == 0 && firstCue >= 0 {
		return append(out, Line{At: firstCue, RestOnly: true})
	}
	return out
}

func authoredEnd(l Line) time.Duration {
	end := l.End
	for _, w := range l.Words {
		end = max(end, w.End)
	}
	return end
}

const minimumInstrumental = 4 * time.Second

// InstrumentalInterval returns the current (or next) evidenced break within
// the current synchronized line. It needs no audio, allocation or retained
// playback state. Lookup is logarithmic except when checking overlapping
// authored lines: earlier vocals must not be hidden by a shorter duet line.
func InstrumentalInterval(lines []Line, pos, duration time.Duration) (Quiet, bool) {
	if len(lines) == 0 || lines[0].Unsynced || pos < 0 || duration > 0 && pos >= duration {
		return Quiet{}, false
	}
	i := Index(lines, pos)
	var from, to time.Duration
	switch {
	case i < 0:
		if lines[0].RestOnly {
			from, to = lines[0].At, duration
		} else {
			to = lines[0].At
		}
	case lines[i].Unsynced:
		return Quiet{}, false
	default:
		l := &lines[i]
		to = duration
		if i+1 < len(lines) {
			to = lines[i+1].At
		}
		switch {
		case l.RestOnly:
			from = l.At
		case l.RestAt > l.At:
			from = l.RestAt
		case l.Timed && l.End > l.At:
			// Do not shorten a held final word or an authored line end.
			from = authoredEnd(*l)
		default:
			return Quiet{}, false // line-only LRC End is a word-spreading estimate
		}
		if to-from < minimumInstrumental {
			return Quiet{}, false
		}
		// Check earlier authored overlapping voices only, not synthetic LRC ends.
		for j := i - 1; j >= 0; j-- {
			if prev := &lines[j]; prev.Timed {
				from = max(from, authoredEnd(*prev))
			}
		}
	}
	if duration > 0 {
		to = min(to, duration)
	}
	if to-from < minimumInstrumental || to <= pos {
		return Quiet{}, false
	}
	return Quiet{From: from, To: to}, true
}
