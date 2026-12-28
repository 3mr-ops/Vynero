package lyrics

import (
	"testing"
	"time"
)

// Authored breaks survive the provider conversion without adding fake sung rows.
func TestInstrumentalCueBoundaries(t *testing.T) {
	s := time.Second
	lines := Build("[00:05.00]A blue window\n[00:09.00]♪\n[00:12.00]♫\n[00:19.00]Lights along the road\n[00:24.00][Instrumental]\n", "", "")
	if len(lines) != 2 || lines[0].RestAt != 9*s || lines[1].RestAt != 24*s {
		t.Fatalf("lost cues or exposed them as lyrics: %+v", lines)
	}
	for _, tc := range []struct {
		at     time.Duration
		active bool
	}{{0, true}, {5*s - time.Nanosecond, true}, {5 * s, false}, {9*s - time.Nanosecond, false}, {9 * s, true}, {18 * s, true}, {19 * s, false}, {24 * s, true}, {30 * s, false}} {
		g, ok := InstrumentalInterval(lines, tc.at, 30*s)
		if got := ok && tc.at >= g.From && tc.at < g.To; got != tc.active {
			t.Fatalf("at %v: got %v [%v,%v)", tc.at, got, g.From, g.To)
		}
	}
}

// A guessed word spread, unsynced text, a short breath and sustained duet
// vocals are not evidence of an instrumental break.
func TestInstrumentalRejectsUncertainOrShortIntervals(t *testing.T) {
	s := time.Second
	for _, tc := range []struct {
		name  string
		lines []Line
		pos   time.Duration
	}{
		{"missing", nil, 2 * s},
		{"line only", Build("[00:00.00]I am still here\n[00:25.00]A window glows", "", ""), 15 * s},
		{"ordinary blank", Build("[00:00.00]I am still here\n[00:08.00]\n[00:25.00]A window glows", "", ""), 15 * s},
		{"unsynced", []Line{{Unsynced: true, Text: "[instrumental]"}}, 0},
		{"short", []Line{{At: 0, End: 4 * s, Timed: true}, {At: 7 * s}}, 5 * s},
		{"word sustains", []Line{{At: 0, End: 4 * s, Timed: true, Words: []Word{{Start: 0, End: 18 * s}}}, {At: 20 * s}}, 8 * s},
		{"other singer sustains", []Line{{At: 0, End: 17 * s, Timed: true}, {At: 3 * s, End: 6 * s, Timed: true}, {At: 20 * s}}, 9 * s},
		{"plain text not a marker", Build("[00:00.00]Music\n[00:18.00]I meant [instrumental] as text", "", ""), 8 * s},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g, ok := InstrumentalInterval(tc.lines, tc.pos, 20*s)
			if ok && tc.pos >= g.From {
				t.Fatalf("false rest: %+v", g)
			}
		})
	}
	// Only a real word-timed ending authorizes unmarked interior and outro rests.
	lines := []Line{{At: s, End: 3 * s, Timed: true, Text: "here"}, {At: 10 * s, End: 12 * s, Timed: true, Text: "home"}}
	for _, at := range []time.Duration{5 * s, 15 * s} {
		if g, ok := InstrumentalInterval(lines, at, 20*s); !ok || at < g.From {
			t.Fatalf("missing measured gap at %v", at)
		}
	}
	explicit := Build("[00:00.00][موسيقى]", "", "")
	if g, ok := InstrumentalInterval(explicit, 8*s, 20*s); !ok || g.From != 0 || g.To != 20*s {
		t.Fatalf("whole instrumental: %+v", g)
	}
}

// Repeated playback-position queries allocate nothing.
func BenchmarkInstrumentalInterval(b *testing.B) {
	s := time.Second
	lines := Build("[00:01.00]Skyward\n[00:03.00]♫\n[00:15.00]Near home", "", "")
	b.ReportAllocs()
	for b.Loop() {
		_, _ = InstrumentalInterval(lines, 8*s, 20*s)
	}
}
