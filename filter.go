// Search and filter over the bids in use (live data file when
// BIDFIND_DATA is set, bundled sample data otherwise).
//
// `bidfind search` is a plain case-insensitive substring search: every
// word must appear somewhere in the id, title, agency, kind, or notes.
// `bidfind filter` narrows by status, due window, agency, and query.
// Neither command touches the network.
package main

import (
	"fmt"
	"os"
	"strings"
	"time"
)

// Filters narrows a bid list. Empty fields mean "no restriction".
// Statuses and Agencies are OR lists; Days limits to bids due within
// that many days (undated bids never match when Days >= 0); Query words
// must all match (AND).
type Filters struct {
	Statuses []string
	Days     int
	Agencies []string
	Query    string
	// Spec, when set, keeps only bids with that within-spec
	// verdict: "chase", "watch", or "no-go" (see spec.go).
	Spec string
}

// splitList splits a comma-separated flag value; empty means unset.
func splitList(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func containsFold(haystack, needle string) bool {
	return strings.Contains(strings.ToLower(haystack), strings.ToLower(needle))
}

func bidHaystack(b Bid) string {
	return strings.Join([]string{b.ID, b.Title, b.Agency, b.Kind, b.Notes}, " ")
}

// matches reports whether b passes f (checked against today).
func (f Filters) matches(b Bid, today time.Time) bool {
	if len(f.Statuses) > 0 {
		ok := false
		for _, s := range f.Statuses {
			if strings.EqualFold(b.Status, s) {
				ok = true
				break
			}
		}
		if !ok {
			return false
		}
	}
	if f.Days >= 0 {
		n := b.daysLeft(today)
		if n < 0 || n > f.Days {
			return false
		}
	}
	if len(f.Agencies) > 0 {
		ok := false
		for _, a := range f.Agencies {
			if a != "" && containsFold(b.Agency, a) {
				ok = true
				break
			}
		}
		if !ok {
			return false
		}
	}
	if f.Spec != "" {
		want := map[string]SpecVerdict{
			"chase": VerdictChase, "watch": VerdictWatch, "no-go": VerdictNoGo,
		}[strings.ToLower(f.Spec)]
		if want == "" || specVerdict(b) != want {
			return false
		}
	}
	if f.Query != "" {
		hay := bidHaystack(b)
		for _, w := range strings.Fields(f.Query) {
			if !containsFold(hay, w) {
				return false
			}
		}
	}
	return true
}

func printBidLine(b Bid, today time.Time) {
	fmt.Printf("[%-13s] %-26s %s — %s\n", b.Status, b.fmtDue(today), b.ID, b.Title)
}

// cmdSearch prints bids where every word appears in the haystack,
// soonest due first.
func cmdSearch(bids []Bid, today time.Time, words []string) int {
	if len(words) == 0 {
		fmt.Fprintln(os.Stderr, "search needs at least one word")
		return 2
	}
	var hits []Bid
	for _, b := range bids {
		hay := bidHaystack(b)
		ok := true
		for _, w := range words {
			if !containsFold(hay, w) {
				ok = false
				break
			}
		}
		if ok {
			hits = append(hits, b)
		}
	}
	sortByDue(hits)
	fmt.Printf("SEARCH — %q (%d)\n", strings.Join(words, " "), len(hits))
	printDataSource(len(bids))
	for _, b := range hits {
		printBidLine(b, today)
	}
	return 0
}

// cmdFilter prints bids passing f, soonest due first.
func cmdFilter(bids []Bid, today time.Time, f Filters) {
	var hits []Bid
	for _, b := range bids {
		if f.matches(b, today) {
			hits = append(hits, b)
		}
	}
	sortByDue(hits)
	daysStr := "any"
	if f.Days >= 0 {
		daysStr = fmt.Sprintf("<=%d", f.Days)
	}
	fmt.Printf("FILTER — statuses=%s days=%s agencies=%s query=%q spec=%s (%d)\n",
		strings.Join(f.Statuses, ","), daysStr,
		strings.Join(f.Agencies, ","), f.Query, f.Spec, len(hits))
	printDataSource(len(bids))
	for _, b := range hits {
		printBidLine(b, today)
	}
}
