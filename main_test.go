package main

import (
	"strings"
	"testing"
	"time"
)

func testToday() time.Time {
	return time.Date(2027, 3, 6, 12, 0, 0, 0, time.Local)
}

func sampleBids() []Bid {
	return []Bid{
		{Agency: "TRDA", Due: "2027-03-08T10:00:00-06:00", ID: "1000000019", Kind: "supply", Notes: "water meters", Status: "open", Title: "Water Meters"},
		{Agency: "TRDA", Due: "2027-03-10T10:00:00-06:00", ID: "1000000032", Kind: "supply", Notes: "aluminum sheet", Status: "open", Title: "Aluminum Sheet"},
		{Agency: "FWCA", Due: "2027-03-22T10:00:00-06:00", ID: "1000000020", Kind: "supply", Notes: "workboat", Status: "open", Title: "Workboat"},
		{Agency: "YJSA", Due: "2027-03-01T09:45:00-06:00", ID: "1000000026", Kind: "service", Notes: "waste collection", Status: "closed-unknown", Title: "Waste Collection Services"},
		{Agency: "TRDA", Due: "", ID: "1000000040", Kind: "supply", Notes: "undated entry", Status: "target", Title: "Undated Target"},
	}
}

func TestLoadBids(t *testing.T) {
	bids, err := loadBids()
	if err != nil {
		t.Fatalf("loadBids: %v", err)
	}
	if len(bids) != 8 {
		t.Fatalf("want 8 bundled sample bids, got %d", len(bids))
	}
	for _, b := range bids {
		if b.ID == "" || b.Title == "" || b.Agency == "" {
			t.Fatalf("sample bid missing id/title/agency: %+v", b)
		}
		if !strings.Contains(strings.ToLower(b.Notes), "sample") {
			t.Fatalf("sample bid %s is not labeled as sample data: %q", b.ID, b.Notes)
		}
	}
}

func TestDaysLeft(t *testing.T) {
	today := testToday()
	cases := []struct {
		due  string
		want int
	}{
		{"2027-03-08T10:00:00-06:00", 2},
		{"2027-03-06T23:59:00-06:00", 0},
		{"2027-03-01T09:45:00-06:00", -5},
		{"", -1 << 30},
		{"not-a-date", -1 << 30},
	}
	for _, c := range cases {
		b := Bid{Due: c.due}
		if got := b.daysLeft(today); got != c.want {
			t.Errorf("due %q: daysLeft = %d, want %d", c.due, got, c.want)
		}
	}
}

func TestFmtDue(t *testing.T) {
	today := testToday()
	if got := (Bid{Due: "2027-03-08T10:00:00-06:00"}).fmtDue(today); got != "2027-03-08 (in 2d)" {
		t.Errorf("fmtDue future = %q", got)
	}
	if got := (Bid{Due: "2027-03-06T10:00:00-06:00"}).fmtDue(today); got != "2027-03-06 (TODAY)" {
		t.Errorf("fmtDue today = %q", got)
	}
	if got := (Bid{Due: "2027-03-01T10:00:00-06:00"}).fmtDue(today); got != "2027-03-01 (5d ago)" {
		t.Errorf("fmtDue past = %q", got)
	}
	if got := (Bid{Due: ""}).fmtDue(today); got != "no due date" {
		t.Errorf("fmtDue undated = %q", got)
	}
}

func TestSortByDue(t *testing.T) {
	bids := sampleBids()
	sortByDue(bids)
	if bids[0].ID != "1000000026" || bids[1].ID != "1000000019" {
		t.Fatalf("sorted order wrong, first two: %s, %s", bids[0].ID, bids[1].ID)
	}
	// Undated bids sort last.
	if bids[len(bids)-1].ID != "1000000040" {
		t.Fatalf("undated bid should sort last, got %s", bids[len(bids)-1].ID)
	}
}

func TestSearchMatches(t *testing.T) {
	bids := sampleBids()
	today := testToday()

	// Case-insensitive, matches title.
	if got := countSearch(bids, today, "meters"); got != 1 {
		t.Errorf("search meters = %d, want 1", got)
	}
	if got := countSearch(bids, today, "ALUMINUM"); got != 1 {
		t.Errorf("search ALUMINUM = %d, want 1", got)
	}
	// All words must match (AND).
	if got := countSearch(bids, today, "water", "meters"); got != 1 {
		t.Errorf("search water meters = %d, want 1", got)
	}
	if got := countSearch(bids, today, "water", "aluminum"); got != 0 {
		t.Errorf("search water aluminum = %d, want 0", got)
	}
	// Matches agency too.
	if got := countSearch(bids, today, "TRDA"); got != 3 {
		t.Errorf("search TRDA = %d, want 3", got)
	}
	if got := countSearch(bids, today, "nope"); got != 0 {
		t.Errorf("search nope = %d, want 0", got)
	}
}

// countSearch mirrors cmdSearch's matching without printing.
func countSearch(bids []Bid, today time.Time, words ...string) int {
	n := 0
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
			n++
		}
	}
	return n
}

func TestFilterMatches(t *testing.T) {
	bids := sampleBids()
	today := testToday()
	count := func(f Filters) int {
		n := 0
		for _, b := range bids {
			if f.matches(b, today) {
				n++
			}
		}
		return n
	}

	if got := count(Filters{Days: -1, Statuses: []string{"open"}}); got != 3 {
		t.Errorf("status open = %d, want 3", got)
	}
	if got := count(Filters{Days: -1, Statuses: []string{"closed-unknown"}}); got != 1 {
		t.Errorf("status closed-unknown = %d, want 1", got)
	}
	// Due within 7 days of Mar 6: Mar 8 and Mar 10 only (Mar 22 is 16 days out;
	// Mar 1 is past; undated never matches).
	if got := count(Filters{Days: 7}); got != 2 {
		t.Errorf("days 7 = %d, want 2", got)
	}
	if got := count(Filters{Days: -1, Agencies: []string{"FWCA"}}); got != 1 {
		t.Errorf("agency FWCA = %d, want 1", got)
	}
	if got := count(Filters{Days: -1, Agencies: []string{"trda"}}); got != 3 {
		t.Errorf("agency trda (case-insensitive) = %d, want 3", got)
	}
	if got := count(Filters{Days: -1, Query: "water meters"}); got != 1 {
		t.Errorf("query 'water meters' = %d, want 1", got)
	}
	// Combined: open + TRDA + due within 7 days.
	if got := count(Filters{Statuses: []string{"open"}, Days: 7, Agencies: []string{"TRDA"}}); got != 2 {
		t.Errorf("combined filter = %d, want 2", got)
	}
	// Empty filter matches everything.
	if got := count(Filters{Days: -1}); got != len(bids) {
		t.Errorf("empty filter = %d, want %d", got, len(bids))
	}
}

func TestSplitList(t *testing.T) {
	if got := splitList(""); got != nil {
		t.Errorf("splitList empty = %v, want nil", got)
	}
	if got := splitList("open, target ,closed"); len(got) != 3 || got[1] != "target" {
		t.Errorf("splitList = %v", got)
	}
}

func TestCmdSearchNoWords(t *testing.T) {
	if rc := cmdSearch(sampleBids(), testToday(), nil); rc != 2 {
		t.Errorf("cmdSearch with no words = %d, want 2", rc)
	}
}
