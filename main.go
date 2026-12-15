// Command bidfind is the day-to-day bid tool for Copper Consulting Agency
// (Baton Rouge, LA): it searches, filters, and preps Louisiana government
// bid listings across the agency's procurement portals.
//
// Two data modes, always labeled in the output:
//
//   - LIVE DATA: BIDFIND_DATA points at a live bids file in the ops shape
//     (one JSON array of bids). That file is the agency's real pipeline —
//     it can hold bids from any portal. `bidfind sync` keeps it current
//     from LaPAC. This is the real mode.
//   - SAMPLE DATA: BIDFIND_DATA unset, the bundled data/bids.json is used.
//     Invented sample listings for offline demonstration only — not real
//     solicitations, not real clients, not past performance.
//
// Usage:
//
//	bidfind list
//	bidfind search <words...>
//	bidfind filter [--status open] [--days 7] [--agency TRDA] [--query <q>]
//	bidfind deadlines [--days N]
//	bidfind alerts [--days N] [--strict]
//	bidfind spec <bid-id>
//	bidfind prep <bid-id>
//	bidfind status
//	bidfind sources
//	bidfind import <bids-file.json>
//	bidfind import-html --source <id> <listing.html>
//	bidfind dedupe
//	bidfind sync
//	bidfind sync-status
//	bidfind ai summarize <bid-id>
//	bidfind ai match [--capabilities <file.json>]
//	bidfind ai risks [<bid-id>]
//	bidfind ai draft <bid-id>
//
// `bidfind sync` needs a live data file and network access to LaPAC.
// Nothing in this tool submits a bid anywhere, sends email, or logs
// in to any portal.
package main

import (
	_ "embed"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"sort"
	"time"
)

//go:embed data/bids.json
var sampleData []byte

// Bid is one bid listing. Due is RFC3339 (e.g. 2027-03-08T10:00:00-06:00).
// Priority is optional (live pipeline only; a boolean flag marking a
// priority bid); it is preserved on sync round-trips so sync never
// drops a field from the live file.
type Bid struct {
	Agency   string `json:"agency"`
	Due      string `json:"due"`
	File     string `json:"file"`
	ID       string `json:"id"`
	Kind     string `json:"kind"`
	Notes    string `json:"notes"`
	Priority bool   `json:"priority,omitempty"`
	Status   string `json:"status"` // open, target, closed-unknown, no-go
	Title    string `json:"title"`
	// Source is the registry id the bid arrived from (lapac,
	// central-bidding, ms-magic, al-buys, bidnet-ms, bidnet-al,
	// ...). Optional; older records have none.
	Source string `json:"source,omitempty"`
	// ReplyBy is the supplier/subcontractor reply-by date (RFC3339)
	// asked for in the quote request. Optional.
	ReplyBy string `json:"replyBy,omitempty"`
	// Screening is the human-verified within-spec evidence behind
	// the 7 rules (see spec.go). Optional; absent = unverified.
	Screening *Screening `json:"screening,omitempty"`
}

func (b Bid) dueDate() (time.Time, bool) {
	if b.Due == "" {
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339, b.Due)
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}

// daysLeft is whole days from today (local) to the due date.
// It returns a very negative number when the due date is unknown.
func (b Bid) daysLeft(today time.Time) int {
	d, ok := b.dueDate()
	if !ok {
		return -1 << 30
	}
	dy, dm, dd := d.Date()
	ty, tm, td := today.Date()
	start := time.Date(ty, tm, td, 0, 0, 0, 0, time.Local)
	end := time.Date(dy, dm, dd, 0, 0, 0, 0, time.Local)
	return int(end.Sub(start) / (24 * time.Hour))
}

func (b Bid) fmtDue(today time.Time) string {
	d, ok := b.dueDate()
	if !ok {
		return "no due date"
	}
	n := b.daysLeft(today)
	switch {
	case n < 0:
		return fmt.Sprintf("%s (%dd ago)", d.Format("2006-01-02"), -n)
	case n == 0:
		return fmt.Sprintf("%s (TODAY)", d.Format("2006-01-02"))
	default:
		return fmt.Sprintf("%s (in %dd)", d.Format("2006-01-02"), n)
	}
}

// loadBids parses the data in use: the resolved live store
// (BIDFIND_DATA, or data/live-bids.json next to the binary), or the
// bundled sample data when no live store resolves.
func loadBids() ([]Bid, error) {
	raw := sampleData
	if p := dataPath(); p != "" {
		b, err := os.ReadFile(p)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", p, err)
		}
		raw = b
	}
	var bids []Bid
	if err := json.Unmarshal(raw, &bids); err != nil {
		return nil, fmt.Errorf("parse bids data: %w", err)
	}
	return bids, nil
}

// dataLabel names the data mode in use, with the entry count. Live data
// is the real pipeline file; sample data is the bundled offline fallback.
func dataLabel(n int) string {
	if p := dataPath(); p != "" {
		return fmt.Sprintf("LIVE DATA — %d entries (%s)", n, p)
	}
	return fmt.Sprintf("SAMPLE DATA — %d entries (bundled sample; not real solicitations)", n)
}

func printDataSource(n int) {
	fmt.Printf("Data: %s\n", dataLabel(n))
}

