// Deadline / reply-by alert engine.
//
// `bidfind alerts [--days N] [--strict]` prints one digest over the
// bids in use (live store, or the labeled sample fallback):
//
//   - SAME-DAY / OVERDUE warnings first: bids due today or already
//     past due, and supplier reply-by dates that are today or past.
//     These are the ones that lose bids when they sit unseen.
//   - Reply-by dates coming up inside the window.
//   - Bid deadlines inside the window (default 7 days), each with
//     its reply-by date, or a clearly labeled suggested reply-by
//     (due date minus 2 days) when none is set — a suggestion for
//     the quote request, never a supplier commitment.
//   - Open/target bids with no due date, which no deadline view
//     would otherwise surface.
//
// Only open/target bids alert; closed and no-go bids never do.
// The digest is read-only and sends nothing: scheduling it (cron,
// Task Scheduler) and acting on it stay with the owner. With
// --strict the command exits 3 when any same-day/overdue warning
// exists, so a scheduled run can fail loudly instead of printing
// into the void. Without --strict it always exits 0.
package main

import (
	"flag"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"
)

// suggestedReplyByLead is how many days before the due date a
// supplier reply is suggested when no reply-by date is set.
const suggestedReplyByLead = 2

// replyByDate parses the bid's optional supplier reply-by date
// (RFC3339, same shape as Due).
func (b Bid) replyByDate() (time.Time, bool) {
	if b.ReplyBy == "" {
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339, b.ReplyBy)
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}

// daysUntil is whole calendar days from today to t (negative when
// t is in the past), matching daysLeft's day math.
func daysUntil(today, t time.Time) int {
	ty, tm, td := today.Date()
	yy, ym, yd := t.Date()
	start := time.Date(ty, tm, td, 0, 0, 0, 0, time.Local)
	end := time.Date(yy, ym, yd, 0, 0, 0, 0, time.Local)
	return int(end.Sub(start) / (24 * time.Hour))
}

// suggestedReplyBy returns due-minus-lead for a dated bid.
func (b Bid) suggestedReplyBy() (time.Time, bool) {
	d, ok := b.dueDate()
	if !ok {
		return time.Time{}, false
	}
	return d.AddDate(0, 0, -suggestedReplyByLead), true
}

// alertKind classifies one alert line.
type alertKind string

const (
	alertDueOverdue   alertKind = "due-overdue"
	alertDueToday     alertKind = "due-today"
	alertReplyOverdue alertKind = "reply-by-overdue"
	alertReplyToday   alertKind = "reply-by-today"
	alertReplySoon    alertKind = "reply-by-soon"
	alertDueSoon      alertKind = "due-soon"
	alertUndated      alertKind = "undated"
)

// alert is one digest entry.
type alert struct {
	Kind alertKind
	Bid  Bid
	Days int // days from today to the relevant date (negative = past)
}

// sameDay reports whether the alert needs action today.
func (a alert) sameDay() bool {
	switch a.Kind {
	case alertDueOverdue, alertDueToday, alertReplyOverdue, alertReplyToday:
		return true
	}
	return false
}

// collectAlerts buckets every alertable bid. A bid can appear in
// both a due bucket and a reply-by bucket; that is deliberate, the
// two dates need different actions. Buckets are sorted soonest
// (most overdue) first.
func collectAlerts(bids []Bid, today time.Time, windowDays int) (sameDay, replySoon, dueSoon, undated []alert) {
	for _, b := range bids {
		if b.Status != "open" && b.Status != "target" {
			continue
		}
		if _, ok := b.dueDate(); !ok {
			undated = append(undated, alert{Kind: alertUndated, Bid: b})
		} else {
			n := b.daysLeft(today)
			switch {
			case n < 0:
				sameDay = append(sameDay, alert{Kind: alertDueOverdue, Bid: b, Days: n})
			case n == 0:
				sameDay = append(sameDay, alert{Kind: alertDueToday, Bid: b, Days: n})
			case n <= windowDays:
				dueSoon = append(dueSoon, alert{Kind: alertDueSoon, Bid: b, Days: n})
			}
		}
		if rb, ok := b.replyByDate(); ok {
			n := daysUntil(today, rb)
			switch {
			case n < 0:
				sameDay = append(sameDay, alert{Kind: alertReplyOverdue, Bid: b, Days: n})
			case n == 0:
				sameDay = append(sameDay, alert{Kind: alertReplyToday, Bid: b, Days: n})
			case n <= windowDays:
				replySoon = append(replySoon, alert{Kind: alertReplySoon, Bid: b, Days: n})
			}
		}
	}
	byDays := func(list []alert) {
		sort.SliceStable(list, func(i, j int) bool {
			if list[i].Days != list[j].Days {
				return list[i].Days < list[j].Days
			}
			return list[i].Bid.ID < list[j].Bid.ID
		})
	}
	byDays(sameDay)
	byDays(replySoon)
	byDays(dueSoon)
	sort.SliceStable(undated, func(i, j int) bool { return undated[i].Bid.ID < undated[j].Bid.ID })
	return sameDay, replySoon, dueSoon, undated
}

