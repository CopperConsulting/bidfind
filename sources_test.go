package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// All listing fixtures in this file are synthetic, invented pages
// shaped like a generic solicitation table. They are not captures
// of any real portal and contain no real solicitation data.

func TestSourceRegistryComplete(t *testing.T) {
	want := map[string]SourceAccess{
		"lapac": AccessLive, "central-bidding": AccessLoginGated,
		"ms-magic": AccessPublicListing, "al-buys": AccessPublicListing,
		"bidnet-ms": AccessLoginGated, "bidnet-al": AccessLoginGated,
		"bidnet-direct": AccessLoginGated, "bidexpress": AccessLoginGated,
		"source-louisiana": AccessLoginGated,
	}
	if len(sourceRegistry) != len(want) {
		t.Fatalf("registry has %d sources, want %d", len(sourceRegistry), len(want))
	}
	for _, s := range sourceRegistry {
		access, ok := want[s.ID]
		if !ok {
			t.Errorf("unexpected source %q", s.ID)
			continue
		}
		if s.Access != access {
			t.Errorf("%s access = %s, want %s", s.ID, s.Access, access)
		}
		if s.Name == "" || s.URL == "" || s.Needs == "" {
			t.Errorf("%s missing name/url/needs: %+v", s.ID, s)
		}
		// Every non-live source must document its blocker; the live
		// one must not claim one.
		if s.Access == AccessLive && s.Blocker != "" {
			t.Errorf("live source %s claims a blocker", s.ID)
		}
		if s.Access != AccessLive && s.Blocker == "" {
			t.Errorf("non-live source %s has no documented blocker", s.ID)
		}
	}
	if _, ok := findSource("MS-MAGIC"); !ok {
		t.Errorf("findSource should be case-insensitive")
	}
	if _, ok := findSource("nope"); ok {
		t.Errorf("findSource matched an unknown id")
	}
}

func TestSourcesReportHonest(t *testing.T) {
	out := sourcesReport()
	for _, want := range []string{
		"LaPAC", "LIVE via \"bidfind sync\"",
		"Central Bidding", "Mississippi MAGIC", "Alabama Buys",
		"BidNet Direct — Mississippi Purchasing Group",
		"BidNet Direct — Alabama Purchasing Group",
		"LOGIN-GATED — import-only",
		"PUBLIC LISTING, NOT FETCHED LIVE",
		"Blocker:",
		"bidfind dedupe",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("sources report missing %q:\n%s", want, out)
		}
	}
	// Only LaPAC may claim a live fetch.
	if strings.Count(out, "LIVE via") != 1 {
		t.Errorf("exactly one source may claim LIVE:\n%s", out)
	}
}

const syntheticCentralBiddingPage = `<html><body>
<table><tr><td>nav</td><td>menu</td></tr></table>
<table>
<tr><th>Bid Number</th><th>Project Name</th><th>Public Agency</th><th>Closing Date</th></tr>
<tr><td>SYN-CB-001</td><td>Synthetic Culvert Repair</td><td>Sample Parish</td><td>03/20/2027 10:00 AM</td></tr>
<tr><td>SYN-CB-002</td><td>Synthetic Fencing</td><td>Sample Town</td><td>03/22/2027</td></tr>
<tr><td></td><td>Missing id row</td><td>Sample</td><td>03/23/2027</td></tr>
<tr><td colspan="4">Addendum note row</td></tr>
</table></body></html>`

const syntheticMSMagicPage = `<html><body><table>
<tr><th>RFx Number</th><th>Description</th><th>Dept/Agency</th><th>Closing Date</th></tr>
<tr><td>SYN-MS-100</td><td>Synthetic Office Supplies</td><td>Sample Department</td><td>03/18/2027 3:00 PM</td></tr>
<tr><td>SYN-MS-101</td><td>Synthetic Janitorial Services</td><td>Sample Agency</td><td>not-a-date</td></tr>
</table></body></html>`

const syntheticAlabamaBuysPage = `<html><body><table>
<tr><th>Solicitation Number</th><th>Title</th><th>Agency</th><th>Bid Opening Date</th></tr>
<tr><td>SYN-AL-200</td><td>Synthetic Water Treatment Chemicals</td><td>Sample Agency</td><td>March 19, 2027 2:00 PM</td></tr>
</table></body></html>`

