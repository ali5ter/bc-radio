package tui

import (
	"strconv"
	"strings"

	"charm.land/bubbletea/v2"
	"github.com/ali5ter/bc-radio/internal/contract"
)

// The library screen's search (issue #25): one query matches across
// artists, albums and tracks of the radio's flat index — every track of
// every followed band, which the walk builds at launch — so the search
// sees the whole collection without fetching a page per artist. The
// index's tracks are self-sufficient (they carry their host, album and
// stream routing), so a result can queue or navigate straight from the
// match.

// searchKind is the level a result matched at.
type searchKind int

const (
	searchArtist searchKind = iota
	searchAlbum
	searchTrack
)

// searchResult is one result row, carrying everything its activation
// needs: an artist to navigate to, an album to queue (plus the artist
// that serves its fetch), or a track to queue.
type searchResult struct {
	kind   searchKind
	artist contract.Artist
	album  contract.Album
	track  contract.Track
	label  string
}

// maxSearchResults caps one query's list: the index holds thousands of
// tracks and a wall of near-identical rows helps nobody. The tiers are
// ranked artist → album → track, so the cap trims tracks first.
const maxSearchResults = 300

// searchState is the library screen's search mode: the prompt, the live
// results, and the selection in them.
type searchState struct {
	on      bool
	query   string
	results []searchResult
	sel     int
	scroll  int
}

// reset leaves search mode and drops the query.
func (s *searchState) reset() {
	*s = searchState{}
}

// refresh rebuilds the results for the current query, resetting the
// selection: every keystroke is a new list, and a selection carried over
// from the previous one would land on an unrelated row.
func (s *searchState) refresh(index []contract.Track) {
	s.results = runSearch(index, s.query)
	s.sel = 0
	s.scroll = 0
}

// move shifts the selection by dy rows, clamped, keeping it inside the
// viewport (the same arithmetic the browser columns use).
func (s *searchState) move(dy, viewH int) {
	n := len(s.results)
	if n == 0 {
		return
	}
	i := s.sel + dy
	if i < 0 {
		i = 0
	}
	if i >= n {
		i = n - 1
	}
	s.sel = i
	if viewH >= 1 {
		if i < s.scroll {
			s.scroll = i
		}
		if i >= s.scroll+viewH {
			s.scroll = i - viewH + 1
		}
	}
}

// searchArtistOf rebuilds the serving artist from an index track. The
// track's Subdomain carries the release's canonical *host* (the client
// stamps it there for stream fetches), which is exactly what the
// contract's CustomDomain field means to artistHost — verbatim.
func searchArtistOf(t contract.Track) contract.Artist {
	return contract.Artist{BandID: t.BandID, Name: t.BandName, CustomDomain: t.Subdomain}
}

// runSearch matches the query — case-insensitively, as a substring —
// against artist names, then album titles, then track titles, and
// returns the tiers in that order: the band before its releases, the
// release before its tracks. Artists and albums are deduplicated from
// the flat track list; the synthetic singles grouping has no album page
// and matches through its tracks only.
func runSearch(index []contract.Track, query string) []searchResult {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return nil
	}
	var out []searchResult

	seenArtist := make(map[int64]bool)
	for _, t := range index {
		if seenArtist[t.BandID] {
			continue
		}
		seenArtist[t.BandID] = true
		if strings.Contains(strings.ToLower(t.BandName), q) {
			out = append(out, searchResult{
				kind: searchArtist, artist: searchArtistOf(t), label: t.BandName,
			})
		}
	}

	seenAlbum := make(map[string]bool)
	for _, t := range index {
		if t.AlbumSlug == "" {
			continue // a single: no album page, matched as a track below
		}
		key := strconv.FormatInt(t.BandID, 10) + "/" + t.AlbumSlug
		if seenAlbum[key] {
			continue
		}
		seenAlbum[key] = true
		if strings.Contains(strings.ToLower(t.AlbumTitle), q) {
			out = append(out, searchResult{
				kind:   searchAlbum,
				artist: searchArtistOf(t),
				album:  contract.Album{Slug: t.AlbumSlug, Title: t.AlbumTitle, BandID: t.BandID},
				label:  t.BandName + " — " + t.AlbumTitle,
			})
		}
	}

	for _, t := range index {
		if strings.Contains(strings.ToLower(t.Title), q) {
			out = append(out, searchResult{
				kind: searchTrack, track: t, label: t.BandName + " — " + t.Title,
			})
		}
	}

	if len(out) > maxSearchResults {
		out = out[:maxSearchResults]
	}
	return out
}

