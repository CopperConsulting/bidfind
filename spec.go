// Within-spec screening: the agency's locked 7-rules chase test.
//
// A bid is chased only when ALL seven rules hold. Provisional does
// not count: any rule that fails makes the bid NO-GO, and any rule
// that is unread or unverified makes it WATCH only.
//
//  1. Prime-and-subcontractor middleman only (an affiliated
//     operating company may be the subcontractor).
//  2. Full bid document plus all attachments read.
//  3. No prime licence required (none held or pursued; a licensed
//     subcontractor does not fix a prime licence bar).
//  4. No bond / DBE / FAA / dealer-letter / affidavit / insurance
//     requirement that cannot be met in writing before the bid.
//     Zero-capital sharpens this: no bid bond, performance bond,
//     deposit, paid registration, or insurance purchase to qualify.
//  5. Written supplier/subcontractor price in hand, with
//     pay-on-agency-payment and the sub's own insurance confirmed.
//  6. Submission method is doable.
//  7. No invented past performance, no Hudson/Veteran claim, and
//     no splitting work under a threshold.
//
// Evidence lives in the bid record's optional "screening" object.
// Every field is tri-state: true/false when a human has verified it
// from the bid document or a written supplier reply, absent (null)
// when it is still unverified. bidfind never infers a pass from
// silence — absent evidence is UNVERIFIED, never PASS. Keyword
// mentions in notes are surfaced as hints to check, not as verdicts.
//
// Commands:
//
//	bidfind spec <bid-id>            7-rules checklist for one bid
//	bidfind filter --spec chase      only bids passing all seven
//	bidfind filter --spec watch      unverified, nothing failed
//	bidfind filter --spec no-go      at least one rule failed
package main

import (
	"fmt"
	"os"
	"strings"
	"time"
)

// Screening is the human-verified evidence behind the 7 rules.
// Pointer booleans keep "verified false" distinct from "not yet
// checked" (nil). All fields are optional in the JSON record; a bid
// with no screening object is unverified on every rule.
type Screening struct {
	// Rule 1: delivery is prime-and-subcontractor middleman work.
	PrimeSubOK *bool `json:"primeSubOK,omitempty"`
	// Rule 2: full bid doc and every attachment read.
	DocsRead *bool `json:"docsRead,omitempty"`
	// Rule 3: a prime licence is required to bid (true = fail).
	PrimeLicenceRequired *bool `json:"primeLicenceRequired,omitempty"`
	// Rule 4 gates (true = that requirement exists = fail under
	// zero-capital unless separately cleared in writing; this tool
	// treats any present gate as a fail so a human must re-screen).
	BondRequired              *bool `json:"bondRequired,omitempty"`
	DBERequired               *bool `json:"dbeRequired,omitempty"`
	FAARequired               *bool `json:"faaRequired,omitempty"`
	DealerLetterRequired      *bool `json:"dealerLetterRequired,omitempty"`
	AffidavitRequired         *bool `json:"affidavitRequired,omitempty"`
	InsurancePurchaseRequired *bool `json:"insurancePurchaseRequired,omitempty"`
	DepositOrPaidRegistration *bool `json:"depositOrPaidRegistration,omitempty"`
	// Rule 5: written price, pay-on-agency-payment, sub insurance.
	WrittenPrice          *bool `json:"writtenPrice,omitempty"`
	PayOnAgencyPayment    *bool `json:"payOnAgencyPayment,omitempty"`
	SubInsuranceConfirmed *bool `json:"subInsuranceConfirmed,omitempty"`
	// Rule 6: submission method is doable as specified.
	SubmissionDoable *bool `json:"submissionDoable,omitempty"`
	// Rule 7: bid can be written with no invented past performance,
	// no Hudson/Veteran claim, and no threshold splitting.
	ClaimsClean *bool `json:"claimsClean,omitempty"`
}

// RuleState is one rule's outcome.
type RuleState string

const (
	RulePass       RuleState = "PASS"
	RuleFail       RuleState = "FAIL"
	RuleUnverified RuleState = "UNVERIFIED"
)

