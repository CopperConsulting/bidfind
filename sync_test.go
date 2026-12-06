package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const lapacFixture = `<html><body><table>
<tr><th>Bid Number</th><th>Description</th><th>Agency</th><th>Open Date</th><th>Type</th></tr>
<tr><td>1000000041</td><td>Road Salt Original: 1000000041</td><td>TRDA</td><td>03/20/2027 2:00:00 PM CT</td><td>Bid</td></tr>
<tr><td>1000000042</td><td>Gravel</td><td>TRDA</td><td>03/21/2027</td><td>Bid</td></tr>
<tr><td>Addendum No. 1</td><td>Changes date</td></tr>
<tr><td>1000000043</td><td>Bad Date Item</td><td>TRDA</td><td>not a date</td><td>Bid</td></tr>
<tr><td></td><td>Empty Id Item</td><td>TRDA</td><td>03/22/2027 2:00:00 PM CT</td><td>Bid</td></tr>
</table></body></html>`

func TestParseLaPACDate(t *testing.T) {
	loc, _ := time.LoadLocation("America/Chicago")

	d, def, err := parseLaPACDate("03/08/2027 2:00:00 PM CT")
	if err != nil || def {
		t.Fatalf("dated parse: d=%v def=%v err=%v", d, def, err)
	}
	want := time.Date(2027, 3, 8, 14, 0, 0, 0, loc)
	if !d.Equal(want) {
		t.Errorf("dated parse = %v, want %v", d, want)
	}

	// Bare date defaults to 10:00 AM CT and reports defaulted.
	d, def, err = parseLaPACDate("03/08/2027")
	if err != nil || !def {
		t.Fatalf("bare parse: d=%v def=%v err=%v", d, def, err)
	}
	want = time.Date(2027, 3, 8, 10, 0, 0, 0, loc)
	if !d.Equal(want) {
		t.Errorf("bare parse = %v, want %v", d, want)
	}

	if _, _, err := parseLaPACDate("not a date"); err == nil {
		t.Errorf("bad date should error")
	}
}

func TestParseLaPACRows(t *testing.T) {
	rows, failed, err := parseLaPACRows(strings.NewReader(lapacFixture))
	if err != nil {
		t.Fatalf("parseLaPACRows: %v", err)
	}
	// 2 good rows; addendum row skipped (not counted); bad-date and
	// empty-id rows counted as failed.
	if len(rows) != 2 {
		t.Fatalf("want 2 rows, got %d: %+v", len(rows), rows)
	}
	if failed != 2 {
		t.Fatalf("want 2 failed rows, got %d", failed)
	}
	if rows[0].ID != "1000000041" || rows[0].Title != "Road Salt" {
		t.Errorf("row 0 = %+v", rows[0])
	}
	if rows[1].ID != "1000000042" || !rows[1].Defaulted {
		t.Errorf("row 1 = %+v (want defaulted bare date)", rows[1])
	}
}

func TestParseLaPACRowsNoTable(t *testing.T) {
	if _, _, err := parseLaPACRows(strings.NewReader("<html><body>no table here</body></html>")); err == nil {
		t.Errorf("page without a results table should error")
	}
}

func TestMergeLaPACRows(t *testing.T) {
	today := testToday() // 2027-03-06
	known := []Bid{
		{ID: "1000000019", Title: "Water Meters", Status: "open"},
	}
	loc, _ := time.LoadLocation("America/Chicago")
	rows := []lapacRow{
		{ID: "1000000041", Title: "Road Salt", Due: time.Date(2027, 3, 20, 14, 0, 0, 0, loc)},
		{ID: "1000000019", Title: "Water Meters", Due: time.Date(2027, 3, 8, 10, 0, 0, 0, loc)}, // already known
		{ID: "1000000042", Title: "Old Item", Due: time.Date(2027, 3, 1, 10, 0, 0, 0, loc)},     // past due
		{ID: "1000000041", Title: "Road Salt", Due: time.Date(2027, 3, 20, 14, 0, 0, 0, loc)},   // duplicate in one fetch
	}
	merged, added, skipped, stale := mergeLaPACRows(known, rows, today)
	if len(added) != 1 || added[0].ID != "1000000041" {
		t.Fatalf("added = %+v, want only 1000000041", added)
	}
	if added[0].Status != "target" || added[0].Agency != "LaPAC" || added[0].Kind != "lapac" {
		t.Errorf("added entry fields wrong: %+v", added[0])
	}
	if !strings.Contains(added[0].Notes, "[LIST]") {
		t.Errorf("added entry note should carry the [LIST] marker: %q", added[0].Notes)
	}
	if skipped != 1 {
		t.Errorf("skipped = %d, want 1", skipped)
	}
	if stale != 1 {
		t.Errorf("stale = %d, want 1", stale)
	}
	if len(merged) != 2 {
		t.Errorf("merged len = %d, want 2", len(merged))
	}
	// Existing entries are never changed by a merge.
	if merged[0].Title != "Water Meters" || merged[0].Status != "open" {
		t.Errorf("merge changed an existing entry: %+v", merged[0])
	}
}

