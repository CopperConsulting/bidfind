package main

import (
	"strings"
	"testing"
)

// Synthetic bids only — invented titles/ids for dedupe mechanics.
func TestNormalizeKeys(t *testing.T) {
	if got := normalizeID(" 1000-000028 "); got != "1000000028" {
		t.Errorf("normalizeID = %q", got)
	}
	if got := normalizeID("syn-cb-001"); got != "SYNCB001" {
		t.Errorf("normalizeID = %q", got)
	}
	if got := normalizeTitle("  Synthetic  Culvert—Repair! "); got != "synthetic culvert repair" {
		t.Errorf("normalizeTitle = %q", got)
	}
	undated := Bid{ID: "X", Title: "Synthetic"}
	if titleDateKey(undated) != "" {
		t.Errorf("undated bid must have no title+date key")
	}
}

func TestDedupeMergeCrossSource(t *testing.T) {
	existing := []Bid{
		{ID: "1000000028", Title: "Synthetic Chair Kits", Status: "open",
			Due: "2027-03-15T10:00:00-05:00", Source: "lapac", Notes: "original"},
		{ID: "SYN-9", Title: "Synthetic Grass Cutting", Status: "target",
			Due: "2027-03-20T14:00:00-05:00", Source: "central-bidding"},
	}
	incoming := []Bid{
		// Same id, different formatting/source: duplicate.
		{ID: "1000-000028", Title: "Synthetic Chair Kits (repost)", Status: "target",
			Due: "2027-03-15T10:00:00-05:00", Source: "bidnet-ms"},
		// Different id, same title+due date: cross-source duplicate.
		{ID: "OTHER-77", Title: "synthetic grass cutting", Status: "target",
			Due: "2027-03-20T09:00:00-05:00", Source: "ms-magic"},
		// Same title, different date: a rebid, NOT a duplicate.
		{ID: "SYN-10", Title: "Synthetic Grass Cutting", Status: "target",
			Due: "2027-04-20T14:00:00-05:00", Source: "central-bidding"},
		// Genuinely new.
		{ID: "SYN-11", Title: "Synthetic New Work", Status: "target",
			Due: "2027-03-25T10:00:00-05:00", Source: "al-buys"},
		// Duplicate within the incoming batch itself.
		{ID: "SYN-11", Title: "Synthetic New Work", Status: "target",
			Due: "2027-03-25T10:00:00-05:00", Source: "bidnet-al"},
		// Empty id.
		{ID: "", Title: "Synthetic No Id", Status: "target"},
	}
	merged, added, dupes := dedupeMerge(existing, incoming)
	if added != 2 || len(dupes) != 4 {
		t.Fatalf("added=%d dupes=%d, want 2/4", added, len(dupes))
	}
	if len(merged) != 4 {
		t.Fatalf("merged = %d, want 4", len(merged))
	}
	// Existing entries preserved exactly, first copy wins.
	if merged[0].Notes != "original" || merged[0].Source != "lapac" {
		t.Errorf("existing entry changed: %+v", merged[0])
	}
	reasons := map[string]string{}
	for _, d := range dupes {
		reasons[d.Incoming.ID] = d.Reason
	}
	if !strings.Contains(reasons["1000-000028"], "same normalized id") {
		t.Errorf("id dupe reason: %q", reasons["1000-000028"])
	}
	if !strings.Contains(reasons["OTHER-77"], "same title + due date") {
		t.Errorf("title dupe reason: %q", reasons["OTHER-77"])
	}
}

func TestDedupeUndatedOnlyByID(t *testing.T) {
	existing := []Bid{{ID: "A-1", Title: "Synthetic Undated", Status: "target"}}
	incoming := []Bid{
		{ID: "B-2", Title: "Synthetic Undated", Status: "target"}, // same title, no date: keep
		{ID: "a1", Title: "Different Title", Status: "target"},    // same normalized id: dupe
	}
	_, added, dupes := dedupeMerge(existing, incoming)
	if added != 1 || len(dupes) != 1 {
		t.Fatalf("added=%d dupes=%d, want 1/1", added, len(dupes))
	}
}

func TestFindDuplicateGroupsAndReport(t *testing.T) {
	bids := []Bid{
		{ID: "SYN-1", Title: "Synthetic Meters", Status: "open", Due: "2027-03-08T10:00:00-06:00", Source: "lapac"},
		{ID: "syn1", Title: "Synthetic Meters Copy", Status: "target", Due: "2027-03-09T10:00:00-06:00", Source: "bidnet-al"},
		{ID: "SYN-2", Title: "Synthetic Pumps", Status: "open", Due: "2027-03-10T10:00:00-06:00", Source: "lapac"},
		{ID: "OTHER-9", Title: "Synthetic Pumps", Status: "target", Due: "2027-03-10T14:00:00-06:00", Source: "ms-magic"},
		{ID: "SYN-3", Title: "Synthetic Unique", Status: "open", Due: "2027-03-12T10:00:00-06:00"},
	}
	groups := findDuplicateGroups(bids)
	if len(groups) != 2 {
		t.Fatalf("groups = %d, want 2 (one id, one title+due): %+v", len(groups), groups)
	}
	out := dedupeReport(bids, testToday(), "SAMPLE DATA — synthetic")
	for _, want := range []string{"DEDUPE", "2 duplicate group(s)", "[id]", "[title+due]",
		"source lapac", "source ms-magic", "nothing changed"} {
		if !strings.Contains(out, want) {
			t.Errorf("report missing %q:\n%s", want, out)
		}
	}
	clean := dedupeReport(bids[:1], testToday(), "SAMPLE DATA")
	if !strings.Contains(clean, "no duplicates found") {
		t.Errorf("clean report wrong:\n%s", clean)
	}
	if rc := cmdDedupe(bids, testToday(), "SAMPLE DATA"); rc != 0 {
		t.Errorf("cmdDedupe = %d, want 0", rc)
	}
}
