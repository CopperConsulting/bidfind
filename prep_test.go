package main

import (
	"strings"
	"testing"
)

func TestFindBid(t *testing.T) {
	bids := sampleBids()
	if b, ok := findBid(bids, "1000000019"); !ok || b.Title != "Water Meters" {
		t.Errorf("findBid exact = %+v, %v", b, ok)
	}
	if _, ok := findBid(bids, "1000000019"); !ok {
		t.Errorf("findBid should match exact id")
	}
	if _, ok := findBid(bids, "9999999999"); ok {
		t.Errorf("findBid should not match an unknown id")
	}
}

func TestPrepSheet(t *testing.T) {
	b := Bid{Agency: "TRDA", Due: "2027-03-08T10:00:00-06:00", File: "bids/1000000019/README.md", ID: "1000000019", Kind: "supply", Notes: "water meters", Status: "open", Title: "Water Meters"}
	sheet := prepSheet(b, testToday(), "SAMPLE DATA — 5 entries (bundled sample; not real solicitations)")
	for _, want := range []string{
		"PREP — 1000000019",
		"Title: Water Meters",
		"Agency: TRDA",
		"Due: 2027-03-08 10:00 AM (2027-03-08T10:00:00-06:00)",
		"Days left: in 2 days",
		"Status: open",
		"Kind: supply",
		"Notes: water meters",
		"Source file: bids/1000000019/README.md",
		"Data: SAMPLE DATA",
	} {
		if !strings.Contains(sheet, want) {
			t.Errorf("prep sheet missing %q:\n%s", want, sheet)
		}
	}
}

func TestPrepSheetUndatedNoFile(t *testing.T) {
	b := Bid{Agency: "TRDA", Due: "", File: "", ID: "1000000040", Kind: "supply", Notes: "undated entry", Status: "target", Title: "Undated Target"}
	sheet := prepSheet(b, testToday(), "SAMPLE DATA — 5 entries (bundled sample; not real solicitations)")
	for _, want := range []string{
		"Due: no due date",
		"Days left: unknown (no due date)",
		"Source file: (none — no bid folder on file)",
	} {
		if !strings.Contains(sheet, want) {
			t.Errorf("prep sheet missing %q:\n%s", want, sheet)
		}
	}
}

func TestDaysLeftText(t *testing.T) {
	today := testToday()
	cases := []struct {
		due  string
		want string
	}{
		{"2027-03-08T10:00:00-06:00", "in 2 days"},
		{"2027-03-07T10:00:00-06:00", "in 1 day"},
		{"2027-03-06T10:00:00-06:00", "TODAY"},
		{"2027-03-01T09:45:00-06:00", "5 days ago (past due)"},
		{"", "unknown (no due date)"},
	}
	for _, c := range cases {
		if got := daysLeftText(Bid{Due: c.due}, today); got != c.want {
			t.Errorf("due %q: daysLeftText = %q, want %q", c.due, got, c.want)
		}
	}
}

func TestCmdPrep(t *testing.T) {
	bids := sampleBids()
	label := "SAMPLE DATA — 5 entries (bundled sample; not real solicitations)"
	if rc := cmdPrep(bids, testToday(), label, nil); rc != 2 {
		t.Errorf("cmdPrep no args = %d, want 2", rc)
	}
	if rc := cmdPrep(bids, testToday(), label, []string{"a", "b"}); rc != 2 {
		t.Errorf("cmdPrep two args = %d, want 2", rc)
	}
	if rc := cmdPrep(bids, testToday(), label, []string{"9999999999"}); rc != 1 {
		t.Errorf("cmdPrep unknown id = %d, want 1", rc)
	}
	if rc := cmdPrep(bids, testToday(), label, []string{"1000000019"}); rc != 0 {
		t.Errorf("cmdPrep known id = %d, want 0", rc)
	}
}
