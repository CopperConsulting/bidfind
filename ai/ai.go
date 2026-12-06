// Package ai is the AI assistance layer for bidfind.
//
// Every output it produces is a labeled draft for human review — it
// never submits, sends, or files anything, and it never invents
// prices, past performance, or qualifications.
//
// Provider model (pluggable, works without a key):
//
//   - RulesProvider (default): deterministic, rules-based analysis over
//     the bid record and any referenced bid doc. No network, no key,
//     fully testable. Selected when BIDFIND_AI_PROVIDER is unset.
//   - StubProvider: stands in for a future LLM backend. It never calls
//     any API and never spends anything. When a provider is requested
//     but no key is configured it reports, in plain words, that an API
//     key is needed and exactly what to set
//     (BIDFIND_AI_PROVIDER + BIDFIND_AI_API_KEY, provider TBD). When a
//     key is set, it reports that no LLM backend is implemented yet.
//     The key value is never logged, printed, or included in any
//     message — it is only checked for emptiness.
//
// Adding your AI key (owner, at runtime): set BIDFIND_AI_PROVIDER to
// the provider name and BIDFIND_AI_API_KEY to your key in the shell
// that runs bidfind. The key is never stored in the repo and never
// written to any file by this tool.
package ai

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
)

// ReviewLabel heads every AI output. It must be the first line.
const ReviewLabel = "AI DRAFT — FOR HUMAN REVIEW ONLY — not submitted, not sent, not part of any bid"

// NeedsKeyMessage is the wording shown when LLM enhancement is
// requested but no API key is configured.
const NeedsKeyMessage = "needs an API key — add yours to enable"

// BidView is the bid record as the AI layer sees it. DaysLeft is whole
// days from today to the due date (negative when past due); HasDueDate
// is false when the record carries no parseable due date.
type BidView struct {
	ID         string
	Title      string
	Agency     string
	Due        string // RFC3339, as stored
	Status     string
	Kind       string
	Notes      string
	File       string
	Priority   bool
	DaysLeft   int
	HasDueDate bool
}

// Provider is a pluggable AI backend. Enhance is the LLM hook: it
// returns enhanced text for a task, or an error explaining what is
// missing. The rules-based provider has no LLM enhancement; the stub
// provider explains what is needed instead of calling anything.
type Provider interface {
	// Name identifies the provider (e.g. "rules-based").
	Name() string
	// ModeLine is the one-line mode statement printed under the label.
	ModeLine() string
	// LLMNote, when non-empty, is an extra line printed under the mode
	// line (e.g. the needs-key notice). Empty for rules-based mode.
	LLMNote() string
	// Enhance asks the backend for LLM text. It never invents output
	// when no backend is configured.
	Enhance(task, input string) (string, error)
}

// RulesProvider is the default: deterministic rules-based analysis.
// No network, no key.
type RulesProvider struct{}

func (RulesProvider) Name() string     { return "rules-based" }
func (RulesProvider) ModeLine() string { return "Mode: rules-based (no AI provider configured)" }
func (RulesProvider) LLMNote() string  { return "" }
func (RulesProvider) Enhance(task, input string) (string, error) {
	return "", errors.New("rules-based mode has no LLM enhancement — " + NeedsKeyMessage + " (set BIDFIND_AI_PROVIDER and BIDFIND_AI_API_KEY); rules-based output is used instead")
}

// StubProvider stands in for a future LLM backend. Requested is the
// provider name from BIDFIND_AI_PROVIDER; KeySet records only whether
// a key was supplied — the key value itself is never stored here.
type StubProvider struct {
	Requested string
	KeySet    bool
}