func TestCmdSyncNeedsLiveFile(t *testing.T) {
	t.Setenv("BIDFIND_DATA", "")
	if rc := cmdSync(sampleBids(), testToday()); rc != 1 {
		t.Errorf("cmdSync without BIDFIND_DATA = %d, want 1", rc)
	}
}

func TestCmdSyncWithStubFetcher(t *testing.T) {
	dir := t.TempDir()
	dataFile := filepath.Join(dir, "bids.json")
	start := []Bid{
		{Agency: "TRDA", Due: "2027-03-08T10:00:00-06:00", File: "bids/1000000019/README.md", ID: "1000000019", Kind: "supply", Notes: "live entry", Priority: true, Status: "open", Title: "Water Meters"},
	}
	if err := writeJSONAtomic(dataFile, start); err != nil {
		t.Fatalf("write start file: %v", err)
	}
	t.Setenv("BIDFIND_DATA", dataFile)

	loc, _ := time.LoadLocation("America/Chicago")
	oldFetcher := lapacFetcher
	lapacFetcher = func() ([]lapacRow, int, error) {
		return []lapacRow{
			{ID: "1000000041", Title: "Road Salt", Due: time.Date(2027, 3, 20, 14, 0, 0, 0, loc)},
			{ID: "1000000019", Title: "Water Meters", Due: time.Date(2027, 3, 8, 10, 0, 0, 0, loc)},
		}, 0, nil
	}
	defer func() { lapacFetcher = oldFetcher }()

	if rc := cmdSync(start, testToday()); rc != 0 {
		t.Fatalf("cmdSync = %d, want 0", rc)
	}
	raw, err := os.ReadFile(dataFile)
	if err != nil {
		t.Fatalf("read data file: %v", err)
	}
	bids, err := loadBids()
	if err != nil {
		t.Fatalf("loadBids after sync: %v", err)
	}
	_ = raw
	if len(bids) != 2 {
		t.Fatalf("want 2 bids after sync, got %d", len(bids))
	}
	// The pre-existing entry is untouched, including its priority.
	if bids[0].ID != "1000000019" || !bids[0].Priority || bids[0].Notes != "live entry" {
		t.Errorf("sync changed an existing entry: %+v", bids[0])
	}
	if bids[1].ID != "1000000041" || bids[1].Status != "target" {
		t.Errorf("synced entry wrong: %+v", bids[1])
	}
	// Sync state was written next to the data file.
	if _, err := os.Stat(filepath.Join(dir, "sync-state.json")); err != nil {
		t.Errorf("sync-state.json not written: %v", err)
	}
	// A second sync with the same rows adds nothing.
	if rc := cmdSync(bids, testToday()); rc != 0 {
		t.Fatalf("second cmdSync = %d, want 0", rc)
	}
	bids, err = loadBids()
	if err != nil {
		t.Fatalf("loadBids after second sync: %v", err)
	}
	if len(bids) != 2 {
		t.Errorf("second sync should add nothing, got %d bids", len(bids))
	}
}

func TestCmdSyncStatusNoState(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("BIDFIND_DATA", filepath.Join(dir, "bids.json"))
	if rc := cmdSyncStatus(); rc != 1 {
		t.Errorf("cmdSyncStatus with no state = %d, want 1", rc)
	}
}

func TestDataLabel(t *testing.T) {
	t.Setenv("BIDFIND_DATA", "")
	if got := dataLabel(8); !strings.HasPrefix(got, "SAMPLE DATA — 8 entries") {
		t.Errorf("sample label = %q", got)
	}
	t.Setenv("BIDFIND_DATA", "/tmp/live/bids.json")
	if got := dataLabel(168); !strings.HasPrefix(got, "LIVE DATA — 168 entries") {
		t.Errorf("live label = %q", got)
	}
}
