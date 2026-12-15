// `bidfind prep <bid-id>` prints a bid-work prep sheet for one bid:
// id, title, agency, due date with days left, status, kind, notes,
// and the source file (bid folder README, if any). Read-only — it
// never changes data and never submits anything. It is the sheet to
// work from before opening the bid doc, chasing a supplier price, or
// deciding whether the bid is within spec.
package main

import (
	"fmt"
	"os"
	"strings"
	"time"
)

// findBid returns the bid with the given id (exact match first, then
// case-insensitive), and whether it was found.
func findBid(bids []Bid, id string) (Bid, bool) {
	for _, b := range bids {
		if b.ID == id {
			return b, true
		}
	}
	for _, b := range bids {
		if strings.EqualFold(b.ID, id) {
			return b, true
		}
	}
	return Bid{}, false
}

// prepSheet renders the prep sheet for one bid.
func prepSheet(b Bid, today time.Time, label string) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "PREP — %s\n", b.ID)
	fmt.Fprintf(&sb, "  Data: %s\n", label)
	fmt.Fprintf(&sb, "  Title: %s\n", b.Title)
	fmt.Fprintf(&sb, "  Agency: %s\n", b.Agency)
	if d, ok := b.dueDate(); ok {
		fmt.Fprintf(&sb, "  Due: %s (%s)\n", d.Format("2006-01-02 3:04 PM"), b.Due)
	} else {
		fmt.Fprintf(&sb, "  Due: no due date\n")
	}
	fmt.Fprintf(&sb, "  Days left: %s\n", daysLeftText(b, today))
	fmt.Fprintf(&sb, "  Status: %s\n", b.Status)
	fmt.Fprintf(&sb, "  Kind: %s\n", b.Kind)
	fmt.Fprintf(&sb, "  Notes: %s\n", b.Notes)
	if b.File != "" {
		fmt.Fprintf(&sb, "  Source file: %s\n", b.File)
	} else {
		fmt.Fprintf(&sb, "  Source file: (none — no bid folder on file)\n")
	}
	if b.Priority {
		fmt.Fprintf(&sb, "  Priority: flagged priority bid\n")
	}
	if b.Source != "" {
		fmt.Fprintf(&sb, "  Source: %s\n", b.Source)
	}
	if rb, ok := b.replyByDate(); ok {
		fmt.Fprintf(&sb, "  Supplier reply-by: %s (%s)\n", rb.Format("2006-01-02"), b.ReplyBy)
	} else if sug, ok := b.suggestedReplyBy(); ok {
		fmt.Fprintf(&sb, "  Supplier reply-by: not set (suggested %s, due-%dd)\n", sug.Format("2006-01-02"), suggestedReplyByLead)
	}
	fmt.Fprintf(&sb, "  Within-spec: %s (run \"bidfind spec %s\" for the 7-rules checklist)\n", specVerdict(b), b.ID)
	return sb.String()
}

// daysLeftText renders days left in words ("in 2 days", "TODAY",
// "5 days ago", "unknown").
func daysLeftText(b Bid, today time.Time) string {
	if _, ok := b.dueDate(); !ok {
		return "unknown (no due date)"
	}
	n := b.daysLeft(today)
	switch {
	case n < 0:
		return fmt.Sprintf("%d days ago (past due)", -n)
	case n == 0:
		return "TODAY"
	case n == 1:
		return "in 1 day"
	default:
		return fmt.Sprintf("in %d days", n)
	}
}

// cmdPrep prints the prep sheet for args[0], or an error.
// Returns 2 for a missing id argument, 1 when the id is not found.
func cmdPrep(bids []Bid, today time.Time, label string, args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "prep needs a bid id: bidfind prep <bid-id>")
		return 2
	}
	if len(args) > 1 {
		fmt.Fprintln(os.Stderr, "prep takes one bid id: bidfind prep <bid-id>")
		return 2
	}
	b, ok := findBid(bids, args[0])
	if !ok {
		fmt.Fprintf(os.Stderr, "no bid with id %q (%d entries)\n", args[0], len(bids))
		return 1
	}
	fmt.Print(prepSheet(b, today, label))
	return 0
}
