package tui

import (
	"testing"
	"time"

	"charm.land/bubbletea/v2"
	"github.com/ali5ter/bc-radio/internal/contract"
)

// searchIndex is a small flat index for the search tests: two bands, two
// albums plus the singles grouping, and tracks whose names overlap enough
// to exercise the tiers and the dedup.
func searchIndex() []contract.Track {
	kg := "kg.bandcamp.com"
	return []contract.Track{
		{ID: "t1", Title: "Rattlesnake", Number: 1, BandID: 1, BandName: "King Gizzard & The Lizard Wizard", AlbumID: 11, AlbumSlug: "infest-the-rats-nest", AlbumTitle: "Infest the Rats' Nest", Subdomain: kg},
		{ID: "t2", Title: "Planet B", Number: 2, BandID: 1, BandName: "King Gizzard & The Lizard Wizard", AlbumID: 11, AlbumSlug: "infest-the-rats-nest", AlbumTitle: "Infest the Rats' Nest", Subdomain: kg},
		{ID: "t3", Title: "Mars for the Rich", Number: 1, BandID: 1, BandName: "King Gizzard & The Lizard Wizard", AlbumID: 12, AlbumSlug: "fishing-for-fishies", AlbumTitle: "Fishing for Fishies", Subdomain: kg},
		{ID: "t4", Title: "Theia", Number: 1, BandID: 2, BandName: "Glass Beams", AlbumID: 21, AlbumSlug: "mahal", AlbumTitle: "Mahal", Subdomain: "glassbeams.bandcamp.com"},
		// A singles-grouping track: no AlbumSlug, a TrackSlug instead.
		{ID: "t5", Title: "Lonely Cosmos", Number: 1, BandID: 1, BandName: "King Gizzard & The Lizard Wizard", AlbumTitle: "singles", TrackSlug: "lonely-cosmos", Subdomain: kg},
	}
}

// newSearchApp is a library-screen app whose radio index is ready: the
// state the search prompt needs to open.
func newSearchApp(t *testing.T) *App {
	t.Helper()
	app, _, _ := newTestApp()
	app.screen = screenLibrary
	app.indexState = indexReady
	app.playlist.SetIndex(searchIndex())
	return app
}

// typeQuery presses the runes of s one key at a time.
func typeQuery(t *testing.T, app *App, s string) {
	t.Helper()
	for _, r := range s {
		press(t, app, tea.KeyPressMsg{Text: string(r)})
	}
}

// The tiers rank artist → album → track, matches are case-insensitive
// substrings, and an artist or album matched through many tracks appears
// once.
func TestRunSearchTiers(t *testing.T) {
	res := runSearch(searchIndex(), "THE")
	if len(res) == 0 {
		t.Fatal("no results for a query three tiers can match")
	}
	if res[0].kind != searchArtist || res[0].artist.BandID != 1 {
		t.Errorf("first result = %+v; want the artist tier first (King Gizzard matches on \"The Lizard\")", res[0])
	}
	seenAlbum, seenTrack := false, false
	for _, r := range res[1:] {
		switch r.kind {
		case searchArtist:
			t.Errorf("artist tier after the first row: %+v (tiers must not interleave)", r)
		case searchAlbum:
			if seenTrack {
				t.Errorf("album tier after the track tier: %+v", r)
			}
			seenAlbum = true
			if r.album.Slug != "infest-the-rats-nest" {
				t.Errorf("album result = %+v; want Infest the Rats' Nest, the one album \"the\" matches", r.album)
			}
		case searchTrack:
			seenTrack = true
		}
	}
	if !seenAlbum || !seenTrack {
		t.Errorf("tiers incomplete: album=%v track=%v (%d results)", seenAlbum, seenTrack, len(res))
	}
}

// An album matched through several of its tracks is one result, and its
// activation carries the serving artist: the track's Subdomain is the
// canonical host, which artistHost takes verbatim as a CustomDomain.
func TestRunSearchAlbumDedup(t *testing.T) {
	res := runSearch(searchIndex(), "infest")
	if len(res) != 1 || res[0].kind != searchAlbum {
		t.Fatalf("results = %+v; want exactly one album (its two tracks must not duplicate it)", res)
	}
	if got := res[0].artist.CustomDomain; got != "kg.bandcamp.com" {
		t.Errorf("serving artist host = %q; want the track's canonical host", got)
	}
	if res[0].album.BandID != 1 || res[0].album.Title != "Infest the Rats' Nest" {
		t.Errorf("album = %+v", res[0].album)
	}
}

