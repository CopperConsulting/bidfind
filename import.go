// `bidfind import <path>` merges an ops-shape bids JSON file into the
// live store. It is the honest bridge for the login-gated portals
// (BidNet Direct, BidExpress, Source Louisiana / SupplierOne): those
// portals are exported by hand from a logged-in session, then imported
// here. Import adds entries whose id is unknown, preserving their
// incoming status/kind/notes/file/priority exactly, and never
// overwrites an existing entry. It refuses to run in sample mode.
package main

import (
	"encoding/json"
	"fmt"
	"os"
)

// mergeImportedBids folds incoming bids into existing: genuinely
// new bids are appended unchanged; cross-source duplicates (same
// normalized id, or same normalized title + due date — see
// dedupe.go) and empty ids are skipped. Existing entries are never
// overwritten. It returns the merged list and added/skipped counts.
func mergeImportedBids(existing, incoming []Bid) ([]Bid, int, int) {
	merged, added, dupes := dedupeMerge(existing, incoming)
	return merged, added, len(dupes)
}

// cmdImport merges the file at args[0] into the live store.
// Returns 2 for a missing/extra argument, 1 for refusal or I/O
// errors, 0 on success.
func cmdImport(bids []Bid, args []string) int {
	if dataPath() == "" {
		fmt.Fprintln(os.Stderr, "import needs a live data file: no live store resolved")
		fmt.Fprintln(os.Stderr, "  (use the default live store: data/live-bids.json next to the bidfind binary,")
		fmt.Fprintln(os.Stderr, "   or set BIDFIND_DATA to a writable bids JSON file)")
		fmt.Fprintln(os.Stderr, "import never writes to the bundled sample data")
		return 1
	}
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "import needs a file: bidfind import <bids-file.json>")
		return 2
	}
	if len(args) > 1 {
		fmt.Fprintln(os.Stderr, "import takes one file: bidfind import <bids-file.json>")
		return 2
	}
	raw, err := os.ReadFile(args[0])
	if err != nil {
		fmt.Fprintf(os.Stderr, "import: read %s: %v\n", args[0], err)
		return 1
	}
	var incoming []Bid
	if err := json.Unmarshal(raw, &incoming); err != nil {
		fmt.Fprintf(os.Stderr, "import: parse %s: %v\n", args[0], err)
		return 1
	}
	merged, added, skipped := mergeImportedBids(bids, incoming)
	if added > 0 {
		if err := writeJSONAtomic(dataPath(), merged); err != nil {
			fmt.Fprintf(os.Stderr, "import failed: write %s: %v (data file unchanged)\n", dataPath(), err)
			return 1
		}
	}
	fmt.Printf("IMPORT — %s\n", args[0])
	fmt.Printf("  data file: %s\n", dataPath())
	fmt.Printf("added: %d skipped: %d\n", added, skipped)
	return 0
}
