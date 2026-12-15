// `bidfind sync` fetches the live LaPAC open-solicitations listing
// (the state hub — most Louisiana state, parish, city, and university
// bids post there), parses the results table, and appends genuinely
// new solicitations to the live data file as status "target". It never
// submits anything, never changes an existing entry, and on any fetch
// failure it exits non-zero and changes nothing. Rows whose open
// date/time has already passed are skipped, not added.
//
// The fetch is retried up to 3 attempts (backoff 2s, then 5s). A
// persistent failure is recorded in sync-state.json and appended to
// sync.log; a success is logged the same way. Sync never silently
// falls back to sample data on a live failure.
//
// Sync only runs against a live data file: BIDFIND_DATA must point at
// a writable JSON file in the ops bids shape (for example the agency's
// live bids file, or a fresh file created with `echo '[]' > file`).
// It never overwrites the bundled sample data in data/bids.json —
// sample data is the offline fallback, not a live pipeline.
//
// `bidfind sync-status` reports the last sync run from the
// sync-state.json sitting next to the live data file.
//
// LaPAC has no public API, so this is HTML parsing with
// golang.org/x/net/html (the standard library has no HTML parser).
// One polite request per run, with a normal browser User-Agent — the
// same URL and User-Agent as the agency's internal ops tool.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/net/html"
)

const lapacURL = "https://wwwcfprd.doa.louisiana.gov/osp/lapac/srchopen.cfm?comparedate=O&datestart=&keywordscheck=all&catno=all&deptno=all&keywords=&dateend=&order=descending&sort=opendate"

const lapacUserAgent = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36"

// maxLaPACBody caps how much of the listing page we will read (10 MB;
// the live page is ~200 KB).
const maxLaPACBody = 10 << 20

// SyncState records one `bidfind sync` run. Error/LastAttempt record
// the most recent failed run (empty on success); LastSync is only
// updated by a successful run, so a failure never pretends the data
// is fresh.
type SyncState struct {
	LastSync    string   `json:"lastSync"`
	Source      string   `json:"source"`
	Fetched     int      `json:"fetched"`
	Added       int      `json:"added"`
	Skipped     int      `json:"skipped"`
	Stale       int      `json:"stale"`
	NewIDs      []string `json:"newIds"`
	Error       string   `json:"error,omitempty"`
	LastAttempt string   `json:"lastAttempt,omitempty"`
}

// lapacRow is one solicitation row from the LaPAC results table.
type lapacRow struct {
	ID        string
	Title     string
	Due       time.Time
	Defaulted bool // true when the listing gave a date with no time
}

// cleanDescription strips the " Original: <bid id>" trailer LaPAC
// appends to every description (and any " Attachments: ..." trailer).
func cleanDescription(s string) string {
	if i := strings.Index(s, " Original:"); i >= 0 {
		s = s[:i]
	}
	if i := strings.Index(s, " Attachments:"); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSpace(s)
}

// parseLaPACDate parses LaPAC open dates like "03/08/2027 2:00:00 PM CT".
// A bare date ("03/08/2027") defaults to 10:00 AM CT and reports
// defaulted=true so the caller can flag it in the note.
func parseLaPACDate(s string) (time.Time, bool, error) {
	loc, err := time.LoadLocation("America/Chicago")
	if err != nil {
		return time.Time{}, false, err
	}
	s = strings.TrimSpace(s)
	s = strings.TrimSuffix(s, " CT")
	if t, err := time.ParseInLocation("01/02/2006 3:04:05 PM", s, loc); err == nil {
		return t, false, nil
	}
	if t, err := time.ParseInLocation("01/02/2006", s, loc); err == nil {
		return time.Date(t.Year(), t.Month(), t.Day(), 10, 0, 0, 0, loc), true, nil
	}
	return time.Time{}, false, fmt.Errorf("unparseable LaPAC date %q", s)
}

// cellText returns the concatenated text of n and its descendants.
func cellText(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.TextNode {
			b.WriteString(node.Data)
		}
		for c := node.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return strings.Join(strings.Fields(b.String()), " ")
}

func isElement(n *html.Node, tag string) bool {
	return n != nil && n.Type == html.ElementNode && n.Data == tag
}

// rowsOfTable returns the <tr> elements of table in document order.
// The HTML parser wraps rows in <tbody> (and sometimes <thead>), so
// rows are collected by walking descendants, skipping nested tables.
func rowsOfTable(table *html.Node) []*html.Node {
	var rows []*html.Node
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if isElement(c, "table") {
				continue // nested table: not this table's rows
			}
			if isElement(c, "tr") {
				rows = append(rows, c)
			}
			walk(c)
		}
	}
	walk(table)
	return rows
}