func sortByDue(bids []Bid) {
	sort.SliceStable(bids, func(i, j int) bool {
		di, oki := bids[i].dueDate()
		dj, okj := bids[j].dueDate()
		if oki && okj {
			return di.Before(dj)
		}
		return oki // dated bids sort before undated ones
	})
}

func cmdList(bids []Bid, today time.Time) {
	sortByDue(bids)
	fmt.Printf("BIDS — %d listings\n", len(bids))
	printDataSource(len(bids))
	for _, b := range bids {
		printBidLine(b, today)
	}
	if dataPath() == "" {
		fmt.Println("Note: sample data only — not real solicitations.")
	}
}

func cmdDeadlines(bids []Bid, today time.Time, days int) {
	var upcoming []Bid
	for _, b := range bids {
		if b.Status != "open" && b.Status != "target" {
			continue
		}
		n := b.daysLeft(today)
		if n >= 0 && n <= days {
			upcoming = append(upcoming, b)
		}
	}
	sortByDue(upcoming)
	fmt.Printf("DEADLINES — next %d days (%s)\n", days, today.Format("2006-01-02"))
	printDataSource(len(bids))
	if len(upcoming) == 0 {
		fmt.Println("  none")
		return
	}
	for _, b := range upcoming {
		fmt.Printf("  %-26s %s — %s\n", b.fmtDue(today), b.ID, b.Title)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, `bidfind — Louisiana bid tool (Copper Consulting Agency)
usage:
  bidfind list
  bidfind search <words...>
  bidfind filter [--status open] [--days 7] [--agency TRDA] [--query <q>]
  bidfind deadlines [--days N]
  bidfind alerts [--days N] [--strict]
  bidfind spec <bid-id>
  bidfind prep <bid-id>
  bidfind status
  bidfind sources
  bidfind import <bids-file.json>
  bidfind import-html --source <id> <listing.html>
  bidfind dedupe
  bidfind sync
  bidfind sync-status
  bidfind ai summarize <bid-id>
  bidfind ai match [--capabilities <file.json>]
  bidfind ai risks [<bid-id>]
  bidfind ai draft <bid-id>
data:
  live store (default): data/live-bids.json next to the bidfind binary
  BIDFIND_DATA=<path to live bids JSON> overrides the default live store
  (unset + no live store = bundled SAMPLE DATA, offline fallback only)`)
}

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	// `sources` needs no data at all; answer it before loading bids so
	// it works even before the live store exists.
	if os.Args[1] == "sources" {
		os.Exit(cmdSources())
	}
	// `sync` and `import` may start a fresh live file that does not
	// exist yet.
	var bids []Bid
	if (os.Args[1] == "sync" || os.Args[1] == "import" || os.Args[1] == "import-html") && dataPath() != "" {
		if _, err := os.Stat(dataPath()); os.IsNotExist(err) {
			bids = nil
		} else {
			var err error
			bids, err = loadBids()
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
		}
	} else {
		var err error
		bids, err = loadBids()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	// Stale-data warning on every data command, in live mode only.
	// It goes to stderr so stdout stays parseable.
	warnIfStale()
	today := time.Now()
	switch os.Args[1] {
	case "list":
		cmdList(bids, today)
	case "search":
		os.Exit(cmdSearch(bids, today, os.Args[2:]))
	case "filter":
		fs := flag.NewFlagSet("filter", flag.ExitOnError)
		status := fs.String("status", "", "comma-separated statuses, e.g. open,target")
		days := fs.Int("days", -1, "due within N days")
		agency := fs.String("agency", "", "comma-separated agency substrings, e.g. TRDA")
		query := fs.String("query", "", "words that must all match")
		spec := fs.String("spec", "", "within-spec verdict: chase, watch, or no-go")
		_ = fs.Parse(os.Args[2:])
		if *spec != "" && *spec != "chase" && *spec != "watch" && *spec != "no-go" {
			fmt.Fprintln(os.Stderr, "filter: --spec must be chase, watch, or no-go")
			os.Exit(2)
		}
		cmdFilter(bids, today, Filters{
			Statuses: splitList(*status),
			Days:     *days,
			Agencies: splitList(*agency),
			Query:    *query,
			Spec:     *spec,
		})
	case "deadlines":
		fs := flag.NewFlagSet("deadlines", flag.ExitOnError)
		days := fs.Int("days", 7, "days ahead to show")
		_ = fs.Parse(os.Args[2:])
		cmdDeadlines(bids, today, *days)
	case "alerts":
		os.Exit(cmdAlerts(bids, today, dataLabel(len(bids)), os.Args[2:]))
	case "spec":
		os.Exit(cmdSpec(bids, today, dataLabel(len(bids)), os.Args[2:]))
	case "dedupe":
		os.Exit(cmdDedupe(bids, today, dataLabel(len(bids))))
	case "prep":
		os.Exit(cmdPrep(bids, today, dataLabel(len(bids)), os.Args[2:]))
	case "status":
		os.Exit(cmdStatus(bids, today))
	case "import":
		os.Exit(cmdImport(bids, os.Args[2:]))
	case "import-html":
		os.Exit(cmdImportHTML(bids, today, os.Args[2:]))
	case "sync":
		os.Exit(cmdSync(bids, today))
	case "sync-status":
		os.Exit(cmdSyncStatus())
	case "ai":
		os.Exit(cmdAI(bids, today, os.Args[2:]))
	default:
		usage()
		os.Exit(2)
	}
}
