// Data-store resolution, sync freshness, and sync-state/log paths.
//
// Resolution order (documented in README.md):
//  1. BIDFIND_DATA, when set — explicit override (e.g. the agency's
//     live pipeline file, or a scratch file for testing).
//  2. data/live-bids.json next to the built bidfind binary, when that
//     file exists — the default live store. This is what makes
//     `./bidfind sync` work with no env vars set.
//  3. Otherwise the bundled sample data (//go:embed data/bids.json),
//     clearly labeled SAMPLE DATA, never written to.
//
// The tool never silently falls back to sample data on a live failure:
// when a live store resolves, every command uses it, and a failed sync
// changes nothing.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// exeDirFunc returns the directory holding the running binary. It is a
// variable so tests can point the default-store lookup at a temp dir.
var exeDirFunc = func() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return filepath.Dir(exe)
}

// defaultLivePath is data/live-bids.json next to the binary, or "" when
// there is no binary directory to resolve against.
func defaultLivePath() string {
	dir := exeDirFunc()
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, "data", "live-bids.json")
}

// resolveDataPath implements the resolution order above. It returns ""
// when the bundled sample data is in use.
func resolveDataPath() string {
	if p := os.Getenv("BIDFIND_DATA"); p != "" {
		return p
	}
	if p := defaultLivePath(); p != "" {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

// dataPath returns the live data file in use, or "" for sample mode.
func dataPath() string {
	return resolveDataPath()
}

// isOpsSeedPath reports whether p lives under the agency's ops-seed
// tree. Sync state and logs are never written there: that tree is
// read-only for this tool (import reads it, sync never writes to it).
func isOpsSeedPath(p string) bool {
	if p == "" {
		return false
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		abs = p
	}
	return strings.Contains(abs, string(filepath.Separator)+"ops-seed"+string(filepath.Separator))
}

// stateLogDir is where sync-state.json and sync.log live: next to the
// data file, except when the data file is inside ops-seed, in which
// case they live in the product's own data/ directory instead.
func stateLogDir() string {
	if p := dataPath(); p != "" && !isOpsSeedPath(p) {
		return filepath.Dir(p)
	}
	if p := defaultLivePath(); p != "" {
		return filepath.Dir(p)
	}
	if dir := exeDirFunc(); dir != "" {
		return filepath.Join(dir, "data")
	}
	return "data"
}

func syncStatePath() string {
	return filepath.Join(stateLogDir(), "sync-state.json")
}

func syncLogPath() string {
	return filepath.Join(stateLogDir(), "sync.log")
}

// readSyncState reads the recorded sync state, if any.
func readSyncState() (SyncState, bool) {
	var state SyncState
	raw, err := os.ReadFile(syncStatePath())
	if err != nil {
		return state, false
	}
	if err := json.Unmarshal(raw, &state); err != nil {
		return SyncState{}, false
	}
	return state, true
}

// lastSyncAt returns the last successful sync time, if recorded and
// parseable.
func lastSyncAt() (time.Time, bool) {
	state, ok := readSyncState()
	if !ok || state.LastSync == "" {
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339, state.LastSync)
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}

// staleMaxAge is the freshness bar: live data older than this counts
// as stale.
const staleMaxAge = 24 * time.Hour

// stalenessAt reports whether the live store is stale at now, and why.
// Sample mode is never stale (it is not live data). A live store with
// no recorded sync, or a last sync older than 24h, is stale.
func stalenessAt(now time.Time) (stale bool, why string) {
	if dataPath() == "" {
		return false, ""
	}
	last, ok := lastSyncAt()
	if !ok {
		return true, "never synced"
	}
	age := now.Sub(last)
	if age > staleMaxAge {
		return true, fmt.Sprintf("last sync %s (%s ago)", last.Format(time.RFC3339), age.Round(time.Minute))
	}
	return false, ""
}

// warnIfStale prints the stale-data warning to stderr in live mode
// when the data is stale. Stdout stays parseable.
func warnIfStale() {
	if stale, why := stalenessAt(time.Now()); stale {
		fmt.Fprintf(os.Stderr, "WARNING: live data is stale (%s) — run `bidfind sync` to refresh it\n", why)
	}
}

// appendSyncLog appends one line to sync.log (creating it and its
// directory if needed). A log failure is reported on stderr but never
// fails the command that logged.
func appendSyncLog(line string) {
	path := syncLogPath()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		fmt.Fprintf(os.Stderr, "sync log warning: mkdir %s: %v\n", filepath.Dir(path), err)
		return
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		fmt.Fprintf(os.Stderr, "sync log warning: open %s: %v\n", path, err)
		return
	}
	defer f.Close()
	if _, err := f.WriteString(line + "\n"); err != nil {
		fmt.Fprintf(os.Stderr, "sync log warning: write %s: %v\n", path, err)
	}
}
