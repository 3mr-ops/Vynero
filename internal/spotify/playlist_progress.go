package spotify

import (
	"context"
	"fmt"
	"slices"
	"strings"
)

// PlaylistDetailProgress publishes the initial metadata promptly and then fills
// the playlist in order. Only the returned result is complete. Cancellation is
// checked before and after each request; an already-running request may finish.
func PlaylistDetailProgress(ctx context.Context, uri string, publish func(*Playlist)) (*Playlist, error) {
	if uri == LikedURI {
		return likedSongsProgress(ctx, libraryPage, publish)
	}
	if !strings.HasPrefix(uri, "spotify:playlist:") {
		return nil, fmt.Errorf("not a playlist: %s", uri)
	}
	return playlistProgress(ctx, uri, playlistPage, publish)
}

func publishPlaylistPage(p *Playlist, publish func(*Playlist)) {
	if publish != nil {
		snap := *p
		snap.Tracks = slices.Clone(p.Tracks)
		publish(&snap)
	}
}

func playlistProgress(ctx context.Context, uri string, load func(string, int, int) (*pagedPlaylist, error), publish func(*Playlist)) (*Playlist, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// A compact player displays at most several rows. Retrieve a small first
	// page instead of waiting for a full 100-item response; bulk pages follow.
	p, err := load(uri, 0, 25)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if p == nil || p.ID != uri {
		return nil, ErrNotFound
	}
	for p.fetched < p.TrackCount {
		publishPlaylistPage(&p.Playlist, publish)
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		more, err := load(uri, p.fetched, 100)
		if err != nil {
			return nil, err
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if more == nil || more.ID != uri {
			return nil, ErrNotFound
		}
		// If a playlist was edited concurrently its new total may shrink.
		p.TrackCount = more.TrackCount
		if more.fetched == 0 {
			if p.fetched < p.TrackCount {
				return nil, fmt.Errorf("playlist page incomplete")
			}
			break
		}
		p.Tracks = append(p.Tracks, more.Tracks...)
		p.fetched += more.fetched
	}
	return &p.Playlist, nil
}

func likedSongsProgress(ctx context.Context, load func(int, int) ([]libraryTrack, error), publish func(*Playlist)) (*Playlist, error) {
	p := &Playlist{ID: LikedURI, Name: likedName}
	for offset := 0; ; {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		items, err := load(offset, 50)
		if err != nil {
			return nil, err
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		ts := make([]*gqlTrack, len(items))
		for i, it := range items {
			ts[i] = it.Track.Data
			if ts[i] != nil && ts[i].URI == "" {
				ts[i].URI = it.Track.URI
			}
		}
		p.Tracks = append(p.Tracks, tracks(ts, nil)...)
		offset += len(items)
		if len(items) < 50 {
			p.TrackCount = len(p.Tracks)
			return p, nil
		}
		// The library endpoint does not supply a total; don't invent one.
		publishPlaylistPage(p, publish)
	}
}
