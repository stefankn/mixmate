package library

import (
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	"github.com/stefankn/mixmate/internal/store"
)

// stemNames are the files that vocal removal tools write.
var stemNames = map[string]bool{
	"vocals": true, "accompaniment": true, "no_vocals": true, "instrumental": true,
	"drums": true, "bass": true, "other": true, "piano": true, "guitar": true,
}

// withoutStems drops separated parts of a song. Only folders with a file called
// "vocals" count, so an ordinary song called "Bass" is kept.
func withoutStems(files []store.File) []store.File {
	name := func(f store.File) string {
		base := filepath.Base(f.Path)
		return strings.ToLower(strings.TrimSuffix(base, filepath.Ext(base)))
	}
	separated := map[string]bool{}
	for _, f := range files {
		if name(f) == "vocals" {
			separated[filepath.Dir(f.Path)] = true
		}
	}
	var out []store.File
	for _, f := range files {
		if !(separated[filepath.Dir(f.Path)] && stemNames[name(f)]) {
			out = append(out, f)
		}
	}
	return out
}

var (
	brackets    = regexp.MustCompile(`\([^)]*\)|\[[^\]]*\]`)
	trackNumber = regexp.MustCompile(`^\d+\.?$`)
)

// Names returns the artist and title to show. Without tags they come from a
// file name such as "01 - Cher - Believe (Album Version)".
func Names(t store.Track) (artist, title string) {
	if t.Artist != "" {
		return t.Artist, t.Title
	}
	parts := strings.Split(t.Title, " - ")
	for len(parts) > 1 && trackNumber.MatchString(strings.TrimSpace(parts[0])) {
		parts = parts[1:]
	}
	if len(parts) == 1 {
		return "", parts[0]
	}
	return parts[0], parts[len(parts)-1]
}

var partial = regexp.MustCompile(`(?i)instrumental|a ?cappell?a|no lead`)

// Partial reports whether the title says that a part of the song is missing, as
// in an instrumental.
func Partial(t store.Track) bool { return partial.MatchString(t.Title) }

// Songs numbers the tracks so that versions of one song, such as a radio edit
// and an instrumental, share a number. Numbers start at 1.
func Songs(tracks []store.Track) []int {
	type song struct {
		title   string
		artists map[string]bool
	}
	var songs []song
	out := make([]int, len(tracks))
	for i, t := range tracks {
		artist, title := Names(t)
		s := song{strings.Join(words(brackets.ReplaceAllString(title, " ")), " "), map[string]bool{}}
		if s.title == "" { // the whole title is in brackets
			s.title = strings.Join(words(title), " ")
		}
		for _, w := range words(artist) {
			if w != "the" && w != "feat" && w != "and" {
				s.artists[w] = true
			}
		}
		for j, other := range songs {
			if other.title == s.title && overlap(other.artists, s.artists) {
				out[i] = j + 1
				break
			}
		}
		if out[i] == 0 {
			songs = append(songs, s)
			out[i] = len(songs)
		}
	}
	return out
}

func words(s string) []string {
	s = strings.NewReplacer("'", "", "’", "").Replace(strings.ToLower(s))
	return strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

// overlap reports whether two artists share a word. An unknown artist matches
// only another unknown one, because many songs share a title.
func overlap(a, b map[string]bool) bool {
	for w := range a {
		if b[w] {
			return true
		}
	}
	return len(a) == 0 && len(b) == 0
}
