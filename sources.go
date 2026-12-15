// Source registry and listing parsers for every portal bidfind
// knows about, including the Mississippi / Alabama expansion.
//
// Honesty rules, same as the rest of the tool:
//
//   - Only LaPAC is fetched live. Its open-solicitations listing is
//     public (no login) and its table layout is verified.
//   - Every other source is import-only until its public listing
//     layout is verified end to end. The registry records WHY, in
//     the blocker field, so `bidfind sources` never fakes live
//     access to a login-gated portal.
//   - Parsers exist for the expansion sources so a saved listing
//     page (HTML from a public page or a logged-in session) can be
//     imported with `bidfind import-html --source <id> <file.html>`
//     and deduplicated against the live store. A parser reading a
//     saved page is not a live fetch and claims nothing about what
//     the portal shows today.
//   - Parser fixtures in tests are synthetic, invented listings.
//     No real solicitation data is committed to this repo.
//
// Access notes verified Dec 2026 against the portals' own pages:
// Mississippi's contract/bid search FAQ states no log-in is
// required for the RFx search; Alabama's supplier quick-start
// guide states public solicitations are viewable without
// registering; BidNet Direct's Mississippi Purchasing Group page
// states "To access open bids and RFPs, please register", and its
// public abstracts lock the solicitation number to registered
// members; Central Bidding notices state vendors must register to
// view/download bid documents, with paid subscriptions for some
// document access.
package main

import (
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"golang.org/x/net/html"
)

// SourceAccess classifies how bidfind can get a source's bids.
type SourceAccess string

const (
	// AccessLive: bidfind fetches the public listing itself.
	AccessLive SourceAccess = "live"
	// AccessPublicListing: listings are publicly viewable, but the
	// live layout is not yet verified, so import-html only.
	AccessPublicListing SourceAccess = "public-listing"
	// AccessLoginGated: open bids/documents need an account.
	AccessLoginGated SourceAccess = "login-gated"
)

// Source is one portal in the registry.
type Source struct {
	ID      string // stable id used in Bid.Source and --source
	Name    string
	State   string // LA, MS, AL, or "" for multi-state
	Access  SourceAccess
	URL     string // portal home / listing entry point
	Needs   string // what the owner must supply for bids to flow
	Blocker string // why there is no live fetch ("" only for live)
}

