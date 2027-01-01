package spotify

import (
	"context"
	"errors"
	"fmt"
	"testing"
)

func TestPlaylistProgressFirstPageBeforeBulk(t *testing.T) {
	const id = "spotify:playlist:fixture"
	published := 0
	var first *Playlist
	calls := 0
	p, err := playlistProgress(context.Background(), id, func(_ string, offset, limit int) (*pagedPlaylist, error) {
		calls++
		if calls == 1 && (offset != 0 || limit != 25) {
			t.Fatalf("first page %d/%d", offset, limit)
		}
		if calls == 2 && (offset != 25 || limit != 100 || published != 1) {
			t.Fatalf("bulk began before first page shown: %d/%d published=%d", offset, limit, published)
		}
		n := min(limit, 205-offset)
		tracks := make([]Track, n)
		for i := range tracks {
			tracks[i] = Track{ID: fmt.Sprint(offset + i), Name: "Fixture"}
		}
		return &pagedPlaylist{Playlist: Playlist{ID: id, TrackCount: 205, Tracks: tracks}, fetched: n}, nil
	}, func(p *Playlist) {
		published++
		if first == nil {
			first = p
		}
	})
	if err != nil || p == nil || len(p.Tracks) != 205 || p.TrackCount != 205 || first == nil || len(first.Tracks) != 25 || first.TrackCount != 205 || calls != 3 || published != 2 {
		t.Fatalf("full/first page mismatch: %v calls=%d partial=%d", err, calls, published)
	}
	for i, tr := range p.Tracks {
		if tr.ID != fmt.Sprint(i) {
			t.Fatalf("track order [%d]=%s", i, tr.ID)
		}
	}
}

func TestPlaylistProgressCancelAndFailure(t *testing.T) {
	const id = "spotify:playlist:fixture"
	ctx, cancel := context.WithCancel(context.Background())
	calls := 0
	p, err := playlistProgress(ctx, id, func(_ string, offset, limit int) (*pagedPlaylist, error) {
		calls++
		return &pagedPlaylist{Playlist: Playlist{ID: id, TrackCount: 100, Tracks: make([]Track, 25)}, fetched: 25}, nil
	}, func(*Playlist) { cancel() })
	if p != nil || !errors.Is(err, context.Canceled) || calls != 1 {
		t.Fatalf("cancel after first page: %v calls=%d", err, calls)
	}
	failure := errors.New("fixture page failed")
	p, err = playlistProgress(context.Background(), id, func(_ string, offset, limit int) (*pagedPlaylist, error) {
		if offset > 0 {
			return nil, failure
		}
		return &pagedPlaylist{Playlist: Playlist{ID: id, TrackCount: 100, Tracks: make([]Track, 25)}, fetched: 25}, nil
	}, nil)
	if p != nil || !errors.Is(err, failure) {
		t.Fatalf("partial reported complete: %v", err)
	}
}

func TestLikedSongsProgressUnknownTotal(t *testing.T) {
	var first *Playlist
	p, err := likedSongsProgress(context.Background(), func(offset, limit int) ([]libraryTrack, error) {
		if offset > 0 && first == nil {
			t.Fatal("first liked songs batch not shown")
		}
		n := min(limit, 53-offset)
		items := make([]libraryTrack, n)
		for i := range items {
			items[i].Track.Data = &gqlTrack{URI: fmt.Sprintf("spotify:track:%d", offset+i), Name: "Fixture"}
		}
		return items, nil
	}, func(p *Playlist) { first = p })
	if err != nil || p == nil || len(p.Tracks) != 53 || p.TrackCount != 53 || first == nil || len(first.Tracks) != 50 || first.TrackCount != 0 {
		t.Fatalf("liked songs progress mismatch: %v", err)
	}
}