func (s StubProvider) Name() string { return "llm-stub:" + s.Requested }
func (s StubProvider) ModeLine() string {
	return fmt.Sprintf("Mode: LLM requested (%s) — no LLM backend configured (provider TBD)", s.Requested)
}
func (s StubProvider) LLMNote() string {
	if !s.KeySet {
		return "LLM enhancement: " + NeedsKeyMessage + " (set BIDFIND_AI_PROVIDER and BIDFIND_AI_API_KEY; the key is supplied by the owner at runtime and never stored in the repo)"
	}
	return fmt.Sprintf("LLM enhancement: provider %q requested, but no LLM backend is implemented yet (provider TBD) — rules-based output below; your key was not sent anywhere", s.Requested)
}
func (s StubProvider) Enhance(task, input string) (string, error) {
	if !s.KeySet {
		return "", fmt.Errorf("LLM enhancement %s — set BIDFIND_AI_PROVIDER and BIDFIND_AI_API_KEY to enable it (provider TBD; no key is stored in the repo)", NeedsKeyMessage)
	}
	return "", fmt.Errorf("LLM provider %q is not implemented yet (provider TBD) — rules-based output is used instead; your key was not sent anywhere", s.Requested)
}

// SelectProvider picks the provider from the environment. It reads
// BIDFIND_AI_API_KEY only to test whether it is set; the value is
// never retained, logged, or printed.
func SelectProvider() Provider {
	provider := strings.TrimSpace(os.Getenv("BIDFIND_AI_PROVIDER"))
	if provider == "" {
		return RulesProvider{}
	}
	_, keySet := os.LookupEnv("BIDFIND_AI_API_KEY")
	if v := strings.TrimSpace(os.Getenv("BIDFIND_AI_API_KEY")); v == "" {
		keySet = false
	}
	return StubProvider{Requested: provider, KeySet: keySet}
}

// Header renders the label block that heads every AI command output.
func Header(p Provider) string {
	var sb strings.Builder
	sb.WriteString(ReviewLabel + "\n")
	sb.WriteString(p.ModeLine() + "\n")
	if note := p.LLMNote(); note != "" {
		sb.WriteString(note + "\n")
	}
	return sb.String()
}

// --- Capabilities profile -------------------------------------------------

// Capabilities is the business profile that match ranks bids against.
// It is the built-in default, overridable from a JSON file (see
// LoadCapabilities); the owner edits the file, never the code.
type Capabilities struct {
	Services            []string          `json:"services"`
	NAICS               []string          `json:"naics"`
	LaGovCategories     map[string]string `json:"lagovCategories"`
	EmployeesFullTime   int               `json:"employeesFullTime"`
	MiddlemanOnly       bool              `json:"middlemanOnly"`
	NoContractorLicence bool              `json:"noContractorLicence"`
	ZeroCapitalOnly     bool              `json:"zeroCapitalOnly"`
	PreferMinUSD        int               `json:"preferMinUSD"`
	PreferMaxUSD        int               `json:"preferMaxUSD"`
	MaxUSD              int               `json:"maxUSD"`
}

// DefaultCapabilities is the built-in profile for Copper Consulting
// Agency: professional/technical services, prime-and-sub middleman
// only, no contractor licence, zero-capital entry only, small
// purchases preferred ($25,000–$30,000, up to $60,000).
func DefaultCapabilities() Capabilities {
	return Capabilities{
		Services: []string{"Professional, Scientific and Technical Services"},
		NAICS:    []string{"541990"},
		LaGovCategories: map[string]string{
			"81110000": "Computer Services",
			"81160000": "IT Service Delivery",
			"80100000": "Management Advisory Services",
			"43230000": "Software",
		},
		EmployeesFullTime:   1,
		MiddlemanOnly:       true,
		NoContractorLicence: true,
		ZeroCapitalOnly:     true,
		PreferMinUSD:        25000,
		PreferMaxUSD:        30000,
		MaxUSD:              60000,
	}
}