// The singles grouping has no album page: it never forms an album-tier
// result, but its tracks match (and queue) like any other.
func TestRunSearchSingles(t *testing.T) {
	if res := runSearch(searchIndex(), "singles"); len(res) != 0 {
		t.Errorf("results = %+v; want none — the grouping's title is not an album", res)
	}
	res := runSearch(searchIndex(), "cosmos")
	if len(res) != 1 || res[0].kind != searchTrack || res[0].track.TrackSlug != "lonely-cosmos" {
		t.Fatalf("results = %+v; want the single's track, TrackSlug intact", res)
	}
}

// An empty (or blank) query is a prompt, not a search: no results.
func TestRunSearchEmpty(t *testing.T) {
	for _, q := range []string{"", "   "} {
		if res := runSearch(searchIndex(), q); res != nil {
			t.Errorf("runSearch(%q) = %d results; want none", q, len(res))
		}
	}
}

// The cap trims the track tier last: artists and albums stay whole.
func TestRunSearchCap(t *testing.T) {
	big := make([]contract.Track, 0, maxSearchResults+100)
	for i := range maxSearchResults + 100 {
		big = append(big, contract.Track{
			ID: string(rune('a'+i%26)) + string(rune(i)), Title: "match me",
			BandID: int64(i), BandName: "band", AlbumSlug: "album", AlbumTitle: "album",
		})
	}
	res := runSearch(big, "match")
	if len(res) != maxSearchResults {
		t.Fatalf("len(results) = %d; want the cap %d", len(res), maxSearchResults)
	}
}

// The library's display orders (issue #25): artists alphabetically,
// case-insensitive and stable; albums newest first, undated releases
// (and the singles grouping) keeping page order after the dated ones.
func TestDisplaySorts(t *testing.T) {
	artists := []contract.Artist{{BandID: 3, Name: "deerhoof"}, {BandID: 1, Name: "Angine de Poitrine"}, {BandID: 2, Name: "angine dupe"}}
	sortArtistsForDisplay(artists)
	if artists[0].Name != "Angine de Poitrine" || artists[1].Name != "angine dupe" || artists[2].Name != "deerhoof" {
		t.Errorf("artists = %v, %v, %v; want case-insensitive alphabetical, stable on ties",
			artists[0].Name, artists[1].Name, artists[2].Name)
	}

	day := 24 * time.Hour
	dated := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	albums := []contract.Album{
		{Slug: "undated-1", Title: "Undated One"},
		{Slug: "old", Title: "Old", ReleaseDate: dated},
		{Slug: "new", Title: "New", ReleaseDate: dated.Add(365 * day)},
		{Slug: "undated-2", Title: "Undated Two"},
		{Slug: "singles", Title: "singles", Single: true},
	}
	sortAlbumsForDisplay(albums)
	got := []string{albums[0].Slug, albums[1].Slug, albums[2].Slug, albums[3].Slug, albums[4].Slug}
	want := []string{"new", "old", "undated-1", "undated-2", "singles"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("albums = %v; want %v (dated newest first, undated in page order, singles last)", got, want)
		}
	}

	// A cold cache (no dates at all) leaves the page order untouched.
	cold := []contract.Album{{Slug: "b"}, {Slug: "a"}, {Slug: "c"}}
	sortAlbumsForDisplay(cold)
	if cold[0].Slug != "b" || cold[1].Slug != "a" || cold[2].Slug != "c" {
		t.Errorf("dateless albums reordered: %v %v %v", cold[0].Slug, cold[1].Slug, cold[2].Slug)
	}
}

// The search needs the radio's index: opening it mid-build says so
// instead of promising an empty list.
func TestSearchNeedsIndex(t *testing.T) {
	app, _, _ := newTestApp()
	app.screen = screenLibrary // indexState stays idle, no index

	press(t, app, tea.KeyPressMsg{Text: "/"})
	if app.search.on {
		t.Fatal("search opened without an index")
	}
	if app.status == "" {
		t.Error("opening without an index must explain itself in the status line")
	}
}

