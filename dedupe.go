// Cross-source deduplication.
//
// The same solicitation can arrive from LaPAC sync, a BidNet
// export, and a saved Central Bidding page. Two entries are the
// same bid when either:
//
//   - their normalized ids match (case/punctuation-insensitive, so
//     "3000026868", "3000-026868" and " 3000026868 " collide), or
//   - their normalized title and due calendar date both match
//     (the same work posted under different portal ids).
//
// Title+date matching needs both parts: same title on different
// dates is a rebid or a recurring purchase, not a duplicate, and
// undated bids only dedupe by id. Existing entries are never
// overwritten or merged away — the first copy wins and later
// copies are reported as duplicates with the reason.
//
// `bidfind dedupe` audits the store read-only and lists duplicate
// groups already in it; import and import-html use dedupeMerge so
// new duplicates never land.
package main

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// normalizeID strips everything but letters/digits and uppercases.
func normalizeID(id string) string {
	var b strings.Builder
	for _, r := range id {
		switch {
		case r >= 'a' && r <= 'z':
			b.WriteRune(r - 'a' + 'A')
		case (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
		}
	}
	return b.String()
}

// normalizeTitle lowercases, drops punctuation, and collapses
// whitespace for title comparison.
func normalizeTitle(title string) string {
	var b strings.Builder
	lastSpace := true
	for _, r := range strings.ToLower(title) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			lastSpace = false
		} else if !lastSpace {
			b.WriteByte(' ')
			lastSpace = true
		}
	}
	return strings.TrimSpace(b.String())
}

// titleDateKey is the fuzzy cross-source key, or "" when the bid
// has no due date or no title to match on.
func titleDateKey(b Bid) string {
	d, ok := b.dueDate()
	if !ok {
		return ""
	}
	title := normalizeTitle(b.Title)
	if title == "" {
		return ""
	}
	return title + "|" + d.Format("2006-01-02")
}

// duplicateOf reports whether incoming duplicates an entry in the
// index, and why. The index maps normalized id and title+date key
// to the existing bid that claimed them.
func duplicateOf(incoming Bid, byID, byTitleDate map[string]Bid) (Bid, string, bool) {
	if nid := normalizeID(incoming.ID); nid != "" {
		if existing, ok := byID[nid]; ok {
			return existing, fmt.Sprintf("same normalized id as existing %s", existing.ID), true
		}
	}
	if key := titleDateKey(incoming); key != "" {
		if existing, ok := byTitleDate[key]; ok {
			return existing, fmt.Sprintf("same title + due date as existing %s (%s)", existing.ID, sourceLabel(existing)), true
		}
	}
	return Bid{}, "", false
}

// sourceLabel names where a bid came from for duplicate reports.
func sourceLabel(b Bid) string {
	if b.Source != "" {
		return "source " + b.Source
	}
	if b.Kind != "" {
		return "kind " + b.Kind
	}
	return "no source recorded"
}

// duplicateRecord is one skipped incoming bid and its reason.
type duplicateRecord struct {
	Incoming Bid
	Existing Bid
	Reason   string
}

// dedupeMerge folds incoming into existing, dropping cross-source
// duplicates (including duplicates within incoming itself).
// Existing entries are preserved exactly and in order.
func dedupeMerge(existing, incoming []Bid) (merged []Bid, added int, dupes []duplicateRecord) {
	byID := make(map[string]Bid, len(existing))
	byTitleDate := make(map[string]Bid, len(existing))
	index := func(b Bid) {
		if nid := normalizeID(b.ID); nid != "" {
			if _, ok := byID[nid]; !ok {
				byID[nid] = b
			}
		}
		if key := titleDateKey(b); key != "" {
			if _, ok := byTitleDate[key]; !ok {
				byTitleDate[key] = b
			}
		}
	}
	merged = append([]Bid(nil), existing...)
	for _, b := range existing {
		index(b)
	}
	for _, b := range incoming {
		if b.ID == "" {
			dupes = append(dupes, duplicateRecord{Incoming: b, Reason: "empty id"})
			continue
		}
		if existingBid, reason, isDupe := duplicateOf(b, byID, byTitleDate); isDupe {
			dupes = append(dupes, duplicateRecord{Incoming: b, Existing: existingBid, Reason: reason})
			continue
		}
		index(b)
		merged = append(merged, b)
		added++
	}
	return merged, added, dupes
}

// duplicateGroup is a set of store entries that collide on one key.
type duplicateGroup struct {
	Key  string
	Kind string // "id" or "title+due"
	Bids []Bid
}

// findDuplicateGroups audits a store for entries that dedupeMerge
// would have kept apart. A pair colliding on both keys appears in
// both groups; that is fine for an audit report.
func findDuplicateGroups(bids []Bid) []duplicateGroup {
	byID := map[string][]Bid{}
	byTitleDate := map[string][]Bid{}
	for _, b := range bids {
		if nid := normalizeID(b.ID); nid != "" {
			byID[nid] = append(byID[nid], b)
		}
		if key := titleDateKey(b); key != "" {
			byTitleDate[key] = append(byTitleDate[key], b)
		}
	}
	var groups []duplicateGroup
	for key, list := range byID {
		if len(list) > 1 {
			groups = append(groups, duplicateGroup{Key: key, Kind: "id", Bids: list})
		}
	}
	for key, list := range byTitleDate {
		if len(list) > 1 {
			// Skip pure same-id groups already reported above.
			sameID := true
			for _, b := range list[1:] {
				if normalizeID(b.ID) != normalizeID(list[0].ID) {
					sameID = false
					break
				}
			}
			if !sameID {
				groups = append(groups, duplicateGroup{Key: key, Kind: "title+due", Bids: list})
			}
		}
	}
	sort.Slice(groups, func(i, j int) bool {
		if groups[i].Kind != groups[j].Kind {
			return groups[i].Kind < groups[j].Kind
		}
		return groups[i].Key < groups[j].Key
	})
	return groups
}

// dedupeReport renders the read-only audit.
func dedupeReport(bids []Bid, today time.Time, label string) string {
	groups := findDuplicateGroups(bids)
	var sb strings.Builder
	fmt.Fprintf(&sb, "DEDUPE — cross-source duplicate audit (%d entries)\n", len(bids))
	fmt.Fprintf(&sb, "  Data: %s\n", label)
	if len(groups) == 0 {
		sb.WriteString("  no duplicates found (normalized id, or title + due date)\n")
		return sb.String()
	}
	fmt.Fprintf(&sb, "  %d duplicate group(s) — read-only report, nothing changed; keep the first, remove later copies by hand:\n", len(groups))
	for _, g := range groups {
		fmt.Fprintf(&sb, "  [%s] %s\n", g.Kind, g.Key)
		for _, b := range g.Bids {
			fmt.Fprintf(&sb, "    %s — %s [%s, %s, due %s]\n", b.ID, b.Title, b.Status, sourceLabel(b), b.fmtDue(today))
		}
	}
	return sb.String()
}

// cmdDedupe prints the audit. Always exits 0; it never edits data.
func cmdDedupe(bids []Bid, today time.Time, label string) int {
	fmt.Print(dedupeReport(bids, today, label))
	return 0
}