// LoadCapabilities reads a JSON override file and overlays its
// non-zero fields on the built-in default. Unknown fields are an
// error (a typo in a capability file must not silently do nothing).
func LoadCapabilities(path string) (Capabilities, error) {
	caps := DefaultCapabilities()
	raw, err := os.ReadFile(path)
	if err != nil {
		return caps, fmt.Errorf("read capabilities %s: %w", path, err)
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	var over Capabilities
	if err := dec.Decode(&over); err != nil {
		return caps, fmt.Errorf("parse capabilities %s: %w", path, err)
	}
	if len(over.Services) > 0 {
		caps.Services = over.Services
	}
	if len(over.NAICS) > 0 {
		caps.NAICS = over.NAICS
	}
	if len(over.LaGovCategories) > 0 {
		caps.LaGovCategories = over.LaGovCategories
	}
	if over.EmployeesFullTime != 0 {
		caps.EmployeesFullTime = over.EmployeesFullTime
	}
	if over.PreferMinUSD != 0 {
		caps.PreferMinUSD = over.PreferMinUSD
	}
	if over.PreferMaxUSD != 0 {
		caps.PreferMaxUSD = over.PreferMaxUSD
	}
	if over.MaxUSD != 0 {
		caps.MaxUSD = over.MaxUSD
	}
	// Booleans overlay only when the file sets them explicitly; a
	// JSON false is indistinguishable from absent here, so the file
	// form is documented as "set true to affirm" and defaults stand.
	caps.MiddlemanOnly = over.MiddlemanOnly || caps.MiddlemanOnly
	caps.NoContractorLicence = over.NoContractorLicence || caps.NoContractorLicence
	caps.ZeroCapitalOnly = over.ZeroCapitalOnly || caps.ZeroCapitalOnly
	return caps, nil
}

// --- Small helpers ---------------------------------------------------------

func lower(s string) string { return strings.ToLower(s) }

func containsAny(hay string, needles ...string) string {
	h := lower(hay)
	for _, n := range needles {
		if strings.Contains(h, lower(n)) {
			return n
		}
	}
	return ""
}

// snippet returns s trimmed to n runes, with an ellipsis when cut.
func snippet(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if len([]rune(s)) <= n {
		return s
	}
	return string([]rune(s)[:n]) + "…"
}

// daysText renders DaysLeft in words.
func daysText(b BidView) string {
	if !b.HasDueDate {
		return "no due date on record"
	}
	switch {
	case b.DaysLeft < 0:
		return fmt.Sprintf("%d days ago (past due)", -b.DaysLeft)
	case b.DaysLeft == 0:
		return "TODAY"
	case b.DaysLeft == 1:
		return "in 1 day"
	default:
		return fmt.Sprintf("in %d days", b.DaysLeft)
	}
}

// --- Summarize -------------------------------------------------------------

// gateKeywords are qualification gates the summary looks for in the
// record and the bid doc. Each hit is reported with its evidence.
var gateKeywords = []struct{ key, gate string }{
	{"bond", "bond"},
	{"licen", "contractor/dealer licence"},
	{"insurance", "insurance"},
	{"dbe", "DBE requirement"},
	{"faa", "FAA requirement"},
	{"dealer letter", "dealer letter"},
	{"mandatory pre-bid", "mandatory pre-bid / site visit"},
	{"prebid", "mandatory pre-bid / site visit"},
	{"site visit", "mandatory pre-bid / site visit"},
}

// Summarize renders a plain-language summary of one bid from its
// record plus the referenced bid doc (docText/docFound come from the
// caller, which reads the file read-only). A missing referenced file
// is stated explicitly — that is itself a finding.
func Summarize(b BidView, docText string, docFound bool, docPath string) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "SUMMARY — %s\n", b.ID)
	fmt.Fprintf(&sb, "  Title: %s\n", b.Title)
	fmt.Fprintf(&sb, "  Agency: %s\n", b.Agency)
	fmt.Fprintf(&sb, "  Kind: %s   Status: %s\n", b.Kind, b.Status)
	if b.HasDueDate {
		fmt.Fprintf(&sb, "  Due: %s (%s)\n", b.Due, daysText(b))
	} else {
		fmt.Fprintf(&sb, "  Due: no due date on record\n")
	}
	if b.Priority {
		fmt.Fprintf(&sb, "  Priority: flagged priority bid\n")
	}

	// What is required: the record's notes, plus the doc when read.
	fmt.Fprintf(&sb, "  What is required:\n")
	notes := strings.TrimSpace(b.Notes)
	if notes == "" {
		fmt.Fprintf(&sb, "    (no notes on the bid record — read the bid doc before deciding)\n")
	} else {
		fmt.Fprintf(&sb, "    %s\n", snippet(notes, 400))
	}

	// Gates found in the record and/or the doc, with evidence.
	fmt.Fprintf(&sb, "  Qualification / bond / licence / insurance gates:\n")
	hay := b.Notes + "\n" + b.Title + "\n" + docText
	seen := map[string]bool{}
	foundGate := false
	for _, g := range gateKeywords {
		if seen[g.gate] {
			continue
		}
		if hit := containsAny(hay, g.key); hit != "" {
			seen[g.gate] = true
			foundGate = true
			fmt.Fprintf(&sb, "    - %s (mentions %q in the record/doc)\n", g.gate, hit)
		}
	}
	if !foundGate {
		fmt.Fprintf(&sb, "    - none stated in the bid record or the referenced doc — verify in the bid doc before chasing\n")
	}

	// What would block a bid.
	fmt.Fprintf(&sb, "  What would block this bid:\n")
	blockers := Blockers(b, docFound)
	if len(blockers) == 0 {
		fmt.Fprintf(&sb, "    - nothing flagged by the rules check — still verify the bid doc and a supplier price before chasing\n")
	}
	for _, bl := range blockers {
		fmt.Fprintf(&sb, "    - %s\n", bl)
	}

	// Source file status.
	fmt.Fprintf(&sb, "  Source file:\n")
	if b.File == "" {
		fmt.Fprintf(&sb, "    - no source file on the bid record (file field empty) — the bid doc has not been filed for this bid\n")
	} else if docFound {
		fmt.Fprintf(&sb, "    - %s — read (%d bytes)\n", docPath, len(docText))
		fmt.Fprintf(&sb, "      excerpt: %s\n", snippet(docText, 300))
	} else {
		fmt.Fprintf(&sb, "    - %s — REFERENCED FILE NOT FOUND (read-only lookup under the ops root). The bid doc has not been read for this bid.\n", docPath)
	}
	return sb.String()
}