// The prompt's keyboard: typing (space included — it is not play/pause
// here), backspace, esc, and enter on a track result queues the track
// and keeps the prompt open for the next one.
func TestSearchKeyboard(t *testing.T) {
	app := newSearchApp(t)

	press(t, app, tea.KeyPressMsg{Text: "/"})
	if !app.search.on {
		t.Fatal("/ did not open the search prompt")
	}

	typeQuery(t, app, "planet")
	press(t, app, tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	typeQuery(t, app, "b")
	if app.search.query != "planet b" {
		t.Fatalf("query = %q; want \"planet b\" (space types, it does not pause)", app.search.query)
	}
	if len(app.search.results) != 1 || app.search.results[0].track.ID != "t2" {
		t.Fatalf("results = %+v; want the one track \"Planet B\"", app.search.results)
	}

	press(t, app, tea.KeyPressMsg{Code: tea.KeyBackspace})
	if app.search.query != "planet " {
		t.Fatalf("after backspace query = %q; want \"planet \"", app.search.query)
	}
	typeQuery(t, app, "b")

	press(t, app, tea.KeyPressMsg{Code: tea.KeyEnter})
	q := app.playlist.Queue()
	if len(q) != 1 || q[0].ID != "t2" {
		t.Fatalf("queue = %v; want the searched track queued", q)
	}
	if !app.search.on {
		t.Error("queueing a track closed the prompt; several tracks must queue in a row")
	}

	press(t, app, tea.KeyPressMsg{Code: tea.KeyUp}) // a move on one result is a clamped no-op
	press(t, app, tea.KeyPressMsg{Code: tea.KeyEscape})
	if app.search.on || app.search.query != "" {
		t.Errorf("esc left the search on (%q); want it closed and cleared", app.search.query)
	}
}

// Enter on an artist result hands the browser the navigation: the
// selection moves to that artist, focus goes to the albums column, and
// the fetch runs.
func TestSearchArtistNavigate(t *testing.T) {
	app := newSearchApp(t)
	app.browser.artists = []contract.Artist{
		{BandID: 2, Name: "Glass Beams"},
		{BandID: 1, Name: "King Gizzard & The Lizard Wizard"},
	}

	press(t, app, tea.KeyPressMsg{Text: "/"})
	typeQuery(t, app, "gizzard")
	if len(app.search.results) != 1 || app.search.results[0].kind != searchArtist {
		t.Fatalf("results = %+v; want the one artist", app.search.results)
	}
	cmd := press(t, app, tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("navigating to the artist must fetch their albums")
	}
	if app.search.on {
		t.Error("the columns took over; the prompt must close")
	}
	if app.browser.selArtist != 1 || app.browser.focus != 1 {
		t.Errorf("browser = selArtist %d focus %d; want the artist's row and the albums column",
			app.browser.selArtist, app.browser.focus)
	}
}

// Enter on an album result queues the whole album through the albums
// column's own fetch-and-queue path: the intent lands in queueAllFor and
// the tracksMsg consumes it.
func TestSearchAlbumQueueAll(t *testing.T) {
	app := newSearchApp(t)

	press(t, app, tea.KeyPressMsg{Text: "/"})
	typeQuery(t, app, "infest")
	cmd := press(t, app, tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("the album result must fetch the album's tracks")
	}
	if app.browser.queueAllFor != "infest-the-rats-nest" {
		t.Fatalf("queueAllFor = %q; want the album's slug", app.browser.queueAllFor)
	}
	if app.search.on {
		t.Error("the prompt must close once the queue-all is underway")
	}

	// The fetch landing queues every track and clears the intent.
	_, _ = app.Update(tracksMsg{album: contract.Album{
		Slug: "infest-the-rats-nest", Tracks: searchIndex()[:2],
	}, slug: "infest-the-rats-nest"})
	if q := app.playlist.Queue(); len(q) != 2 {
		t.Errorf("queue = %d tracks; want the album's 2", len(q))
	}
	if app.browser.queueAllFor != "" {
		t.Error("the landed fetch left the queue-all intent set")
	}
}

// The index is the search's data: an artist missing from the follow list
// (a stale index) gets an honest notice instead of a dead navigation,
// and the prompt stays open — the user is mid-search, the miss is one
// row of it.
func TestSearchArtistNotInFollows(t *testing.T) {
	app := newSearchApp(t)
	app.browser.artists = []contract.Artist{{BandID: 2, Name: "Glass Beams"}}

	press(t, app, tea.KeyPressMsg{Text: "/"})
	typeQuery(t, app, "gizzard")
	press(t, app, tea.KeyPressMsg{Code: tea.KeyEnter})
	if app.status == "" {
		t.Error("a result the follow list lacks must say so, not fail silently")
	}
	if !app.search.on {
		t.Error("the prompt closed on a miss; the search is still where the user left it")
	}
}
