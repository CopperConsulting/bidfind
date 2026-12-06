// `bidfind ai ...` — clearly-labeled AI assistance, rules-based by
// default. Every AI command's output starts with the review label
// (see ai.Header) and a mode line; nothing it prints is submitted,
// sent, or filed anywhere, and this tool contains no email-sending
// code at all.
//
//   - ai summarize <bid-id> — plain-language summary from the bid
//     record plus the referenced ops research file (read-only).
//   - ai match [--capabilities <file>] — rank bids by fit against the
//     capability profile.
//   - ai risks [<bid-id>] — flag within-spec risks, with evidence.
//   - ai draft <bid-id> — draft a supplier quote-request email.
//
// LLM mode is pluggable via the ai.Provider interface. Until the
// owner adds a key (BIDFIND_AI_PROVIDER + BIDFIND_AI_API_KEY), the
// commands run rules-based and say so; the LLM-enhanced output shows
// "needs an API key — add yours to enable" instead of failing or
// faking output. The key value is never logged or printed.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"bidfind/ai"
)

// toBidView converts a Bid to the AI layer's view, with days left
// computed against today.
func toBidView(b Bid, today time.Time) ai.BidView {
	_, ok := b.dueDate()
	return ai.BidView{
		ID:         b.ID,
		Title:      b.Title,
		Agency:     b.Agency,
		Due:        b.Due,
		Status:     b.Status,
		Kind:       b.Kind,
		Notes:      b.Notes,
		File:       b.File,
		Priority:   b.Priority,
		DaysLeft:   b.daysLeft(today),
		HasDueDate: ok,
	}
}

// opsRoot returns the ops tree used for read-only bid-doc lookups:
// BIDFIND_OPS_ROOT when set, else ~/workspace/ops-seed.
func opsRoot() string {
	if p := os.Getenv("BIDFIND_OPS_ROOT"); p != "" {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, "workspace", "ops-seed")
}

// readOpsDoc reads the file a bid record points at, read-only, from
// under the ops root. It returns the text, whether it was found, and
// the display path. A missing file is a finding, not an error: the
// caller reports it in the summary.
func readOpsDoc(b Bid) (string, bool, string) {
	if b.File == "" {
		return "", false, ""
	}
	root := opsRoot()
	var full string
	if filepath.IsAbs(b.File) {
		full = b.File
	} else {
		full = filepath.Join(root, b.File)
	}
	// Stay inside the ops root (no path-traversal reads).
	if root != "" {
		cleanRoot, _ := filepath.Abs(root)
		cleanFull, _ := filepath.Abs(full)
		if cleanRoot != "" && cleanFull != cleanRoot && !strings.HasPrefix(cleanFull, cleanRoot+string(filepath.Separator)) {
			return "", false, b.File
		}
	}
	raw, err := os.ReadFile(full)
	if err != nil {
		return "", false, b.File
	}
	return string(raw), true, b.File
}

func aiUsage() int {
	fmt.Fprintln(os.Stderr, `ai usage:
  bidfind ai summarize <bid-id>
  bidfind ai match [--capabilities <file.json>]
  bidfind ai risks [<bid-id>]
  bidfind ai draft <bid-id>`)
	return 2
}

// cmdAI dispatches the ai subcommands. It prints the review label
// block first for every AI output.
func cmdAI(bids []Bid, today time.Time, args []string) int {
	if len(args) == 0 {
		return aiUsage()
	}
	provider := ai.SelectProvider()
	switch args[0] {
	case "summarize":
		if len(args) != 2 {
			fmt.Fprintln(os.Stderr, "ai summarize needs a bid id: bidfind ai summarize <bid-id>")
			return 2
		}
		b, ok := findBid(bids, args[1])
		if !ok {
			fmt.Fprintf(os.Stderr, "no bid with id %q (%d entries)\n", args[1], len(bids))
			return 1
		}
		docText, docFound, docPath := readOpsDoc(b)
		fmt.Print(ai.Header(provider))
		fmt.Print(ai.Summarize(toBidView(b, today), docText, docFound, docPath))
		return 0
	case "match":
		fs := flag.NewFlagSet("ai match", flag.ContinueOnError)
		fs.SetOutput(os.Stderr)
		capsFile := fs.String("capabilities", "", "JSON capabilities override file")
		if err := fs.Parse(args[1:]); err != nil {
			return 2
		}
		caps := ai.DefaultCapabilities()
		if *capsFile != "" {
			var err error
			caps, err = ai.LoadCapabilities(*capsFile)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
		}
		var views []ai.BidView
		for _, b := range bids {
			views = append(views, toBidView(b, today))
		}
		fmt.Print(ai.Header(provider))
		fmt.Printf("MATCH — ranked by fit against the capability profile\n")
		fmt.Printf("  Profile: %s; NAICS %s; %d full-time employee(s); middleman-only; no contractor licence; zero-capital entry only; prefers $%d–$%d, up to $%d\n",
			strings.Join(caps.Services, ", "), strings.Join(caps.NAICS, ", "),
			caps.EmployeesFullTime, caps.PreferMinUSD, caps.PreferMaxUSD, caps.MaxUSD)
		for i, r := range ai.Match(views, caps) {
			fmt.Printf("  %2d. [%3d] %s — %s\n      reason: %s\n", i+1, r.Score, r.Bid.ID, r.Bid.Title, r.Reason)
		}
		return 0
	case "risks":
		if len(args) > 2 {
			fmt.Fprintln(os.Stderr, "ai risks takes at most one bid id: bidfind ai risks [<bid-id>]")
			return 2
		}
		fmt.Print(ai.Header(provider))
		if len(args) == 2 {
			b, ok := findBid(bids, args[1])
			if !ok {
				fmt.Fprintf(os.Stderr, "no bid with id %q (%d entries)\n", args[1], len(bids))
				return 1
			}
			printRisks(b, today)
			return 0
		}
		flagged, clean := 0, 0
		for _, b := range bids {
			if len(ai.Risks(toBidView(b, today))) > 0 {
				flagged++
				printRisks(b, today)
			} else {
				clean++
			}
		}
		fmt.Printf("RISKS — %d bid(s) flagged, %d clean of the rules checks\n", flagged, clean)
		return 0
	case "draft":
		if len(args) != 2 {
			fmt.Fprintln(os.Stderr, "ai draft needs a bid id: bidfind ai draft <bid-id>")
			return 2
		}
		b, ok := findBid(bids, args[1])
		if !ok {
			fmt.Fprintf(os.Stderr, "no bid with id %q (%d entries)\n", args[1], len(bids))
			return 1
		}
		fmt.Print(ai.Header(provider))
		fmt.Print(ai.Draft(toBidView(b, today)))
		return 0
	default:
		fmt.Fprintf(os.Stderr, "unknown ai command %q\n", args[0])
		return aiUsage()
	}
}

func printRisks(b Bid, today time.Time) {
	risks := ai.Risks(toBidView(b, today))
	fmt.Printf("RISKS — %s — %s\n", b.ID, b.Title)
	if len(risks) == 0 {
		fmt.Printf("  none flagged by the rules checks\n")
		return
	}
	for _, r := range risks {
		fmt.Printf("  - %s\n    evidence: %s\n", r.Flag, r.Evidence)
	}
}
