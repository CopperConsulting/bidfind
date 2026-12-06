package ai

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testBid() BidView {
	return BidView{
		ID: "1000000019", Title: "Water Meters", Agency: "TRDA",
		Due: "2027-03-08T10:00:00-06:00", Status: "open", Kind: "supply",
		Notes: "water meters; supplier quote requested from Sample Supply Co.",
		File:  "bids/1000000019/README.md", DaysLeft: 2, HasDueDate: true,
	}
}

func TestHeaderLabelFirst(t *testing.T) {
	h := Header(RulesProvider{})
	if !strings.HasPrefix(h, ReviewLabel+"\n") {
		t.Errorf("header must start with the review label: %q", h)
	}
	if !strings.Contains(h, "Mode: rules-based (no AI provider configured)") {
		t.Errorf("rules header missing mode line: %q", h)
	}
}

func TestSelectProviderRulesByDefault(t *testing.T) {
	t.Setenv("BIDFIND_AI_PROVIDER", "")
	t.Setenv("BIDFIND_AI_API_KEY", "")
	p := SelectProvider()
	if _, ok := p.(RulesProvider); !ok {
		t.Errorf("no provider env should select rules-based, got %T", p)
	}
}

func TestStubProviderNeedsKey(t *testing.T) {
	t.Setenv("BIDFIND_AI_PROVIDER", "some-provider")
	t.Setenv("BIDFIND_AI_API_KEY", "")
	p := SelectProvider()
	stub, ok := p.(StubProvider)
	if !ok {
		t.Fatalf("provider set without key should select the stub, got %T", p)
	}
	if _, err := stub.Enhance("summarize", "input"); err == nil || !strings.Contains(err.Error(), NeedsKeyMessage) {
		t.Errorf("stub without key should say %q, got err=%v", NeedsKeyMessage, err)
	}
	if !strings.Contains(stub.LLMNote(), NeedsKeyMessage) {
		t.Errorf("stub LLM note should say %q: %q", NeedsKeyMessage, stub.LLMNote())
	}
	// The key value must never appear in any stub message, even when set.
	t.Setenv("BIDFIND_AI_API_KEY", "PLACEHOLDER-KEY-USED-ONLY-IN-TESTS")
	p = SelectProvider()
	stub = p.(StubProvider)
	if !stub.KeySet {
		t.Errorf("stub should record that a key is set")
	}
	_, err := stub.Enhance("summarize", "input")
	if err == nil {
		t.Fatalf("stub with key should still error (no backend implemented)")
	}
	if strings.Contains(err.Error(), "PLACEHOLDER-KEY-USED-ONLY-IN-TESTS") {
		t.Errorf("stub error must never contain the key value: %q", err)
	}
	if strings.Contains(stub.LLMNote(), "PLACEHOLDER-KEY-USED-ONLY-IN-TESTS") {
		t.Errorf("stub note must never contain the key value: %q", stub.LLMNote())
	}
	if !strings.Contains(err.Error(), "not implemented yet") {
		t.Errorf("stub with key should say the backend is not implemented: %q", err)
	}
}

func TestSummarize(t *testing.T) {
	b := testBid()
	out := Summarize(b, "Bid doc text: water meters, 12 units. Bond: none. Delivery in 30 days.", true, b.File)
	for _, want := range []string{
		"SUMMARY — 1000000019", "Due: 2027-03-08T10:00:00-06:00 (in 2 days)",
		"water meters", "Source file:", "read (",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("summary missing %q:\n%s", want, out)
		}
	}
	// Bond gate detected from the doc.
	if !strings.Contains(out, "bond") {
		t.Errorf("summary should flag the bond mention from the doc:\n%s", out)
	}
}

func TestSummarizeMissingDocIsAFinding(t *testing.T) {
	b := testBid()
	b.File = "bids/1000000019/README.md"
	out := Summarize(b, "", false, b.File)
	if !strings.Contains(out, "REFERENCED FILE NOT FOUND") {
		t.Errorf("missing doc must be stated explicitly:\n%s", out)
	}
	if !strings.Contains(out, "bid doc not read") {
		t.Errorf("missing doc must be listed as a blocker:\n%s", out)
	}
	b.File = ""
	out = Summarize(b, "", false, "")
	if !strings.Contains(out, "no source file on the bid record") {
		t.Errorf("empty file field must be stated:\n%s", out)
	}
}