const syntheticBidNetPage = `<html><body><table>
<tr><th>Solicitation Number</th><th>Title</th><th>Issuing Organization</th><th>Closing Date</th></tr>
<tr><td>Locked — Registered members only</td><td>Synthetic Locked Listing</td><td>Sample City</td><td>03/21/2027 11:00 AM</td></tr>
<tr><td>SYN-BN-300</td><td>Synthetic Road Materials</td><td>Sample County</td><td>03/25/2027 11:00 AM</td></tr>
</table></body></html>`

func TestParseCentralBiddingListings(t *testing.T) {
	rows, failed, err := parseCentralBiddingListings(strings.NewReader(syntheticCentralBiddingPage))
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || failed != 1 {
		t.Fatalf("rows=%d failed=%d, want 2/1: %+v", len(rows), failed, rows)
	}
	if rows[0].ID != "SYN-CB-001" || rows[0].Title != "Synthetic Culvert Repair" ||
		rows[0].Agency != "Sample Parish" || rows[0].Due.Format("2006-01-02 15:04") != "2027-03-20 10:00" {
		t.Errorf("row 0 wrong: %+v", rows[0])
	}
	// Bare date defaults to 10:00 AM.
	if rows[1].Due.Format("2006-01-02 15:04") != "2027-03-22 10:00" {
		t.Errorf("bare-date row due = %v, want 2027-03-22 10:00", rows[1].Due)
	}
}

func TestParseMSMagicListings(t *testing.T) {
	rows, failed, err := parseMSMagicListings(strings.NewReader(syntheticMSMagicPage))
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || failed != 1 {
		t.Fatalf("rows=%d failed=%d, want 1/1 (bad date counted)", len(rows), failed)
	}
	if rows[0].ID != "SYN-MS-100" || rows[0].Agency != "Sample Department" {
		t.Errorf("row wrong: %+v", rows[0])
	}
}

func TestParseAlabamaBuysListings(t *testing.T) {
	rows, failed, err := parseAlabamaBuysListings(strings.NewReader(syntheticAlabamaBuysPage))
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || failed != 0 {
		t.Fatalf("rows=%d failed=%d, want 1/0", len(rows), failed)
	}
	if rows[0].Due.Format("2006-01-02 15:04") != "2027-03-19 14:00" {
		t.Errorf("due = %v, want 2027-03-19 14:00", rows[0].Due)
	}
}

func TestParseBidNetListingsLockedID(t *testing.T) {
	// A locked solicitation number is counted as failed, never
	// imported under an invented id.
	rows, failed, err := parseBidNetListings(strings.NewReader(syntheticBidNetPage))
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || failed != 1 {
		t.Fatalf("rows=%d failed=%d, want 1/1", len(rows), failed)
	}
	if rows[0].ID != "SYN-BN-300" {
		t.Errorf("row wrong: %+v", rows[0])
	}
}

func TestParseListingNoTableIsError(t *testing.T) {
	for name, parser := range map[string]func(*strings.Reader) ([]ListingRow, int, error){
		"central": func(r *strings.Reader) ([]ListingRow, int, error) { return parseCentralBiddingListings(r) },
		"ms":      func(r *strings.Reader) ([]ListingRow, int, error) { return parseMSMagicListings(r) },
		"al":      func(r *strings.Reader) ([]ListingRow, int, error) { return parseAlabamaBuysListings(r) },
		"bidnet":  func(r *strings.Reader) ([]ListingRow, int, error) { return parseBidNetListings(r) },
	} {
		if _, _, err := parser(strings.NewReader(`<html><body><p>Please log in</p></body></html>`)); err == nil {
			t.Errorf("%s: login page must be an error, not zero rows", name)
		}
	}
}

func TestParseListingDate(t *testing.T) {
	cases := []struct {
		in        string
		want      string
		defaulted bool
	}{
		{"03/20/2027 10:00 AM", "2027-03-20 10:00", false},
		{"03/20/2027 2:00:00 PM CT", "2027-03-20 14:00", false},
		{"03/20/2027", "2027-03-20 10:00", true},
		{"2027-03-20", "2027-03-20 10:00", true},
		{"March 19, 2027 2:00 PM", "2027-03-19 14:00", false},
	}
	for _, c := range cases {
		got, defaulted, err := parseListingDate(c.in)
		if err != nil {
			t.Errorf("%q: %v", c.in, err)
			continue
		}
		if got.Format("2006-01-02 15:04") != c.want || defaulted != c.defaulted {
			t.Errorf("%q = %v defaulted=%v, want %s defaulted=%v", c.in, got, defaulted, c.want, c.defaulted)
		}
	}
	if _, _, err := parseListingDate("whenever"); err == nil {
		t.Errorf("garbage date must error")
	}
}

