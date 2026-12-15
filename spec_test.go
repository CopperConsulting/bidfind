package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func boolPtr(v bool) *bool { return &v }

// fullPassScreening is synthetic evidence passing all 7 rules.
func fullPassScreening() *Screening {
	return &Screening{
		PrimeSubOK: boolPtr(true), DocsRead: boolPtr(true),
		PrimeLicenceRequired:      boolPtr(false),
		BondRequired:              boolPtr(false),
		DBERequired:               boolPtr(false),
		FAARequired:               boolPtr(false),
		DealerLetterRequired:      boolPtr(false),
		AffidavitRequired:         boolPtr(false),
		InsurancePurchaseRequired: boolPtr(false),
		DepositOrPaidRegistration: boolPtr(false),
		WrittenPrice:              boolPtr(true),
		PayOnAgencyPayment:        boolPtr(true),
		SubInsuranceConfirmed:     boolPtr(true),
		SubmissionDoable:          boolPtr(true),
		ClaimsClean:               boolPtr(true),
	}
}

func TestSpecAllPassChases(t *testing.T) {
	b := Bid{ID: "SYN-1", Title: "Synthetic", Status: "open", Screening: fullPassScreening()}
	rules, verdict := evaluateSpec(b)
	if verdict != VerdictChase {
		t.Fatalf("verdict = %s, want CHASE", verdict)
	}
	if len(rules) != 7 {
		t.Fatalf("rules = %d, want 7", len(rules))
	}
	for _, r := range rules {
		if r.State != RulePass {
			t.Errorf("rule %d = %s, want PASS (%s)", r.Number, r.State, r.Evidence)
		}
	}
}

func TestSpecNoScreeningIsWatchNeverChase(t *testing.T) {
	// Silence is not evidence: a bid with no screening object (the
	// normal [LIST] state) must be WATCH with every rule unverified.
	b := Bid{ID: "SYN-2", Title: "Synthetic", Status: "target", Notes: "[LIST] — bid doc not read"}
	rules, verdict := evaluateSpec(b)
	if verdict != VerdictWatch {
		t.Fatalf("verdict = %s, want WATCH", verdict)
	}
	for _, r := range rules {
		if r.State != RuleUnverified {
			t.Errorf("rule %d = %s, want UNVERIFIED", r.Number, r.State)
		}
	}
}

func TestSpecEachGateFailureIsNoGo(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Screening)
		rule   int
	}{
		{"not middleman", func(s *Screening) { s.PrimeSubOK = boolPtr(false) }, 1},
		{"docs unread", func(s *Screening) { s.DocsRead = boolPtr(false) }, 2},
		{"prime licence", func(s *Screening) { s.PrimeLicenceRequired = boolPtr(true) }, 3},
		{"bond", func(s *Screening) { s.BondRequired = boolPtr(true) }, 4},
		{"dbe", func(s *Screening) { s.DBERequired = boolPtr(true) }, 4},
		{"faa", func(s *Screening) { s.FAARequired = boolPtr(true) }, 4},
		{"dealer letter", func(s *Screening) { s.DealerLetterRequired = boolPtr(true) }, 4},
		{"affidavit", func(s *Screening) { s.AffidavitRequired = boolPtr(true) }, 4},
		{"insurance purchase", func(s *Screening) { s.InsurancePurchaseRequired = boolPtr(true) }, 4},
		{"deposit", func(s *Screening) { s.DepositOrPaidRegistration = boolPtr(true) }, 4},
		{"no written price", func(s *Screening) { s.WrittenPrice = boolPtr(false) }, 5},
		{"no pay-on-agency-payment", func(s *Screening) { s.PayOnAgencyPayment = boolPtr(false) }, 5},
		{"sub insurance unconfirmed", func(s *Screening) { s.SubInsuranceConfirmed = boolPtr(false) }, 5},
		{"submission not doable", func(s *Screening) { s.SubmissionDoable = boolPtr(false) }, 6},
		{"claims not clean", func(s *Screening) { s.ClaimsClean = boolPtr(false) }, 7},
	}
	for _, c := range cases {
		s := fullPassScreening()
		c.mutate(s)
		rules, verdict := evaluateSpec(Bid{ID: "SYN", Screening: s})
		if verdict != VerdictNoGo {
			t.Errorf("%s: verdict = %s, want NO-GO", c.name, verdict)
		}
		if rules[c.rule-1].State != RuleFail {
			t.Errorf("%s: rule %d = %s, want FAIL", c.name, c.rule, rules[c.rule-1].State)
		}
	}
}