// Blockers lists, in words, what would block bidding on b.
func Blockers(b BidView, docFound bool) []string {
	var out []string
	switch b.Status {
	case "no-go":
		out = append(out, "status is no-go — ruled out on the record")
	case "closed-unknown":
		out = append(out, "status is closed-unknown — outcome unknown, do not chase without re-checking")
	}
	if b.HasDueDate && b.DaysLeft < 0 {
		out = append(out, "due date has passed")
	}
	if b.File == "" {
		out = append(out, "no source file on the record — bid doc not filed")
	} else if !docFound {
		out = append(out, "referenced bid doc file not found — bid doc not read")
	}
	if hit := containsAny(b.Notes, "licen"); hit != "" {
		out = append(out, "licence mentioned in the record — verify no prime/dealer licence is required")
	}
	if hit := containsAny(b.Notes, "bond"); hit != "" {
		out = append(out, "bond mentioned in the record — zero-capital rule: no bond purchase to qualify")
	}
	return out
}

// --- Match -----------------------------------------------------------------

// MatchResult is one bid ranked by fit, with the reason in words.
type MatchResult struct {
	Bid    BidView
	Score  int // 0–100
	Reason string
}

var strongFitWords = []string{"software", "computer", "information technology", "consulting", "advisory", "management", "technical services", "it service"}
var moderateFitWords = []string{"supplies", "equipment", "service", "meters", "pump", "materials"}

// Match ranks bids by fit against caps. No prices or qualifications
// are invented: the score comes only from the record (kind/title/
// agency/notes, status, due date) and the capability profile.
func Match(bids []BidView, caps Capabilities) []MatchResult {
	var out []MatchResult
	for _, b := range bids {
		score, reasons := matchScore(b, caps)
		out = append(out, MatchResult{Bid: b, Score: score, Reason: strings.Join(reasons, "; ")})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].Bid.DaysLeft < out[j].Bid.DaysLeft
	})
	return out
}