func TestMatchRanking(t *testing.T) {
	caps := DefaultCapabilities()
	bids := []BidView{
		{ID: "IT1", Title: "IT Support Services", Agency: "TRDA", Status: "open", Kind: "it-service", Notes: "computer services", DaysLeft: 20, HasDueDate: true},
		{ID: "LIC1", Title: "Road Construction", Agency: "TRDA", Status: "open", Kind: "construction", Notes: "contractor licence required; performance bond required", DaysLeft: 20, HasDueDate: true},
		{ID: "DEAD1", Title: "Old Bid", Agency: "TRDA", Status: "no-go", Kind: "software", Notes: "software licences", DaysLeft: 20, HasDueDate: true},
		{ID: "PAST1", Title: "Late Software", Agency: "TRDA", Status: "open", Kind: "software", Notes: "software", DaysLeft: -2, HasDueDate: true},
	}
	ranked := Match(bids, caps)
	if len(ranked) != 4 {
		t.Fatalf("want 4 ranked, got %d", len(ranked))
	}
	// IT fit first; licence/bond-gated bid below it; excluded bids last at 0.
	if ranked[0].Bid.ID != "IT1" {
		t.Errorf("best fit should be IT1, got %s (%d)", ranked[0].Bid.ID, ranked[0].Score)
	}
	if ranked[1].Bid.ID != "LIC1" {
		t.Errorf("second should be LIC1, got %s", ranked[1].Bid.ID)
	}
	if !strings.Contains(ranked[1].Reason, "licence") || !strings.Contains(ranked[1].Reason, "bond") {
		t.Errorf("licence/bond gates must be in the reason: %q", ranked[1].Reason)
	}
	for _, r := range ranked[2:] {
		if r.Score != 0 {
			t.Errorf("excluded bid %s should score 0, got %d (%s)", r.Bid.ID, r.Score, r.Reason)
		}
	}
}

func TestRisks(t *testing.T) {
	b := testBid()
	// Clean-ish bid: only "no supplier price" should not fire (notes
	// mention a quote), deadline 2 days is critical.
	risks := Risks(b)
	flags := map[string]bool{}
	for _, r := range risks {
		flags[r.Flag] = true
		if r.Evidence == "" {
			t.Errorf("risk %q has no evidence", r.Flag)
		}
	}
	if !flags["Critical deadline — under 3 days"] {
		t.Errorf("2-day deadline should be critical, got %+v", risks)
	}
	if flags["No supplier price indicated"] {
		t.Errorf("notes mention a quote, so no-supplier-price must not fire: %+v", risks)
	}

	bad := BidView{ID: "X", Title: "Licensed Work", Agency: "TRDA", Status: "no-go", Kind: "construction",
		Notes: "contractor licence required, bond 5%, [LIST] bid doc not read", File: "", DaysLeft: -1, HasDueDate: true}
	risks = Risks(bad)
	joined := ""
	for _, r := range risks {
		joined += r.Flag + " | " + r.Evidence + "\n"
	}
	for _, want := range []string{"Licence bar", "Bond gate", "Missing bid doc", "Past due", "Status no-go", "No supplier price"} {
		if !strings.Contains(joined, want) {
			t.Errorf("risks missing %q:\n%s", want, joined)
		}
	}
}

func TestDraft(t *testing.T) {
	out := Draft(testBid())
	for _, want := range []string{
		"DRAFT EMAIL", "Subject: Quote request — 1000000019 Water Meters",
		"[supplier name]", "[supplier email]", "[quote due date",
		"pay", "agency payment", "own insurance",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("draft missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "$") {
		t.Errorf("draft must not invent a price:\n%s", out)
	}
}

func TestLoadCapabilities(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "caps.json")
	if err := os.WriteFile(path, []byte(`{"employeesFullTime": 3, "preferMinUSD": 10000, "preferMaxUSD": 20000}`), 0644); err != nil {
		t.Fatal(err)
	}
	caps, err := LoadCapabilities(path)
	if err != nil {
		t.Fatalf("LoadCapabilities: %v", err)
	}
	if caps.EmployeesFullTime != 3 || caps.PreferMinUSD != 10000 {
		t.Errorf("override not applied: %+v", caps)
	}
	if len(caps.NAICS) == 0 || caps.NAICS[0] != "541990" {
		t.Errorf("defaults must survive a partial override: %+v", caps)
	}
	// Unknown field must error, not silently do nothing.
	if err := os.WriteFile(path, []byte(`{"bogusField": 1}`), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadCapabilities(path); err == nil {
		t.Errorf("unknown capability field should error")
	}
	if _, err := LoadCapabilities(filepath.Join(dir, "missing.json")); err == nil {
		t.Errorf("missing capabilities file should error")
	}
}