func TestSpecPartialEvidenceIsWatch(t *testing.T) {
	// One verified pass and the rest unknown: still WATCH.
	s := &Screening{DocsRead: boolPtr(true)}
	if _, verdict := evaluateSpec(Bid{Screening: s}); verdict != VerdictWatch {
		t.Errorf("verdict = %s, want WATCH", verdict)
	}
	// Rule 4 with six gates cleared and one unknown: unverified.
	s = fullPassScreening()
	s.AffidavitRequired = nil
	rules, verdict := evaluateSpec(Bid{Screening: s})
	if verdict != VerdictWatch || rules[3].State != RuleUnverified {
		t.Errorf("rule4 partial: verdict=%s state=%s, want WATCH/UNVERIFIED", verdict, rules[3].State)
	}
}

func TestSpecChecklistAndCmd(t *testing.T) {
	bids := []Bid{{ID: "SYN-1", Title: "Synthetic Meters", Status: "open",
		Due: "2027-03-08T10:00:00-06:00", Notes: "bond mentioned in synthetic notes",
		Screening: fullPassScreening()}}
	out := specChecklist(bids[0], testToday(), "SAMPLE DATA")
	for _, want := range []string{"SPEC — SYN-1", "[PASS] 1.", "[PASS] 7.", "Verdict: CHASE",
		"hint: notes mention a bond", "Owner approval is still required"} {
		if !strings.Contains(out, want) {
			t.Errorf("checklist missing %q:\n%s", want, out)
		}
	}
	if rc := cmdSpec(bids, testToday(), "SAMPLE DATA", []string{"SYN-1"}); rc != 0 {
		t.Errorf("cmdSpec = %d, want 0", rc)
	}
	if rc := cmdSpec(bids, testToday(), "SAMPLE DATA", nil); rc != 2 {
		t.Errorf("cmdSpec no args = %d, want 2", rc)
	}
	if rc := cmdSpec(bids, testToday(), "SAMPLE DATA", []string{"NOPE"}); rc != 1 {
		t.Errorf("cmdSpec unknown = %d, want 1", rc)
	}
}

func TestSpecFilter(t *testing.T) {
	bids := []Bid{
		{ID: "CHASE-1", Title: "Synthetic A", Status: "open", Screening: fullPassScreening()},
		{ID: "WATCH-1", Title: "Synthetic B", Status: "open"},
		{ID: "NOGO-1", Title: "Synthetic C", Status: "open",
			Screening: &Screening{BondRequired: boolPtr(true)}},
	}
	for spec, wantID := range map[string]string{
		"chase": "CHASE-1", "watch": "WATCH-1", "no-go": "NOGO-1",
	} {
		f := Filters{Days: -1, Spec: spec}
		var got []string
		for _, b := range bids {
			if f.matches(b, testToday()) {
				got = append(got, b.ID)
			}
		}
		if len(got) != 1 || got[0] != wantID {
			t.Errorf("filter --spec %s = %v, want [%s]", spec, got, wantID)
		}
	}
	// Unknown spec value matches nothing (main rejects it first).
	if (Filters{Days: -1, Spec: "maybe"}).matches(bids[0], testToday()) {
		t.Errorf("unknown spec value must not match")
	}
}

func TestScreeningJSONRoundTrip(t *testing.T) {
	// Tri-state survives JSON: verified false stays false, absent
	// stays absent, and old records without screening still parse.
	raw := []byte(`[{"id":"SYN-1","title":"Synthetic","status":"open","source":"ms-magic",` +
		`"replyBy":"2027-03-06T12:00:00-06:00","screening":{"docsRead":true,"bondRequired":false}},` +
		`{"id":"OLD-1","title":"Legacy","status":"open"}]`)
	var bids []Bid
	if err := json.Unmarshal(raw, &bids); err != nil {
		t.Fatal(err)
	}
	if bids[0].Screening == nil || bids[0].Screening.DocsRead == nil || !*bids[0].Screening.DocsRead {
		t.Errorf("docsRead lost: %+v", bids[0].Screening)
	}
	if bids[0].Screening.BondRequired == nil || *bids[0].Screening.BondRequired {
		t.Errorf("verified-false bondRequired lost: %+v", bids[0].Screening)
	}
	if bids[0].Screening.WrittenPrice != nil {
		t.Errorf("absent writtenPrice must stay nil")
	}
	if bids[0].Source != "ms-magic" || bids[0].ReplyBy == "" {
		t.Errorf("source/replyBy lost: %+v", bids[0])
	}
	if bids[1].Screening != nil {
		t.Errorf("legacy record gained screening: %+v", bids[1])
	}
	out, err := json.Marshal(bids[1])
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), "screening") || strings.Contains(string(out), "replyBy") {
		t.Errorf("omitempty broken for legacy record: %s", out)
	}
}