func matchScore(b BidView, caps Capabilities) (int, []string) {
	var reasons []string
	// Status first: ruled-out bids score 0.
	switch b.Status {
	case "no-go", "closed-unknown":
		return 0, []string{fmt.Sprintf("excluded: status %q", b.Status)}
	}
	score := 50
	if b.Status == "open" || b.Status == "target" {
		reasons = append(reasons, fmt.Sprintf("status %q", b.Status))
	} else {
		reasons = append(reasons, fmt.Sprintf("status %q (not open/target)", b.Status))
	}

	// Kind / category fit against the services profile.
	hay := b.Kind + " " + b.Title + " " + b.Agency
	if hit := containsAny(hay, strongFitWords...); hit != "" {
		score += 25
		reasons = append(reasons, fmt.Sprintf("kind/category fit: matches %q (services: %s)", hit, strings.Join(caps.Services, ", ")))
	} else if hit := containsAny(hay, moderateFitWords...); hit != "" {
		score += 10
		reasons = append(reasons, fmt.Sprintf("moderate fit: %q — deliverable via subcontractor as middleman", hit))
	} else {
		score += 5
		reasons = append(reasons, "no direct category match — middleman-only, so a sub could still deliver if the spec fits")
	}

	// Deadline feasibility.
	if b.HasDueDate {
		switch {
		case b.DaysLeft < 0:
			return 0, []string{"excluded: due date has passed"}
		case b.DaysLeft < 3:
			score -= 15
			reasons = append(reasons, fmt.Sprintf("tight deadline: due %s", daysText(b)))
		case b.DaysLeft < 7:
			score -= 5
			reasons = append(reasons, fmt.Sprintf("short deadline: due %s", daysText(b)))
		default:
			reasons = append(reasons, fmt.Sprintf("deadline feasible: due %s", daysText(b)))
		}
	} else {
		reasons = append(reasons, "no due date on record — confirm the deadline before chasing")
	}

	// Licence / bond gates against the zero-capital, no-licence profile.
	if caps.NoContractorLicence {
		if hit := containsAny(b.Notes, "licen"); hit != "" {
			score -= 30
			reasons = append(reasons, "licence gate: record mentions a licence — no contractor licence held")
		}
	}
	if caps.ZeroCapitalOnly {
		if hit := containsAny(b.Notes, "bond"); hit != "" {
			score -= 20
			reasons = append(reasons, "bond gate: record mentions a bond — zero-capital entry only")
		}
		if hit := containsAny(b.Notes, "insurance"); hit != "" {
			score -= 10
			reasons = append(reasons, "insurance mentioned — confirm no insurance purchase is needed to qualify")
		}
		if hit := containsAny(b.Notes, "dealer letter"); hit != "" {
			score -= 15
			reasons = append(reasons, "dealer-letter gate mentioned")
		}
	}
	if score < 0 {
		score = 0
	}
	if score > 100 {
		score = 100
	}
	return score, reasons
}

// --- Risks -----------------------------------------------------------------

// Risk is one flagged risk, with the evidence that triggered it.
type Risk struct {
	Flag     string
	Evidence string
}

