package app

import (
	"slices"
	"sort"
	"strings"

	"github.com/egoist/mygo/ui"
	"vinyl/internal/localmeta"
)

// The editor indexes only tags already in Vynero's local library. No
// provider search, filesystem scan or metadata read is needed while typing.
type localTagKind uint8

const (
	noLocalTags localTagKind = iota
	localArtistTags
	localAlbumTags
	localPersonTags
	localGenreTags
	localLabelTags
	localRoleTags
	localTagKindCount
)
const maxLocalTagSuggestions = 6

type localTagEntry struct{ folded, value string }
type localTagIndex [localTagKindCount][]localTagEntry

func localTagField(label string) localTagKind {
	switch label {
	case "Artist", "Featured artist", "Album artist":
		return localArtistTags
	case "Album":
		return localAlbumTags
	case "Name", "Composer", "Lyricist", "Songwriter", "Producer", "Performer":
		return localPersonTags
	case "Genre":
		return localGenreTags
	case "Label":
		return localLabelTags
	case "Role":
		return localRoleTags
	}
	return noLocalTags
}

// Keep punctuation within real names: for example AC/DC and Tyler, The
// Creator. Only the exact delimiter emitted by the local tag reader is
// special in multi-person fields.
const localTagSeparator = " / "

func buildLocalTagIndex(each func(func(localmeta.Details))) *localTagIndex {
	idx := new(localTagIndex)
	var seen [localTagKindCount]map[string]bool
	add := func(kind localTagKind, value string) {
		value = strings.TrimSpace(value)
		if value == "" {
			return
		}
		folded := strings.ToLower(value)
		if seen[kind] == nil {
			seen[kind] = make(map[string]bool)
		}
		if seen[kind][folded] {
			return
		}
		seen[kind][folded] = true
		idx[kind] = append(idx[kind], localTagEntry{folded, value})
	}
	each(func(d localmeta.Details) {
		// A primary/featured name is one atomic entry. Only the legacy
		// album-artist field still represents multiple tags using " / ".
		for _, name := range d.ArtistNames() {
			add(localArtistTags, name)
			add(localPersonTags, name)
		}
		for part := range strings.SplitSeq(d.AlbumArtist, localTagSeparator) {
			add(localArtistTags, part)
			add(localPersonTags, part)
		}
		for _, raw := range []string{d.Composer, d.Lyricist, d.Songwriter, d.Producer, d.Performer} {
			for part := range strings.SplitSeq(raw, localTagSeparator) {
				add(localPersonTags, part)
			}
		}
		for _, c := range d.Credits {
			add(localRoleTags, c.Role)
			add(localPersonTags, c.Name)
		}
		add(localAlbumTags, d.Album)
		add(localGenreTags, d.Genre)
		add(localLabelTags, d.Label)
	})
	for i := range idx {
		entries := idx[i]
		sort.Slice(entries, func(i, j int) bool { return entries[i].folded < entries[j].folded })
	}
	return idx
}

// O(log N + returned matches) for the normal single-tag case. When the
// user is adding a second artist, preserve the names already entered.
func (idx *localTagIndex) matches(kind localTagKind, raw string, limit int) []string {
	if idx == nil || kind == noLocalTags || kind >= localTagKindCount || len(idx[kind]) == 0 {
		return nil
	}
	head, tail := "", raw
	if kind == localArtistTags || kind == localPersonTags {
		if i := strings.LastIndex(raw, localTagSeparator); i >= 0 {
			head, tail = raw[:i+len(localTagSeparator)], raw[i+len(localTagSeparator):]
		}
	}
	query := strings.ToLower(strings.TrimSpace(tail))
	if query == "" {
		return nil
	}
	entries := idx[kind]
	i := sort.Search(len(entries), func(i int) bool { return entries[i].folded >= query })
	var result []string
	for ; i < len(entries) && strings.HasPrefix(entries[i].folded, query) && len(result) < maxLocalTagSuggestions; i++ {
		e := entries[i]
		if e.folded == query {
			continue
		}
		if head != "" {
			exists := false
			for old := range strings.SplitSeq(strings.TrimSuffix(head, localTagSeparator), localTagSeparator) {
				if strings.EqualFold(strings.TrimSpace(old), e.value) {
					exists = true
					break
				}
			}
			if exists {
				continue
			}
		}
		candidate := head + e.value
		if len([]rune(candidate)) > limit {
			continue
		}
		result = append(result, candidate)
	}
	return result
}

// This adapter is the only dependency on the current local library storage.
func (a *app) eachLocalLibraryDetails(visit func(localmeta.Details)) {
	for i := range a.localFiles.songs {
		visit(a.localFiles.songs[i].meta.Details)
	}
}

type localTagQuery struct {
	raw    string
	values []string
}

// A draft must not share live library credit names with its editor.
func editableLocalDetails(d localmeta.Details) localmeta.Details {
	d.FeaturedArtists = slices.Clone(d.FeaturedArtists)
	d.Credits = slices.Clone(d.Credits)
	return d
}

// Autocomplete is free-entry: Enter on unselected text never invents or
// accepts a tag. Suggestions are chosen by click or arrows + Enter.
func (s *localDetailsEdit) tagInput(c *ui.Context, label string, value *string, maxLength int) ui.Element {
	kind := localTagField(label)
	if kind == noLocalTags {
		return ui.TextInput(c, value).MaxLength(maxLength)
	}
	q, ok := s.tagQueries[value]
	if !ok || q.raw != *value {
		// Cap the cache even if many credit rows are added and removed before saving.
		if s.tagQueries == nil || len(s.tagQueries) > 80 {
			s.tagQueries = make(map[*string]localTagQuery)
		}
		q = localTagQuery{*value, s.tags.matches(kind, *value, maxLength)}
		s.tagQueries[value] = q
	}
	return ui.Autocomplete(c, value, q.values).MaxLength(maxLength)
}