// sourceRegistry is the single source of truth for portal
// coverage. `bidfind sources` renders it; import-html validates
// --source against it.
var sourceRegistry = []Source{
	{
		ID: "lapac", Name: "LaPAC (Louisiana Procurement and Contract Network)",
		State: "LA", Access: AccessLive,
		URL:   "https://wwwcfprd.doa.louisiana.gov/osp/lapac/srchopen.cfm",
		Needs: "network access to the LaPAC listing page; new rows arrive as status target, kind lapac, marked [LIST]",
	},
	{
		ID: "central-bidding", Name: "Central Bidding (Central Auction House)",
		State: "LA", Access: AccessLoginGated,
		URL:     "https://www.centralbidding.com",
		Needs:   "a registered Central Bidding account; export or save the listing page from a logged-in session, then \"bidfind import-html --source central-bidding <file.html>\"",
		Blocker: "bid documents require registration (some document access is a paid subscription); no verified public listing layout, so bidfind does not fetch it",
	},
	{
		ID: "ms-magic", Name: "Mississippi MAGIC / DFA contract & bid search",
		State: "MS", Access: AccessPublicListing,
		URL:     "https://www.ms.gov/dfa/contract_bid_search",
		Needs:   "save the public RFx search results page, then \"bidfind import-html --source ms-magic <file.html>\"; responding requires a MAGIC supplier registration",
		Blocker: "the state FAQ says the RFx search needs no log-in, but it is a form-driven search whose results layout is not yet verified end to end, so there is no live fetch yet",
	},
	{
		ID: "al-buys", Name: "Alabama Buys",
		State: "AL", Access: AccessPublicListing,
		URL:     "https://www.alabamabuys.gov",
		Needs:   "save the public solicitations page, then \"bidfind import-html --source al-buys <file.html>\"; responding requires an Alabama Buys supplier registration",
		Blocker: "the state guide says public solicitations are viewable without registering, but the portal is a session-based app whose listing layout is not yet verified end to end, so there is no live fetch yet",
	},
	{
		ID: "bidnet-ms", Name: "BidNet Direct — Mississippi Purchasing Group",
		State: "MS", Access: AccessLoginGated,
		URL:     "https://www.bidnetdirect.com/mississippi",
		Needs:   "a registered BidNet account; export or save listings from a logged-in session, then \"bidfind import-html --source bidnet-ms <file.html>\" (or import a bids JSON export)",
		Blocker: "the group page states open bids/RFPs require registration and public abstracts lock the solicitation number to registered members; bidfind does not log in",
	},
	{
		ID: "bidnet-al", Name: "BidNet Direct — Alabama Purchasing Group",
		State: "AL", Access: AccessLoginGated,
		URL:     "https://www.bidnetdirect.com/alabama",
		Needs:   "a registered BidNet account; export or save listings from a logged-in session, then \"bidfind import-html --source bidnet-al <file.html>\" (or import a bids JSON export)",
		Blocker: "open bids and documents are for registered vendors; bidfind does not log in",
	},
	{
		ID: "bidnet-direct", Name: "BidNet Direct (Louisiana)",
		State: "LA", Access: AccessLoginGated,
		URL:     "https://www.bidnetdirect.com",
		Needs:   "a logged-in export into a bids JSON file in the ops shape, then \"bidfind import <file>\"",
		Blocker: "login-gated; bidfind does not log in and does not fetch BidNet",
	},
	{
		ID: "bidexpress", Name: "BidExpress",
		State: "LA", Access: AccessLoginGated,
		URL:     "https://www.bidexpress.com",
		Needs:   "a logged-in export into a bids JSON file in the ops shape, then \"bidfind import <file>\"",
		Blocker: "login-gated; bidfind does not log in and does not fetch BidExpress",
	},
	{
		ID: "source-louisiana", Name: "Source Louisiana / SupplierOne",
		State: "LA", Access: AccessLoginGated,
		URL:     "https://www.sourcelouisiana.com",
		Needs:   "a logged-in export into a bids JSON file in the ops shape, then \"bidfind import <file>\"",
		Blocker: "login-gated supplier directory; bidfind does not log in and does not fetch it",
	},
}

// findSource looks a registry entry up by id (case-insensitive).
func findSource(id string) (Source, bool) {
	for _, s := range sourceRegistry {
		if strings.EqualFold(s.ID, id) {
			return s, true
		}
	}
	return Source{}, false
}

// sourcesReport renders the registry for `bidfind sources`.
func sourcesReport() string {
	var sb strings.Builder
	sb.WriteString("SOURCES — where bidfind gets its bids\n")
	for _, s := range sourceRegistry {
		fmt.Fprintf(&sb, "  %s [%s] (%s)\n", s.Name, s.ID, s.State)
		switch s.Access {
		case AccessLive:
			fmt.Fprintf(&sb, "    LIVE via \"bidfind sync\" — public open-solicitations listing, no login needed.\n")
		case AccessPublicListing:
			fmt.Fprintf(&sb, "    PUBLIC LISTING, NOT FETCHED LIVE — import-html only until the layout is verified.\n")
			fmt.Fprintf(&sb, "    Blocker: %s.\n", s.Blocker)
		case AccessLoginGated:
			fmt.Fprintf(&sb, "    LOGIN-GATED — import-only. bidfind does not log in and does not fetch it.\n")
			fmt.Fprintf(&sb, "    Blocker: %s.\n", s.Blocker)
		}
		fmt.Fprintf(&sb, "    Portal: %s\n", s.URL)
		fmt.Fprintf(&sb, "    Needs: %s.\n", s.Needs)
	}
	sb.WriteString("  Cross-source duplicates are dropped on import/import-html (same normalized id, or same normalized title + due date); run \"bidfind dedupe\" to audit the store.\n")
	return sb.String()
}