// SpecVerdict is the overall chase decision for a bid.
type SpecVerdict string

const (
	VerdictChase SpecVerdict = "CHASE"
	VerdictWatch SpecVerdict = "WATCH"
	VerdictNoGo  SpecVerdict = "NO-GO"
)

// RuleResult is one evaluated rule with its evidence note.
type RuleResult struct {
	Number   int
	Name     string
	State    RuleState
	Evidence string
}

// triState renders a *bool evidence field.
func triState(p *bool) string {
	if p == nil {
		return "unverified"
	}
	if *p {
		return "yes"
	}
	return "no"
}

// wantTrue: PASS when verified true, FAIL when verified false.
func wantTrue(p *bool) RuleState {
	if p == nil {
		return RuleUnverified
	}
	if *p {
		return RulePass
	}
	return RuleFail
}

// wantFalse: PASS when verified false, FAIL when verified true.
func wantFalse(p *bool) RuleState {
	if p == nil {
		return RuleUnverified
	}
	if *p {
		return RuleFail
	}
	return RulePass
}

// combine folds sub-checks: any FAIL fails, else any UNVERIFIED
// leaves the rule unverified, else PASS.
func combine(states ...RuleState) RuleState {
	out := RulePass
	for _, s := range states {
		if s == RuleFail {
			return RuleFail
		}
		if s == RuleUnverified {
			out = RuleUnverified
		}
	}
	return out
}

// evaluateSpec applies the 7 rules to a bid's screening evidence.
// A missing screening object means every rule is unverified.
func evaluateSpec(b Bid) ([]RuleResult, SpecVerdict) {
	s := b.Screening
	if s == nil {
		s = &Screening{}
	}
	rules := []RuleResult{
		{
			Number: 1, Name: "Prime-and-sub middleman only",
			State:    wantTrue(s.PrimeSubOK),
			Evidence: "primeSubOK=" + triState(s.PrimeSubOK),
		},
		{
			Number: 2, Name: "Full bid doc + all attachments read",
			State:    wantTrue(s.DocsRead),
			Evidence: "docsRead=" + triState(s.DocsRead),
		},
		{
			Number: 3, Name: "No prime licence required",
			State:    wantFalse(s.PrimeLicenceRequired),
			Evidence: "primeLicenceRequired=" + triState(s.PrimeLicenceRequired),
		},
		{
			Number: 4, Name: "No unmeetable bond/DBE/FAA/dealer-letter/affidavit/insurance gate (zero-capital)",
			State: combine(
				wantFalse(s.BondRequired), wantFalse(s.DBERequired),
				wantFalse(s.FAARequired), wantFalse(s.DealerLetterRequired),
				wantFalse(s.AffidavitRequired), wantFalse(s.InsurancePurchaseRequired),
				wantFalse(s.DepositOrPaidRegistration),
			),
			Evidence: fmt.Sprintf("bond=%s dbe=%s faa=%s dealerLetter=%s affidavit=%s insurancePurchase=%s depositOrPaidRegistration=%s",
				triState(s.BondRequired), triState(s.DBERequired), triState(s.FAARequired),
				triState(s.DealerLetterRequired), triState(s.AffidavitRequired),
				triState(s.InsurancePurchaseRequired), triState(s.DepositOrPaidRegistration)),
		},
		{
			Number: 5, Name: "Written supplier/sub price + pay-on-agency-payment + sub insurance confirmed",
			State: combine(
				wantTrue(s.WrittenPrice), wantTrue(s.PayOnAgencyPayment),
				wantTrue(s.SubInsuranceConfirmed),
			),
			Evidence: fmt.Sprintf("writtenPrice=%s payOnAgencyPayment=%s subInsuranceConfirmed=%s",
				triState(s.WrittenPrice), triState(s.PayOnAgencyPayment), triState(s.SubInsuranceConfirmed)),
		},
		{
			Number: 6, Name: "Submission method doable",
			State:    wantTrue(s.SubmissionDoable),
			Evidence: "submissionDoable=" + triState(s.SubmissionDoable),
		},
		{
			Number: 7, Name: "No invented past performance / Hudson / Veteran claim / threshold splitting",
			State:    wantTrue(s.ClaimsClean),
			Evidence: "claimsClean=" + triState(s.ClaimsClean),
		},
	}
	verdict := VerdictChase
	for _, r := range rules {
		if r.State == RuleFail {
			verdict = VerdictNoGo
			break
		}
		if r.State == RuleUnverified {
			verdict = VerdictWatch
		}
	}
	return rules, verdict
}