func TestCmdImportHTML(t *testing.T) {
	dir := t.TempDir()
	dataFile := filepath.Join(dir, "bids.json")
	// Existing synthetic entry that the MS page row duplicates by
	// title+date under a different id (cross-source dedupe).
	start := []Bid{{ID: "EXISTING-1", Title: "Synthetic Office Supplies", Status: "open",
		Due: "2027-03-18T15:00:00-05:00", Source: "lapac", Kind: "lapac"}}
	if err := writeJSONAtomic(dataFile, start); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BIDFIND_DATA", dataFile)

	page := filepath.Join(dir, "ms.html")
	if err := os.WriteFile(page, []byte(syntheticMSMagicPage), 0644); err != nil {
		t.Fatal(err)
	}
	// The one parseable row duplicates EXISTING-1: nothing added.
	if rc := cmdImportHTML(start, testToday(), []string{"--source", "ms-magic", page}); rc != 0 {
		t.Fatalf("cmdImportHTML = %d, want 0", rc)
	}
	bids, err := loadBids()
	if err != nil || len(bids) != 1 {
		t.Fatalf("duplicate import changed store: %v %v", bids, err)
	}

	// A fresh source page adds rows marked [LIST] with source set.
	cbPage := filepath.Join(dir, "cb.html")
	if err := os.WriteFile(cbPage, []byte(syntheticCentralBiddingPage), 0644); err != nil {
		t.Fatal(err)
	}
	if rc := cmdImportHTML(bids, testToday(), []string{"--source=central-bidding", cbPage}); rc != 0 {
		t.Fatalf("cmdImportHTML central = %d, want 0", rc)
	}
	bids, err = loadBids()
	if err != nil || len(bids) != 3 {
		t.Fatalf("after central import: %d bids, err %v", len(bids), err)
	}
	added := bids[1]
	if added.Source != "central-bidding" || added.Status != "target" ||
		!strings.Contains(added.Notes, "[LIST]") {
		t.Errorf("imported row not marked correctly: %+v", added)
	}
	// Re-importing the same page adds nothing (id dedupe).
	if rc := cmdImportHTML(bids, testToday(), []string{"--source", "central-bidding", cbPage}); rc != 0 {
		t.Fatalf("re-import = %d, want 0", rc)
	}
	if bids2, _ := loadBids(); len(bids2) != 3 {
		t.Errorf("re-import added duplicates: %d bids", len(bids2))
	}

	// Errors: unknown source, missing args, unparseable page.
	if rc := cmdImportHTML(bids, testToday(), []string{"--source", "nope", cbPage}); rc != 2 {
		t.Errorf("unknown source = %d, want 2", rc)
	}
	if rc := cmdImportHTML(bids, testToday(), []string{cbPage}); rc != 2 {
		t.Errorf("missing --source = %d, want 2", rc)
	}
	loginPage := filepath.Join(dir, "login.html")
	_ = os.WriteFile(loginPage, []byte(`<html><body>Please log in</body></html>`), 0644)
	if rc := cmdImportHTML(bids, testToday(), []string{"--source", "al-buys", loginPage}); rc != 1 {
		t.Errorf("login page = %d, want 1", rc)
	}
	if rc := cmdImportHTML(bids, testToday(), []string{"--source", "lapac", cbPage}); rc != 1 {
		t.Errorf("lapac has no import-html parser, want 1, got %d", rc)
	}
}

func TestCmdImportHTMLRefusesSample(t *testing.T) {
	t.Setenv("BIDFIND_DATA", "")
	oldExeDir := exeDirFunc
	exeDirFunc = func() string { return t.TempDir() }
	defer func() { exeDirFunc = oldExeDir }()
	if rc := cmdImportHTML(sampleBids(), testToday(),
		[]string{"--source", "ms-magic", "whatever.html"}); rc != 1 {
		t.Errorf("import-html in sample mode = %d, want 1", rc)
	}
}