// findResultsTable returns the first <table> whose header row contains
// a cell reading "Bid Number".
func findResultsTable(doc *html.Node) *html.Node {
	var found *html.Node
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if found != nil {
			return
		}
		if isElement(n, "table") {
			if rows := rowsOfTable(n); len(rows) > 0 {
				for c := rows[0].FirstChild; c != nil; c = c.NextSibling {
					if (isElement(c, "th") || isElement(c, "td")) && cellText(c) == "Bid Number" {
						found = n
						return
					}
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	return found
}

// parseLaPACRows parses the open-solicitations table from r. Rows with
// fewer than 5 cells are addendum rows nested under a bid and are
// skipped, not counted. failed counts rows that looked like
// solicitations but could not be parsed (empty id or bad date).
func parseLaPACRows(r io.Reader) ([]lapacRow, int, error) {
	doc, err := html.Parse(r)
	if err != nil {
		return nil, 0, fmt.Errorf("parse LaPAC page: %w", err)
	}
	table := findResultsTable(doc)
	if table == nil {
		return nil, 0, fmt.Errorf("LaPAC results table not found (page layout may have changed)")
	}
	var rows []lapacRow
	failed := 0
	for _, tr := range rowsOfTable(table) {
		var cells []string
		for c := tr.FirstChild; c != nil; c = c.NextSibling {
			if isElement(c, "td") || isElement(c, "th") {
				cells = append(cells, cellText(c))
			}
		}
		if len(cells) == 0 || cells[0] == "Bid Number" {
			continue // header row
		}
		if len(cells) != 5 {
			continue // addendum row (2 cells) — belongs to the bid above
		}
		id := strings.TrimSpace(cells[0])
		if id == "" {
			failed++
			continue
		}
		due, defaulted, err := parseLaPACDate(cells[3])
		if err != nil {
			failed++
			continue
		}
		rows = append(rows, lapacRow{
			ID:        id,
			Title:     cleanDescription(cells[1]),
			Due:       due,
			Defaulted: defaulted,
		})
	}
	return rows, failed, nil
}

func fetchLaPACLive() ([]lapacRow, int, error) {
	client := &http.Client{Timeout: 30 * time.Second}
	req, err := http.NewRequest("GET", lapacURL, nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("User-Agent", lapacUserAgent)
	resp, err := client.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("fetch LaPAC: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, 0, fmt.Errorf("fetch LaPAC: unexpected status %s", resp.Status)
	}
	return parseLaPACRows(io.LimitReader(resp.Body, maxLaPACBody))
}

// lapacFetcher is the fetch used by cmdSync; tests replace it so the
// live network is never needed for the merge logic.
var lapacFetcher = fetchLaPACLive

// writeJSONAtomic writes v as indented JSON (one-space indent, literal
// & and >, no trailing newline — matching the live bids file style)
// via temp file + rename, so a failed write never leaves a
// half-written data file.
func writeJSONAtomic(path string, v any) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", " ")
	if err := enc.Encode(v); err != nil {
		return err
	}
	raw := bytes.TrimSuffix(buf.Bytes(), []byte("\n"))
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".bidfind-tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return err
	}
	if err := os.Chmod(tmpName, 0644); err != nil {
		os.Remove(tmpName)
		return err
	}
	return os.Rename(tmpName, path)
}

// mergeLaPACRows folds freshly fetched rows into bids: genuinely new,
// not-yet-due solicitations become status "target" entries; rows
// already known are skipped, rows whose open date has passed are
// stale, and duplicate rows in one fetch count once. It returns the
// merged list, the added entries, and the skip/stale counts.
func mergeLaPACRows(bids []Bid, rows []lapacRow, today time.Time) ([]Bid, []Bid, int, int) {
	known := make(map[string]bool, len(bids))
	for _, b := range bids {
		known[b.ID] = true
	}
	seen := make(map[string]bool, len(rows))
	var added []Bid
	skipped, stale := 0, 0
	for _, r := range rows {
		if seen[r.ID] {
			continue
		}
		seen[r.ID] = true
		if r.Due.Before(today) {
			stale++
			continue
		}
		if known[r.ID] {
			skipped++
			continue
		}
		note := fmt.Sprintf("Found by bidfind sync %s via LaPAC; [LIST] — bid doc not read, needs screening before chasing",
			today.Format("2006-01-02"))
		if r.Defaulted {
			note += " Open time defaulted to 10:00 AM CT — verify in bid doc."
		}
		added = append(added, Bid{
			Agency: "LaPAC",
			Due:    r.Due.Format(time.RFC3339),
			File:   "",
			ID:     r.ID,
			Kind:   "lapac",
			Notes:  note,
			Source: "lapac",
			Status: "target",
			Title:  r.Title,
		})
	}
	return append(bids, added...), added, skipped, stale
}

// syncSleep is time.Sleep by indirection so tests can skip the
// retry backoff without waiting.
var syncSleep = time.Sleep

// syncBackoff is the wait between fetch attempts (2s, then 5s).
var syncBackoff = []time.Duration{2 * time.Second, 5 * time.Second}

// fetchLaPACWithRetry fetches the LaPAC listing, retrying transient
// failures up to 3 attempts in total. It returns the rows, the count
// of unparseable rows, and the last error (non-nil only when all
// attempts failed).
func fetchLaPACWithRetry() ([]lapacRow, int, error) {
	var rows []lapacRow
	var failed int
	var err error
	for attempt := 1; attempt <= 3; attempt++ {
		rows, failed, err = lapacFetcher()
		if err == nil {
			return rows, failed, nil
		}
		if attempt < 3 {
			fmt.Fprintf(os.Stderr, "sync: fetch attempt %d failed: %v — retrying in %s\n", attempt, err, syncBackoff[attempt-1])
			syncSleep(syncBackoff[attempt-1])
		}
	}
	return nil, 0, err
}

// recordSyncFailure records a failed sync run: the failure is written
// into sync-state.json (preserving the last successful sync, so the
// data is not misreported as fresh) and appended to sync.log. The
// data file itself is untouched.
func recordSyncFailure(err error) {
	now := time.Now().Format(time.RFC3339)
	state, _ := readSyncState()
	state.Error = err.Error()
	state.LastAttempt = now
	state.Source = "lapac"
	if werr := writeJSONAtomic(syncStatePath(), state); werr != nil {
		fmt.Fprintf(os.Stderr, "sync warning: write %s: %v\n", syncStatePath(), werr)
	}
	appendSyncLog(fmt.Sprintf("%s sync FAILED attempts=3 error=%q", now, err.Error()))
}

func cmdSync(bids []Bid, today time.Time) int {
	if dataPath() == "" {
		fmt.Fprintln(os.Stderr, "sync needs a live data file: set BIDFIND_DATA to a writable bids JSON file")
		fmt.Fprintln(os.Stderr, "  (or use the default live store: data/live-bids.json next to the bidfind binary)")
		fmt.Fprintln(os.Stderr, "sync never writes to the bundled sample data")
		return 1
	}
	rows, failed, err := fetchLaPACWithRetry()
	if err != nil {
		fmt.Fprintf(os.Stderr, "sync failed after 3 attempts: %v (nothing changed)\n", err)
		recordSyncFailure(err)
		return 1
	}
	merged, added, skipped, stale := mergeLaPACRows(bids, rows, today)
	if len(added) > 0 {
		if err := writeJSONAtomic(dataPath(), merged); err != nil {
			fmt.Fprintf(os.Stderr, "sync failed: write %s: %v (data file unchanged)\n", dataPath(), err)
			return 1
		}
	}
	var newIDs []string
	for _, b := range added {
		newIDs = append(newIDs, b.ID)
	}
	state := SyncState{
		LastSync: time.Now().Format(time.RFC3339),
		Source:   "lapac",
		Fetched:  len(rows),
		Added:    len(added),
		Skipped:  skipped,
		Stale:    stale,
		NewIDs:   newIDs,
	}
	if err := writeJSONAtomic(syncStatePath(), state); err != nil {
		fmt.Fprintf(os.Stderr, "sync warning: write %s: %v\n", syncStatePath(), err)
	}
	appendSyncLog(fmt.Sprintf("%s sync ok fetched=%d added=%d skipped=%d stale=%d", state.LastSync, len(rows), len(added), skipped, stale))
	fmt.Printf("SYNC — LaPAC open solicitations\n")
	fmt.Printf("  data file: %s\n", dataPath())
	fmt.Printf("  fetched: %d  added: %d  skipped (already known): %d  stale (past due): %d\n", len(rows), len(added), skipped, stale)
	if failed > 0 {
		fmt.Printf("  WARNING: %d row(s) failed to parse (empty id or bad date) — see LaPAC page\n", failed)
	}
	if len(newIDs) > 0 {
		fmt.Println("  new targets:")
		for _, id := range newIDs {
			fmt.Printf("    %s\n", id)
		}
	}
	return 0
}

func cmdSyncStatus() int {
	if dataPath() == "" {
		fmt.Fprintln(os.Stderr, "sync-status needs a live data file: set BIDFIND_DATA to the bids JSON file that was synced")
		return 1
	}
	raw, err := os.ReadFile(syncStatePath())
	if err != nil {
		if os.IsNotExist(err) {
			fmt.Fprintln(os.Stderr, "no sync has run yet for this data file — run `bidfind sync` first")
			return 1
		}
		fmt.Fprintf(os.Stderr, "read %s: %v\n", syncStatePath(), err)
		return 1
	}
	var state SyncState
	if err := json.Unmarshal(raw, &state); err != nil {
		fmt.Fprintf(os.Stderr, "parse %s: %v\n", syncStatePath(), err)
		return 1
	}
	fmt.Println("SYNC STATUS — LaPAC")
	fmt.Printf("  data file: %s\n", dataPath())
	fmt.Printf("  last sync: %s\n", state.LastSync)
	fmt.Printf("  fetched: %d  added: %d  skipped: %d  stale: %d\n", state.Fetched, state.Added, state.Skipped, state.Stale)
	if state.Error != "" {
		fmt.Printf("  last attempt failed: %s — %s\n", state.LastAttempt, state.Error)
	}
	if len(state.NewIDs) > 0 {
		fmt.Println("  new ids from last sync:")
		for _, id := range state.NewIDs {
			fmt.Printf("    %s\n", id)
		}
	}
	return 0
}
