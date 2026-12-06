// `bidfind status` is the daily-driver one-screen overview: data
// source + LIVE/SAMPLE mode, entry count, last sync + freshness,
// counts by status, deadlines in the next 7 days, and priority bids.
// It exits 0 and never changes data. `bidfind sources` states, at
// runtime, which portals bidfind talks to directly and which are
// import-only — it never fakes live access to a login-gated portal.
package main

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// statusReport renders the status screen for bids at today. It is a
// pure function of its inputs (plus the sync state on disk) so tests
// can check the output without running the command.
func statusReport(bids []Bid, today time.Time) string {
	var sb strings.Builder
	mode := "SAMPLE"
	if dataPath() != "" {
		mode = "LIVE"
	}
	fmt.Fprintf(&sb, "STATUS — Copper Consulting Agency bid pipeline\n")
	fmt.Fprintf(&sb, "  Data: %s\n", dataLabel(len(bids)))
	fmt.Fprintf(&sb, "  Mode: %s\n", mode)
	fmt.Fprintf(&sb, "  Entries: %d\n", len(bids))

	// Last sync + freshness.
	if dataPath() == "" {
		fmt.Fprintf(&sb, "  Last sync: n/a (sample data — sync does not run in sample mode)\n")
	} else if last, ok := lastSyncAt(); ok {
		age := today.Sub(last)
		fresh := "fresh"
		if age > staleMaxAge {
			fresh = "STALE"
		}
		fmt.Fprintf(&sb, "  Last sync: %s (%s ago — %s)\n", last.Format(time.RFC3339), age.Round(time.Minute), fresh)
	} else if state, ok := readSyncState(); ok && state.Error != "" {
		fmt.Fprintf(&sb, "  Last sync: never succeeded (last attempt %s failed: %s)\n", state.LastAttempt, state.Error)
	} else {
		fmt.Fprintf(&sb, "  Last sync: never synced\n")
	}

	// Counts by status, alphabetical for determinism.
	counts := map[string]int{}
	for _, b := range bids {
		counts[b.Status]++
	}
	var statuses []string
	for s := range counts {
		statuses = append(statuses, s)
	}
	sort.Strings(statuses)
	var parts []string
	for _, s := range statuses {
		parts = append(parts, fmt.Sprintf("%s: %d", s, counts[s]))
	}
	fmt.Fprintf(&sb, "  By status: %s\n", strings.Join(parts, ", "))

	// Deadlines in the next 7 days (open/target only), soonest first.
	var upcoming []Bid
	for _, b := range bids {
		if b.Status != "open" && b.Status != "target" {
			continue
		}
		n := b.daysLeft(today)
		if n >= 0 && n <= 7 {
			upcoming = append(upcoming, b)
		}
	}
	sortByDue(upcoming)
	fmt.Fprintf(&sb, "  Deadlines — next 7 days (%d):\n", len(upcoming))
	if len(upcoming) == 0 {
		fmt.Fprintf(&sb, "    none\n")
	}
	for _, b := range upcoming {
		fmt.Fprintf(&sb, "    %s (in %dd) %s — %s\n", b.dueDateMust().Format("2006-01-02"), b.daysLeft(today), b.ID, b.Title)
	}

	// Priority-flagged bids, soonest first.
	var prio []Bid
	for _, b := range bids {
		if b.Priority {
			prio = append(prio, b)
		}
	}
	sortByDue(prio)
	fmt.Fprintf(&sb, "  Priority bids (%d):\n", len(prio))
	if len(prio) == 0 {
		fmt.Fprintf(&sb, "    none\n")
	}
	for _, b := range prio {
		fmt.Fprintf(&sb, "    %s — %s [%s]\n", b.ID, b.Title, b.fmtDue(today))
	}
	return sb.String()
}

// dueDateMust returns the due date, or the zero time for undated bids
// (only called for bids already known to be dated).
func (b Bid) dueDateMust() time.Time {
	d, _ := b.dueDate()
	return d
}

// cmdStatus prints the status screen. Always exits 0. The stale
// warning is printed once by main() for every command, so this
// command does not print it a second time.
func cmdStatus(bids []Bid, today time.Time) int {
	fmt.Print(statusReport(bids, today))
	return 0
}

// cmdSources prints the honest portal-coverage table: what bidfind
// fetches live, and what it can only import. It needs no data file.
func cmdSources() int {
	fmt.Print(`SOURCES — where bidfind gets its bids
  LaPAC (Louisiana Procurement and Contract Network)
    LIVE via "bidfind sync" — public open-solicitations listing, no login needed.
    Needs: network access to the LaPAC listing page. New rows arrive as status target, kind lapac, marked [LIST].
  BidNet Direct
    LOGIN-GATED — import-only. bidfind does not log in and does not fetch BidNet.
    Needs: a logged-in export of the bids into a bids JSON file in the ops shape, then "bidfind import <file>".
  BidExpress
    LOGIN-GATED — import-only. bidfind does not log in and does not fetch BidExpress.
    Needs: a logged-in export of the bids into a bids JSON file in the ops shape, then "bidfind import <file>".
  Source Louisiana / SupplierOne
    LOGIN-GATED — import-only. bidfind does not log in and does not fetch it.
    Needs: a logged-in export into a bids JSON file in the ops shape, then "bidfind import <file>".
`)
	return 0
}