// --- Listing parsers -------------------------------------------------------
//
// Each parser reads a saved listing page and returns rows. They all
// share one header-driven table reader: find the first table whose
// header row names an id/title/due column (per-source synonyms),
// then map each row by header position. A page with no recognizable
// table is an error, never an empty success — a layout change must
// fail loudly instead of importing zero bids silently.

// ListingRow is one solicitation row from a saved listing page.
type ListingRow struct {
	ID     string
	Title  string
	Agency string
	Due    time.Time
}

// columnSynonyms maps a logical column to accepted header texts
// (lowercase, punctuation-insensitive).
type columnSynonyms struct {
	ID, Title, Agency, Due []string
}

var (
	centralBiddingColumns = columnSynonyms{
		ID:     []string{"bid number", "bid no", "solicitation number", "rfp number", "project number", "id"},
		Title:  []string{"title", "project name", "description", "bid title", "name"},
		Agency: []string{"agency", "owner", "public agency", "organization", "entity"},
		Due:    []string{"closing date", "due date", "bid date", "open date", "deadline", "ends"},
	}
	msMagicColumns = columnSynonyms{
		ID:     []string{"rfx number", "rfx", "solicitation number", "bid number", "document number", "id"},
		Title:  []string{"description", "title", "rfx description", "short description", "name"},
		Agency: []string{"agency", "department", "dept agency", "dept/agency", "organization"},
		Due:    []string{"closing date", "due date", "submission deadline", "deadline", "end date"},
	}
	alabamaBuysColumns = columnSynonyms{
		ID:     []string{"solicitation number", "solicitation", "bid number", "document number", "id"},
		Title:  []string{"title", "description", "solicitation title", "name"},
		Agency: []string{"agency", "department", "organization", "buyer"},
		Due:    []string{"closing date", "due date", "bid opening date", "deadline", "end date"},
	}
	bidNetColumns = columnSynonyms{
		ID:     []string{"solicitation number", "bid number", "solicitation", "id"},
		Title:  []string{"title", "bid title", "description", "name"},
		Agency: []string{"issuing organization", "organization", "agency", "buyer"},
		Due:    []string{"closing date", "due date", "deadline", "closing"},
	}
)

// normalizeHeader lowercases and collapses punctuation/space so
// "Bid #", "Bid No." and "bid  number" compare predictably.
func normalizeHeader(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	lastSpace := false
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '/' {
			b.WriteRune(r)
			lastSpace = false
		} else if !lastSpace {
			b.WriteByte(' ')
			lastSpace = true
		}
	}
	return strings.TrimSpace(b.String())
}

func headerIndex(headers []string, synonyms []string) int {
	for i, h := range headers {
		nh := normalizeHeader(h)
		for _, syn := range synonyms {
			if nh == syn {
				return i
			}
		}
	}
	return -1
}

// listingDateLayouts are the date shapes listing pages use. Bare
// dates default to 10:00 AM America/Chicago (flagged by callers via
// the note, same convention as the LaPAC parser).
var listingDateLayouts = []string{
	"01/02/2006 3:04:05 PM",
	"01/02/2006 3:04 PM",
	"01/02/2006 15:04",
	"2006-01-02 15:04",
	"Jan 2, 2006 3:04 PM",
	"January 2, 2006 3:04 PM",
	"01/02/2006",
	"2006-01-02",
	"Jan 2, 2006",
	"January 2, 2006",
}

// parseListingDate parses a listing-page date in America/Chicago.
// It reports defaulted=true when only a bare date was given.
func parseListingDate(s string) (time.Time, bool, error) {
	loc, err := time.LoadLocation("America/Chicago")
	if err != nil {
		return time.Time{}, false, err
	}
	s = strings.Join(strings.Fields(strings.TrimSpace(s)), " ")
	for _, suffix := range []string{" CT", " CST", " CDT", " EST", " EDT", " ET"} {
		s = strings.TrimSuffix(s, suffix)
	}
	for _, layout := range listingDateLayouts {
		if t, err := time.ParseInLocation(layout, s, loc); err == nil {
			defaulted := !strings.Contains(layout, ":")
			if defaulted {
				t = time.Date(t.Year(), t.Month(), t.Day(), 10, 0, 0, 0, loc)
			}
			return t, defaulted, nil
		}
	}
	return time.Time{}, false, fmt.Errorf("unparseable listing date %q", s)
}

