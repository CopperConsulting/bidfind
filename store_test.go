package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// --- Store resolution order -----------------------------------------------

func TestResolveDataPathOrder(t *testing.T) {
	// 1. BIDFIND_DATA wins over everything.
	dir := t.TempDir()
	live := filepath.Join(dir, "data", "live-bids.json")
	if err := os.MkdirAll(filepath.Dir(live), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(live, []byte("[]"), 0644); err != nil {
		t.Fatal(err)
	}
	explicit := filepath.Join(dir, "explicit.json")
	if err := os.WriteFile(explicit, []byte("[]"), 0644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BIDFIND_DATA", explicit)
	if got := resolveDataPath(); got != explicit {
		t.Errorf("env override = %q, want %q", got, explicit)
	}

	// 2. Without the env var, the live store next to the binary wins.
	t.Setenv("BIDFIND_DATA", "")
	oldExeDir := exeDirFunc
	exeDirFunc = func() string { return dir }
	defer func() { exeDirFunc = oldExeDir }()
	if got := resolveDataPath(); got != live {
		t.Errorf("default live store = %q, want %q", got, live)
	}

	// 3. Without env var and without a live store file, sample mode.
	exeDirFunc = func() string { return t.TempDir() }
	if got := resolveDataPath(); got != "" {
		t.Errorf("no live store = %q, want empty (sample mode)", got)
	}
}

// --- Staleness --------------------------------------------------------------

func writeState(t *testing.T, dir string, state SyncState) {
	t.Helper()
	if err := writeJSONAtomic(filepath.Join(dir, "sync-state.json"), state); err != nil {
		t.Fatalf("write state: %v", err)
	}
}

func TestStaleness(t *testing.T) {
	dir := t.TempDir()
	dataFile := filepath.Join(dir, "bids.json")
	if err := os.WriteFile(dataFile, []byte("[]"), 0644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BIDFIND_DATA", dataFile)
	now := time.Date(2027, 3, 6, 12, 0, 0, 0, time.UTC)

	// Never synced -> stale.
	if stale, why := stalenessAt(now); !stale || why != "never synced" {
		t.Errorf("never synced: stale=%v why=%q", stale, why)
	}
	// Synced 1h ago -> fresh.
	writeState(t, dir, SyncState{LastSync: now.Add(-time.Hour).Format(time.RFC3339), Source: "lapac"})
	if stale, _ := stalenessAt(now); stale {
		t.Errorf("1h-old sync should be fresh")
	}
	// Synced 25h ago -> stale.
	writeState(t, dir, SyncState{LastSync: now.Add(-25 * time.Hour).Format(time.RFC3339), Source: "lapac"})
	if stale, why := stalenessAt(now); !stale || !strings.Contains(why, "last sync") {
		t.Errorf("25h-old sync: stale=%v why=%q", stale, why)
	}
	// Sample mode is never stale.
	t.Setenv("BIDFIND_DATA", "")
	oldExeDir := exeDirFunc
	exeDirFunc = func() string { return t.TempDir() }
	defer func() { exeDirFunc = oldExeDir }()
	if stale, _ := stalenessAt(now); stale {
		t.Errorf("sample mode should never be stale")
	}
}

// --- Import -----------------------------------------------------------------

func TestMergeImportedBidsNeverOverwrites(t *testing.T) {
	existing := []Bid{
		{ID: "1", Title: "Original", Status: "open", Notes: "live entry", Priority: true, Kind: "supply", File: "bids/1/README.md"},
	}
	incoming := []Bid{
		{ID: "1", Title: "CHANGED", Status: "no-go", Notes: "imported overwrite attempt", Kind: "other"},
		{ID: "2", Title: "New Bid", Status: "target", Notes: "fresh", Kind: "lapac", Priority: true, File: "bids/2/README.md"},
		{ID: "", Title: "No ID", Status: "open"},
	}
	merged, added, skipped := mergeImportedBids(existing, incoming)
	if added != 1 || skipped != 2 {
		t.Fatalf("added=%d skipped=%d, want 1/2", added, skipped)
	}
	if len(merged) != 2 {
		t.Fatalf("merged len=%d, want 2", len(merged))
	}
	// The existing entry is untouched, including priority and file.
	if merged[0].Title != "Original" || merged[0].Notes != "live entry" || !merged[0].Priority || merged[0].File != "bids/1/README.md" {
		t.Errorf("import overwrote an existing entry: %+v", merged[0])
	}
	// The new entry keeps its incoming fields exactly.
	if merged[1].ID != "2" || merged[1].Status != "target" || merged[1].Kind != "lapac" || !merged[1].Priority || merged[1].File != "bids/2/README.md" {
		t.Errorf("imported entry fields not preserved: %+v", merged[1])
	}
}

func TestCmdImport(t *testing.T) {
	dir := t.TempDir()
	dataFile := filepath.Join(dir, "bids.json")
	start := []Bid{{ID: "1", Title: "Original", Status: "open", Notes: "live entry"}}
	if err := writeJSONAtomic(dataFile, start); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BIDFIND_DATA", dataFile)

	impFile := filepath.Join(dir, "import.json")
	incoming := []Bid{
		{ID: "1", Title: "CHANGED", Status: "no-go", Notes: "overwrite attempt"},
		{ID: "2", Title: "New Bid", Status: "target", Notes: "fresh", Kind: "lapac"},
	}
	if err := writeJSONAtomic(impFile, incoming); err != nil {
		t.Fatal(err)
	}
	if rc := cmdImport(start, []string{impFile}); rc != 0 {
		t.Fatalf("cmdImport = %d, want 0", rc)
	}
	bids, err := loadBids()
	if err != nil {
		t.Fatal(err)
	}
	if len(bids) != 2 || bids[0].Title != "Original" || bids[1].ID != "2" {
		t.Fatalf("after import: %+v", bids)
	}
	// Missing file / bad args.
	if rc := cmdImport(bids, nil); rc != 2 {
		t.Errorf("cmdImport no args = %d, want 2", rc)
	}
	if rc := cmdImport(bids, []string{filepath.Join(dir, "nope.json")}); rc != 1 {
		t.Errorf("cmdImport missing file = %d, want 1", rc)
	}
}

func TestCmdImportRefusesSample(t *testing.T) {
	t.Setenv("BIDFIND_DATA", "")
	oldExeDir := exeDirFunc
	exeDirFunc = func() string { return t.TempDir() }
	defer func() { exeDirFunc = oldExeDir }()
	if rc := cmdImport(sampleBids(), []string{"whatever.json"}); rc != 1 {
		t.Errorf("cmdImport in sample mode = %d, want 1", rc)
	}
}

// --- Status -----------------------------------------------------------------

func TestStatusReport(t *testing.T) {
	dir := t.TempDir()
	dataFile := filepath.Join(dir, "bids.json")
	if err := os.WriteFile(dataFile, []byte("[]"), 0644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BIDFIND_DATA", dataFile)
	now := time.Date(2027, 3, 6, 12, 0, 0, 0, time.UTC)
	writeState(t, dir, SyncState{LastSync: now.Add(-time.Hour).Format(time.RFC3339), Source: "lapac", Fetched: 5, Added: 1})

	bids := []Bid{
		{ID: "A", Title: "Soon Bid", Agency: "TRDA", Due: "2027-03-08T10:00:00-06:00", Status: "open", Kind: "supply", Priority: true},
		{ID: "B", Title: "Later Bid", Agency: "TRDA", Due: "2027-03-20T10:00:00-06:00", Status: "target", Kind: "supply"},
		{ID: "C", Title: "Dead Bid", Agency: "TRDA", Due: "2027-03-01T10:00:00-06:00", Status: "no-go", Kind: "supply"},
	}
	out := statusReport(bids, now)
	for _, want := range []string{
		"Mode: LIVE", "Entries: 3", "Last sync:", "fresh",
		"By status: no-go: 1, open: 1, target: 1",
		"Deadlines — next 7 days (1):", "A — Soon Bid",
		"Priority bids (1):", "A — Soon Bid",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("status report missing %q\n--- output ---\n%s", want, out)
		}
	}
	if strings.Contains(out, "B — Later Bid") && strings.Contains(out, "Deadlines") {
		// Later bid (Mar 20) must not appear in the 7-day deadline list.
		lines := strings.Split(out, "\n")
		inDeadlines := false
		for _, ln := range lines {
			if strings.HasPrefix(ln, "  Deadlines") {
				inDeadlines = true
			}
			if strings.HasPrefix(ln, "  Priority") {
				inDeadlines = false
			}
			if inDeadlines && strings.Contains(ln, "Later Bid") {
				t.Errorf("Mar 20 bid must not be in the 7-day deadlines:\n%s", out)
			}
		}
	}
	if rc := cmdStatus(bids, now); rc != 0 {
		t.Errorf("cmdStatus = %d, want 0", rc)
	}
}

func TestStatusReportStale(t *testing.T) {
	dir := t.TempDir()
	dataFile := filepath.Join(dir, "bids.json")
	if err := os.WriteFile(dataFile, []byte("[]"), 0644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BIDFIND_DATA", dataFile)
	now := time.Date(2027, 3, 6, 12, 0, 0, 0, time.UTC)
	writeState(t, dir, SyncState{LastSync: now.Add(-30 * time.Hour).Format(time.RFC3339), Source: "lapac"})
	out := statusReport(sampleBids(), now)
	if !strings.Contains(out, "STALE") {
		t.Errorf("30h-old sync should report STALE:\n%s", out)
	}
}

// --- Sources ----------------------------------------------------------------

func TestCmdSources(t *testing.T) {
	if rc := cmdSources(); rc != 0 {
		t.Errorf("cmdSources = %d, want 0", rc)
	}
}

// --- Sync retry ---------------------------------------------------------------

func TestCmdSyncRetryThenSucceeds(t *testing.T) {
	dir := t.TempDir()
	dataFile := filepath.Join(dir, "bids.json")
	if err := writeJSONAtomic(dataFile, []Bid{}); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BIDFIND_DATA", dataFile)

	oldFetcher := lapacFetcher
	oldSleep := syncSleep
	syncSleep = func(time.Duration) {}
	defer func() { lapacFetcher = oldFetcher; syncSleep = oldSleep }()

	calls := 0
	loc, _ := time.LoadLocation("America/Chicago")
	lapacFetcher = func() ([]lapacRow, int, error) {
		calls++
		if calls < 3 {
			return nil, 0, errors.New("transient network blip")
		}
		return []lapacRow{{ID: "1000000041", Title: "Road Salt", Due: time.Date(2027, 3, 20, 14, 0, 0, 0, loc)}}, 0, nil
	}
	if rc := cmdSync(nil, testToday()); rc != 0 {
		t.Fatalf("cmdSync after retries = %d, want 0", rc)
	}
	if calls != 3 {
		t.Errorf("fetcher calls = %d, want 3", calls)
	}
	bids, err := loadBids()
	if err != nil || len(bids) != 1 || bids[0].ID != "1000000041" {
		t.Fatalf("after retry sync: bids=%v err=%v", bids, err)
	}
	// Success was logged.
	logRaw, err := os.ReadFile(filepath.Join(dir, "sync.log"))
	if err != nil {
		t.Fatalf("sync.log not written: %v", err)
	}
	if !strings.Contains(string(logRaw), "sync ok fetched=1 added=1") {
		t.Errorf("sync.log missing success line: %q", logRaw)
	}
}

func TestCmdSyncPersistentFailureChangesNothing(t *testing.T) {
	dir := t.TempDir()
	dataFile := filepath.Join(dir, "bids.json")
	start := []Bid{{ID: "1000000019", Title: "Water Meters", Status: "open"}}
	if err := writeJSONAtomic(dataFile, start); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BIDFIND_DATA", dataFile)

	oldFetcher := lapacFetcher
	oldSleep := syncSleep
	syncSleep = func(time.Duration) {}
	defer func() { lapacFetcher = oldFetcher; syncSleep = oldSleep }()

	calls := 0
	lapacFetcher = func() ([]lapacRow, int, error) {
		calls++
		return nil, 0, errors.New("connection refused")
	}
	before, _ := os.ReadFile(dataFile)
	if rc := cmdSync(start, testToday()); rc != 1 {
		t.Fatalf("cmdSync persistent failure = %d, want 1", rc)
	}
	if calls != 3 {
		t.Errorf("fetcher calls = %d, want 3 attempts", calls)
	}
	after, _ := os.ReadFile(dataFile)
	if string(before) != string(after) {
		t.Errorf("failed sync changed the data file")
	}
	// Failure recorded in sync-state.json and sync.log.
	state, ok := readSyncState()
	if !ok || state.Error == "" || !strings.Contains(state.Error, "connection refused") {
		t.Errorf("sync-state should record the failure: %+v ok=%v", state, ok)
	}
	if state.LastSync != "" {
		t.Errorf("failed sync must not set LastSync, got %q", state.LastSync)
	}
	logRaw, err := os.ReadFile(filepath.Join(dir, "sync.log"))
	if err != nil {
		t.Fatalf("sync.log not written: %v", err)
	}
	if !strings.Contains(string(logRaw), "sync FAILED") || !strings.Contains(string(logRaw), "connection refused") {
		t.Errorf("sync.log missing failure line: %q", logRaw)
	}
}