// openSearch enters the library's search mode. The search runs over the
// radio's flat index, so it needs the index: opening during the walk
// gets a status line instead of an empty promise.
func (a *App) openSearch() {
	if a.indexState != indexReady || len(a.playlist.Index()) == 0 {
		a.statusf("search needs the track index — still building")
		return
	}
	a.search.reset()
	a.search.on = true
}

// handleSearchKey routes keys while the search prompt owns the library
// screen: printable text — space included, which is not play/pause here
// — types into the query, backspace erases, up/down move the selection,
// enter acts on it, and esc closes. ctrl+c stays the emergency exit:
// the terminal runs in raw mode and will never interpret it for us.
func (a *App) handleSearchKey(m tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if m.String() == "ctrl+c" {
		return a, quit()
	}
	if m.Mod&(tea.ModCtrl|tea.ModAlt|tea.ModMeta) != 0 {
		return a, nil // combos belong to the terminal and the multiplexer
	}
	switch m.String() {
	case "esc":
		a.search.reset()
		return a, nil
	case "enter":
		return a, a.activateSearchResult()
	case "up":
		a.search.move(-1, a.browser.viewH)
		return a, nil
	case "down":
		a.search.move(1, a.browser.viewH)
		return a, nil
	case "backspace":
		a.search.query = dropLastRune(a.search.query)
		a.search.refresh(a.playlist.Index())
		return a, nil
	}
	if m.Text != "" {
		a.search.query += m.Text
		a.search.refresh(a.playlist.Index())
	}
	return a, nil
}

// dropLastRune erases one rune of the query (runes, not bytes: a pasted
// or accented query must not break apart mid-character).
func dropLastRune(s string) string {
	r := []rune(s)
	if len(r) == 0 {
		return ""
	}
	return string(r[:len(r)-1])
}

// activateSearchResult acts on the selected row: an artist navigates
// the browser to them (the columns take over, search closes), an album
// queues all of its tracks through the same fetch-and-queue path the
// albums column uses, and a track queues at once — search stays open,
// so several tracks queue in a row without retyping the query.
func (a *App) activateSearchResult() tea.Cmd {
	if a.search.sel >= len(a.search.results) {
		return nil
	}
	r := a.search.results[a.search.sel]
	switch r.kind {
	case searchArtist:
		for i, ar := range a.browser.artists {
			if ar.BandID == r.artist.BandID {
				a.browser.selArtist = i
				a.browser.scrollIntoView(0, i)
				a.browser.focusOn(1)
				a.search.reset()
				// The albums column is not prefetched for a jumped-to
				// artist (the selection moved without walking the artists
				// column), so fetch it directly; its albumsMsg then fills
				// the column and preloads the selected album's tracks as
				// usual.
				return fetchAlbums(a.library, ar)
			}
		}
		// The index and the follow list disagreed — a stale index after
		// an unfollow, or the reverse. Honest notice, no navigation.
		a.statusfWarn("%s is not in the current follow list", clip(r.artist.Name, 30))
	case searchAlbum:
		// The albums column's own queue-all path: the intent is recorded,
		// the fetch runs, and its tracksMsg does the queuing (with the
		// column's status lines and its already-queued skips).
		a.browser.queueAllFor = r.album.Slug
		a.search.reset()
		return fetchAlbumFull(a.library, r.artist, r.album)
	case searchTrack:
		a.queueTrack(r.track)
	}
	return nil
}