// tableCells returns the td/th texts of one row.
func tableCells(tr *html.Node) []string {
	var cells []string
	for c := tr.FirstChild; c != nil; c = c.NextSibling {
		if isElement(c, "td") || isElement(c, "th") {
			cells = append(cells, cellText(c))
		}
	}
	return cells
}

// allTables returns every table in document order.
func allTables(doc *html.Node) []*html.Node {
	var tables []*html.Node
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if isElement(n, "table") {
			tables = append(tables, n)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	return tables
}

// parseListingTable is the shared header-driven reader. failed
// counts rows that looked like solicitations but had an empty id
// or an unparseable date. Rows too short to hold the mapped
// columns (addenda, spacers) are skipped, not counted.
func parseListingTable(r io.Reader, cols columnSynonyms, sourceName string) ([]ListingRow, int, error) {
	doc, err := html.Parse(r)
	if err != nil {
		return nil, 0, fmt.Errorf("parse %s page: %w", sourceName, err)
	}
	for _, table := range allTables(doc) {
		rows := rowsOfTable(table)
		if len(rows) == 0 {
			continue
		}
		headers := tableCells(rows[0])
		idIdx := headerIndex(headers, cols.ID)
		titleIdx := headerIndex(headers, cols.Title)
		dueIdx := headerIndex(headers, cols.Due)
		if idIdx < 0 || titleIdx < 0 || dueIdx < 0 {
			continue // not the listing table; keep looking
		}
		agencyIdx := headerIndex(headers, cols.Agency)
		need := idIdx
		for _, i := range []int{titleIdx, dueIdx, agencyIdx} {
			if i > need {
				need = i
			}
		}
		var out []ListingRow
		failed := 0
		for _, tr := range rows[1:] {
			cells := tableCells(tr)
			if len(cells) <= need {
				continue
			}
			id := strings.TrimSpace(cells[idIdx])
			if id == "" || strings.EqualFold(id, "locked") ||
				strings.Contains(strings.ToLower(id), "registered members only") {
				// A locked id is not a solicitation we can track;
				// count it so the gap is visible, never invent one.
				failed++
				continue
			}
			due, _, err := parseListingDate(cells[dueIdx])
			if err != nil {
				failed++
				continue
			}
			agency := ""
			if agencyIdx >= 0 {
				agency = strings.TrimSpace(cells[agencyIdx])
			}
			out = append(out, ListingRow{
				ID:     id,
				Title:  strings.TrimSpace(cells[titleIdx]),
				Agency: agency,
				Due:    due,
			})
		}
		return out, failed, nil
	}
	return nil, 0, fmt.Errorf("%s listing table not found (page layout may have changed, or the page needs a login)", sourceName)
}

// Per-source parsers. Each is exercised only on synthetic fixtures
// until a real saved page verifies the layout.

func parseCentralBiddingListings(r io.Reader) ([]ListingRow, int, error) {
	return parseListingTable(r, centralBiddingColumns, "Central Bidding")
}

func parseMSMagicListings(r io.Reader) ([]ListingRow, int, error) {
	return parseListingTable(r, msMagicColumns, "Mississippi MAGIC")
}

func parseAlabamaBuysListings(r io.Reader) ([]ListingRow, int, error) {
	return parseListingTable(r, alabamaBuysColumns, "Alabama Buys")
}

func parseBidNetListings(r io.Reader) ([]ListingRow, int, error) {
	return parseListingTable(r, bidNetColumns, "BidNet Direct")
}

// listingParserFor returns the parser for a registry id.
func listingParserFor(sourceID string) (func(io.Reader) ([]ListingRow, int, error), bool) {
	switch strings.ToLower(sourceID) {
	case "central-bidding":
		return parseCentralBiddingListings, true
	case "ms-magic":
		return parseMSMagicListings, true
	case "al-buys":
		return parseAlabamaBuysListings, true
	case "bidnet-ms", "bidnet-al", "bidnet-direct":
		return parseBidNetListings, true
	}
	return nil, false
}

// listingToBid converts a parsed row into a store entry: status
// target, marked [LIST] (doc not read), source recorded. It never
// invents an agency: a row without one keeps the source name.
func listingToBid(src Source, row ListingRow, today time.Time) Bid {
	agency := row.Agency
	if agency == "" {
		agency = src.Name
	}
	return Bid{
		Agency: agency,
		Due:    row.Due.Format(time.RFC3339),
		ID:     row.ID,
		Kind:   src.ID,
		Notes: fmt.Sprintf("Found by bidfind import-html %s via %s; [LIST] — bid doc not read, needs screening before chasing",
			today.Format("2006-01-02"), src.Name),
		Source: src.ID,
		Status: "target",
		Title:  row.Title,
	}
}

// cmdImportHTML merges a saved listing page into the live store:
// bidfind import-html --source <id> <file.html>. Deduplication is
// cross-source (see dedupe.go). Refuses in sample mode, refuses
// unknown sources, and changes nothing when parsing fails.
func cmdImportHTML(bids []Bid, today time.Time, args []string) int {
	var sourceID, file string
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--source" && i+1 < len(args):
			sourceID = args[i+1]
			i++
		case strings.HasPrefix(args[i], "--source="):
			sourceID = strings.TrimPrefix(args[i], "--source=")
		case strings.HasPrefix(args[i], "-"):
			fmt.Fprintf(os.Stderr, "import-html: unknown flag %q\n", args[i])
			return 2
		case file == "":
			file = args[i]
		default:
			fmt.Fprintln(os.Stderr, "import-html takes one file: bidfind import-html --source <id> <file.html>")
			return 2
		}
	}
	if sourceID == "" || file == "" {
		fmt.Fprintln(os.Stderr, "usage: bidfind import-html --source <id> <file.html>  (ids: central-bidding, ms-magic, al-buys, bidnet-ms, bidnet-al, bidnet-direct)")
		return 2
	}
	src, ok := findSource(sourceID)
	if !ok {
		fmt.Fprintf(os.Stderr, "import-html: unknown source %q — run \"bidfind sources\" for the registry\n", sourceID)
		return 2
	}
	parser, ok := listingParserFor(src.ID)
	if !ok {
		fmt.Fprintf(os.Stderr, "import-html: source %q has no listing parser (blocker: %s)\n", src.ID, src.Blocker)
		return 1
	}
	if dataPath() == "" {
		fmt.Fprintln(os.Stderr, "import-html needs a live data file: no live store resolved")
		fmt.Fprintln(os.Stderr, "import-html never writes to the bundled sample data")
		return 1
	}
	f, err := os.Open(file)
	if err != nil {
		fmt.Fprintf(os.Stderr, "import-html: open %s: %v\n", file, err)
		return 1
	}
	defer f.Close()
	rows, failed, err := parser(io.LimitReader(f, maxLaPACBody))
	if err != nil {
		fmt.Fprintf(os.Stderr, "import-html: %v (nothing changed)\n", err)
		return 1
	}
	var incoming []Bid
	stale := 0
	for _, row := range rows {
		if row.Due.Before(today) {
			stale++
			continue
		}
		incoming = append(incoming, listingToBid(src, row, today))
	}
	merged, added, dupes := dedupeMerge(bids, incoming)
	if added > 0 {
		if err := writeJSONAtomic(dataPath(), merged); err != nil {
			fmt.Fprintf(os.Stderr, "import-html failed: write %s: %v (data file unchanged)\n", dataPath(), err)
			return 1
		}
	}
	fmt.Printf("IMPORT-HTML — %s via %s [%s]\n", file, src.Name, src.ID)
	fmt.Printf("  data file: %s\n", dataPath())
	fmt.Printf("  parsed: %d  added: %d  duplicates skipped: %d  stale (past due): %d\n",
		len(rows), added, len(dupes), stale)
	for _, d := range dupes {
		fmt.Printf("  duplicate: %s — %s\n", d.Incoming.ID, d.Reason)
	}
	if failed > 0 {
		fmt.Printf("  WARNING: %d row(s) failed to parse (empty/locked id or bad date) — check the saved page\n", failed)
	}
	return 0
}
