package spotify

import (
	"encoding/json"
	"strings"
	"testing"
)

// Playlist detail must not let an early thumbnail or empty source mask higher resolution metadata.
func TestPlaylistArtworkUsesLargestSuppliedRendition(t *testing.T) {
	for _, tc := range []struct{ name, groups, want string }{
		{"multiple groups", `[{"sources":[{"url":"thumb","width":60}]},{"sources":[{"url":"medium","width":300},{"url":"full","width":1024}]}]`, "full"},
		{"empty URL cannot win", `[{"sources":[{"url":"","width":3000},{"url":"valid","width":320}]}]`, "valid"},
		{"unknown widths retain order", `[{"sources":[]},{"sources":[{"url":"preferred"}]},{"sources":[{"url":"other"}]}]`, "preferred"},
		{"equal widths retain order", `[{"sources":[{"url":"preferred","width":640}]},{"sources":[{"url":"other","width":640}]}]`, "preferred"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var e gqlEntity
			if err := json.Unmarshal([]byte(`{"__typename":"Playlist","uri":"spotify:playlist:test","images":{"items":`+tc.groups+`}}`), &e); err != nil {
				t.Fatal(err)
			}
			p, ok := e.playlist()
			if !ok || p.Cover() != tc.want {
				t.Fatalf("got %q, want %q", p.Cover(), tc.want)
			}
		})
	}
}

// The same playlist can supply all three known same-art mosaic sizes to different views.
func TestPlaylistMosaicRenditionFollowsSurface(t *testing.T) {
	const prefix = "https://mosaic.scdn.co/"
	ids := strings.Repeat("12", 80)
	for _, supplied := range []string{"60", "300", "640"} {
		source := prefix + supplied + "/" + ids
		if key, ok := FolderCoverUpgrade(source, 320); !ok || key != prefix+"640/"+ids+"#320" {
			t.Fatalf("folder cover upgrade for %s yielded %q", supplied, key)
		}
		for _, tc := range []struct {
			pixels int
			suffix string
		}{{48, "60/" + ids + "#48"}, {256, "300/" + ids + "#256"}, {600, "640/" + ids + "#600"}, {1400, "640/" + ids + "#1400"}} {
			if got := Sized(source, tc.pixels); got != prefix+tc.suffix || string(AppendSizedCoverKey(nil, source, tc.pixels)) != got {
				t.Fatalf("%s at %d: %s", supplied, tc.pixels, got)
			}
		}
	}
	for _, source := range []string{prefix + "60/" + ids + "?opaque=true", prefix + "60/" + ids + "/custom", prefix + "80/" + ids, "https://other.invalid/60/" + ids} {
		if got := Sized(source, 600); got != source+"#600" {
			t.Fatalf("rewrote unknown source %q", source)
		}
	}
}