// alertLine renders one alert with the action it calls for.
func alertLine(a alert, today time.Time) string {
	b := a.Bid
	verdict := specVerdict(b)
	switch a.Kind {
	case alertDueOverdue:
		return fmt.Sprintf("  !! DUE %dd AGO — %s — %s [%s, spec %s]", -a.Days, b.ID, b.Title, b.Status, verdict)
	case alertDueToday:
		d, _ := b.dueDate()
		return fmt.Sprintf("  !! DUE TODAY %s — %s — %s [%s, spec %s]", d.Format("3:04 PM"), b.ID, b.Title, b.Status, verdict)
	case alertReplyOverdue:
		rb, _ := b.replyByDate()
		return fmt.Sprintf("  !! REPLY-BY %s (%dd ago, no price chased yet?) — %s — %s [due %s, spec %s]",
			rb.Format("2006-01-02"), -a.Days, b.ID, b.Title, b.fmtDue(today), verdict)
	case alertReplyToday:
		return fmt.Sprintf("  !! REPLY-BY TODAY — %s — %s [due %s, spec %s]", b.ID, b.Title, b.fmtDue(today), verdict)
	case alertReplySoon:
		rb, _ := b.replyByDate()
		return fmt.Sprintf("  reply-by %s (in %dd) — %s — %s [due %s, spec %s]",
			rb.Format("2006-01-02"), a.Days, b.ID, b.Title, b.fmtDue(today), verdict)
	case alertDueSoon:
		line := fmt.Sprintf("  due %s — %s — %s [%s, spec %s]", b.fmtDue(today), b.ID, b.Title, b.Status, verdict)
		if rb, ok := b.replyByDate(); ok {
			line += fmt.Sprintf(" reply-by %s", rb.Format("2006-01-02"))
		} else if sug, ok := b.suggestedReplyBy(); ok {
			line += fmt.Sprintf(" suggested reply-by %s (due-%dd, not set)", sug.Format("2006-01-02"), suggestedReplyByLead)
		}
		return line
	default: // undated
		return fmt.Sprintf("  no due date — %s — %s [%s, spec %s]", b.ID, b.Title, b.Status, verdict)
	}
}

// alertDigest renders the full digest. It is a pure function of its
// inputs so tests can check it without running the command.
func alertDigest(bids []Bid, today time.Time, windowDays int, label string) (string, int) {
	sameDay, replySoon, dueSoon, undated := collectAlerts(bids, today, windowDays)
	var sb strings.Builder
	fmt.Fprintf(&sb, "ALERTS — %s (window: next %d days)\n", today.Format("2006-01-02"), windowDays)
	fmt.Fprintf(&sb, "  Data: %s\n", label)

	fmt.Fprintf(&sb, "SAME-DAY / OVERDUE (%d):\n", len(sameDay))
	if len(sameDay) == 0 {
		fmt.Fprintf(&sb, "  none — nothing due or reply-by today, nothing overdue\n")
	}
	for _, a := range sameDay {
		fmt.Fprintf(&sb, "%s\n", alertLine(a, today))
	}

	fmt.Fprintf(&sb, "REPLY-BY — next %d days (%d):\n", windowDays, len(replySoon))
	if len(replySoon) == 0 {
		fmt.Fprintf(&sb, "  none\n")
	}
	for _, a := range replySoon {
		fmt.Fprintf(&sb, "%s\n", alertLine(a, today))
	}

	fmt.Fprintf(&sb, "DEADLINES — next %d days (%d):\n", windowDays, len(dueSoon))
	if len(dueSoon) == 0 {
		fmt.Fprintf(&sb, "  none\n")
	}
	for _, a := range dueSoon {
		fmt.Fprintf(&sb, "%s\n", alertLine(a, today))
	}

	if len(undated) > 0 {
		fmt.Fprintf(&sb, "UNDATED open/target (%d) — no deadline can alert on these:\n", len(undated))
		for _, a := range undated {
			fmt.Fprintf(&sb, "%s\n", alertLine(a, today))
		}
	}
	return sb.String(), len(sameDay)
}

// cmdAlerts prints the digest. --strict exits 3 when same-day or
// overdue warnings exist (for scheduled runs); otherwise exit 0.
func cmdAlerts(bids []Bid, today time.Time, label string, args []string) int {
	fs := flag.NewFlagSet("alerts", flag.ContinueOnError)
	days := fs.Int("days", 7, "window in days ahead")
	strict := fs.Bool("strict", false, "exit 3 when same-day/overdue warnings exist")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *days < 0 {
		fmt.Fprintln(os.Stderr, "alerts: --days must be >= 0")
		return 2
	}
	out, sameDay := alertDigest(bids, today, *days, label)
	fmt.Print(out)
	if *strict && sameDay > 0 {
		fmt.Fprintf(os.Stderr, "alerts: %d same-day/overdue warning(s)\n", sameDay)
		return 3
	}
	return 0
}