// Risks flags everything about b that fails (or may fail) the
// within-spec rule. Every flag cites the field or note that triggered
// it; no flag is raised without evidence.
func Risks(b BidView) []Risk {
	var out []Risk
	note := func() string { return snippet(b.Notes, 120) }

	if hit := containsAny(b.Notes, "licen"); hit != "" {
		out = append(out, Risk{"Licence bar — prime/dealer licence may be required", fmt.Sprintf("notes mention %q: %q", hit, note())})
	}
	if hit := containsAny(b.Notes, "bond"); hit != "" {
		out = append(out, Risk{"Bond gate — a bond may be required to qualify", fmt.Sprintf("notes mention %q: %q", hit, note())})
	}
	if hit := containsAny(b.Notes, "dbe"); hit != "" {
		out = append(out, Risk{"DBE gate", fmt.Sprintf("notes mention %q: %q", hit, note())})
	}
	if hit := containsAny(b.Notes, "faa"); hit != "" {
		out = append(out, Risk{"FAA gate", fmt.Sprintf("notes mention %q: %q", hit, note())})
	}
	if hit := containsAny(b.Notes, "dealer letter"); hit != "" {
		out = append(out, Risk{"Dealer-letter gate", fmt.Sprintf("notes mention %q: %q", hit, note())})
	}
	if hit := containsAny(b.Notes, "insurance"); hit != "" {
		out = append(out, Risk{"Insurance gate — confirm no insurance purchase is needed to qualify", fmt.Sprintf("notes mention %q: %q", hit, note())})
	}
	if b.File == "" {
		out = append(out, Risk{"Missing bid doc — no source file on the record", "file field is empty"})
	} else if strings.Contains(lower(b.Notes), "[list]") || strings.Contains(lower(b.Notes), "not read") {
		out = append(out, Risk{"Bid doc not read", fmt.Sprintf("notes say the doc is unread: %q", note())})
	}
	if b.HasDueDate {
		switch {
		case b.DaysLeft < 0:
			out = append(out, Risk{"Past due", fmt.Sprintf("due %s (%d days ago)", b.Due, -b.DaysLeft)})
		case b.DaysLeft < 3:
			out = append(out, Risk{"Critical deadline — under 3 days", fmt.Sprintf("due %s (%s)", b.Due, daysText(b))})
		case b.DaysLeft < 7:
			out = append(out, Risk{"Tight deadline — under 7 days", fmt.Sprintf("due %s (%s)", b.Due, daysText(b))})
		}
	} else {
		out = append(out, Risk{"No due date on record", "due field is empty or unparseable"})
	}
	if !strings.Contains(lower(b.Notes), "quote") && !strings.Contains(lower(b.Notes), "price") && !strings.Contains(lower(b.Notes), "supplier") {
		out = append(out, Risk{"No supplier price indicated", fmt.Sprintf("notes mention no quote, price, or supplier: %q", note())})
	}
	switch b.Status {
	case "no-go":
		out = append(out, Risk{"Status no-go", "status field is \"no-go\""})
	case "closed-unknown":
		out = append(out, Risk{"Status closed-unknown", "status field is \"closed-unknown\""})
	}
	return out
}

// --- Draft -----------------------------------------------------------------

// Draft renders a supplier quote-request email draft for human review.
// It contains NO sending code and no invented prices. Supplier
// identity is left as placeholders for the owner to fill in.
func Draft(b BidView) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "DRAFT EMAIL — supplier quote request (review before sending; this tool never sends email)\n")
	fmt.Fprintf(&sb, "Subject: Quote request — %s %s\n", b.ID, b.Title)
	fmt.Fprintf(&sb, "To: [supplier name] <[supplier email]>\n")
	fmt.Fprintf(&sb, "\n")
	fmt.Fprintf(&sb, "Hello [supplier name],\n")
	fmt.Fprintf(&sb, "\n")
	fmt.Fprintf(&sb, "Copper Consulting Agency is preparing a bid for the following solicitation and would like your written quote:\n")
	fmt.Fprintf(&sb, "\n")
	fmt.Fprintf(&sb, "  Bid: %s — %s\n", b.ID, b.Title)
	fmt.Fprintf(&sb, "  Agency: %s\n", b.Agency)
	if b.HasDueDate {
		fmt.Fprintf(&sb, "  Bid due: %s (%s)\n", b.Due, daysText(b))
	} else {
		fmt.Fprintf(&sb, "  Bid due: no due date on record — please confirm the deadline\n")
	}
	fmt.Fprintf(&sb, "  Spec (from the bid record): %s\n", snippet(b.Notes, 300))
	fmt.Fprintf(&sb, "\n")
	if b.HasDueDate && b.DaysLeft >= 3 {
		replyBy := b.DaysLeft - 3
		fmt.Fprintf(&sb, "Please send your written quote by [quote due date — suggested %d days before the bid due date, i.e. %d days from today].\n", 3, replyBy)
	} else {
		fmt.Fprintf(&sb, "Please send your written quote by [quote due date — before the bid due date above].\n")
	}
	fmt.Fprintf(&sb, "\n")
	fmt.Fprintf(&sb, "Terms (please confirm in writing): the quote is for supply/delivery as specified; payment is on agency payment — we pay you after the agency pays us (about 30 days); you hold your own insurance for the work. No price is agreed until we confirm in writing.\n")
	fmt.Fprintf(&sb, "\n")
	fmt.Fprintf(&sb, "Thank you,\n")
	fmt.Fprintf(&sb, "Copper Consulting Agency, Baton Rouge, LA\n")
	return sb.String()
}