// specVerdict is the verdict only (filter/prep/alerts).
func specVerdict(b Bid) SpecVerdict {
	_, v := evaluateSpec(b)
	return v
}

// specHints surfaces gate keywords mentioned in the notes as things
// a human still has to verify. Hints never change a verdict: a
// mention is not proof a gate exists, and silence is not proof it
// does not.
func specHints(b Bid) []string {
	keywords := []struct{ word, hint string }{
		{"bond", "notes mention a bond — verify rule 4 from the bid doc"},
		{"licen", "notes mention a licence — verify rule 3 (prime bar) from the bid doc"},
		{"insurance", "notes mention insurance — verify rules 4 and 5 in writing"},
		{"dbe", "notes mention DBE — verify rule 4 from the bid doc"},
		{"dealer letter", "notes mention a dealer letter — verify rule 4 from the bid doc"},
		{"affidavit", "notes mention an affidavit — verify rule 4 from the bid doc"},
		{"faa", "notes mention FAA — verify rule 4 from the bid doc"},
		{"[list]", "listing only — bid doc not read yet (rule 2 unverified)"},
	}
	notes := strings.ToLower(b.Notes)
	var out []string
	for _, k := range keywords {
		if strings.Contains(notes, k.word) {
			out = append(out, k.hint)
		}
	}
	return out
}

// specChecklist renders the 7-rules checklist for one bid.
func specChecklist(b Bid, today time.Time, label string) string {
	rules, verdict := evaluateSpec(b)
	var sb strings.Builder
	fmt.Fprintf(&sb, "SPEC — %s — %s\n", b.ID, b.Title)
	fmt.Fprintf(&sb, "  Data: %s\n", label)
	fmt.Fprintf(&sb, "  Status: %s   Due: %s\n", b.Status, b.fmtDue(today))
	for _, r := range rules {
		fmt.Fprintf(&sb, "  [%s] %d. %s\n", r.State, r.Number, r.Name)
		fmt.Fprintf(&sb, "       evidence: %s\n", r.Evidence)
	}
	for _, h := range specHints(b) {
		fmt.Fprintf(&sb, "  hint: %s\n", h)
	}
	switch verdict {
	case VerdictChase:
		fmt.Fprintf(&sb, "  Verdict: CHASE — all 7 rules pass on verified evidence. Owner approval is still required before any bid is submitted.\n")
	case VerdictWatch:
		fmt.Fprintf(&sb, "  Verdict: WATCH — no rule failed, but at least one is unverified. Provisional does not count; do not chase until every rule passes.\n")
	case VerdictNoGo:
		fmt.Fprintf(&sb, "  Verdict: NO-GO — at least one rule failed on verified evidence.\n")
	}
	return sb.String()
}

// cmdSpec prints the checklist for args[0].
// Returns 2 for a missing/extra id argument, 1 when not found.
func cmdSpec(bids []Bid, today time.Time, label string, args []string) int {
	if len(args) != 1 {
		fmt.Fprintln(os.Stderr, "spec needs one bid id: bidfind spec <bid-id>")
		return 2
	}
	b, ok := findBid(bids, args[0])
	if !ok {
		fmt.Fprintf(os.Stderr, "no bid with id %q (%d entries)\n", args[0], len(bids))
		return 1
	}
	fmt.Print(specChecklist(b, today, label))
	return 0
}
