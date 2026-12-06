package main

import (
	"os"
	"strings"
	"testing"
)

// captureStdout runs f with os.Stdout redirected to a pipe and returns
// what f printed.
func captureStdout(t *testing.T, f func()) string {
	t.Helper()
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	f()
	w.Close()
	os.Stdout = old
	var sb strings.Builder
	buf := make([]byte, 4096)
	for {
		n, err := r.Read(buf)
		sb.Write(buf[:n])
		if err != nil {
			break
		}
	}
	return sb.String()
}

func aiTestBids() []Bid {
	return []Bid{
		{ID: "1000000019", Title: "Water Meters", Agency: "TRDA", Due: "2027-03-08T10:00:00-06:00", Status: "open", Kind: "supply", Notes: "water meters; supplier quote requested", File: "sample"},
		{ID: "1000000032", Title: "Aluminum Sheet", Agency: "TRDA", Due: "2027-03-10T10:00:00-06:00", Status: "target", Kind: "supply", Notes: "aluminum sheet", File: ""},
	}
}

func TestCmdAILabelOnEveryOutput(t *testing.T) {
	t.Setenv("BIDFIND_AI_PROVIDER", "")
	t.Setenv("BIDFIND_AI_API_KEY", "")
	bids := aiTestBids()
	cases := [][]string{
		{"summarize", "1000000019"},
		{"match"},
		{"risks"},
		{"risks", "1000000019"},
		{"draft", "1000000019"},
	}
	for _, args := range cases {
		out := captureStdout(t, func() {
			if rc := cmdAI(bids, testToday(), args); rc != 0 {
				t.Errorf("cmdAI %v = %d, want 0", args, rc)
			}
		})
		if !strings.HasPrefix(out, "AI DRAFT — FOR HUMAN REVIEW ONLY") {
			t.Errorf("cmdAI %v output must start with the review label:\n%s", args, out)
		}
		if !strings.Contains(out, "Mode: rules-based (no AI provider configured)") {
			t.Errorf("cmdAI %v output missing rules-based mode line:\n%s", args, out)
		}
	}
}

func TestCmdAINeedsKeyWording(t *testing.T) {
	t.Setenv("BIDFIND_AI_PROVIDER", "some-provider")
	t.Setenv("BIDFIND_AI_API_KEY", "")
	out := captureStdout(t, func() {
		if rc := cmdAI(aiTestBids(), testToday(), []string{"summarize", "1000000019"}); rc != 0 {
			t.Errorf("cmdAI summarize = %d, want 0 (must not fail without a key)", rc)
		}
	})
	if !strings.Contains(out, "needs an API key — add yours to enable") {
		t.Errorf("LLM requested without a key must show the needs-key wording:\n%s", out)
	}
	// Rules-based output is still produced, not faked LLM output.
	if !strings.Contains(out, "SUMMARY — 1000000019") {
		t.Errorf("rules-based summary must still be produced:\n%s", out)
	}
}

func TestCmdAIWithKeyNeverPrintsKey(t *testing.T) {
	t.Setenv("BIDFIND_AI_PROVIDER", "some-provider")
	t.Setenv("BIDFIND_AI_API_KEY", "PLACEHOLDER-KEY-USED-ONLY-IN-TESTS")
	out := captureStdout(t, func() {
		if rc := cmdAI(aiTestBids(), testToday(), []string{"draft", "1000000019"}); rc != 0 {
			t.Errorf("cmdAI draft = %d, want 0", rc)
		}
	})
	if strings.Contains(out, "PLACEHOLDER-KEY-USED-ONLY-IN-TESTS") {
		t.Errorf("AI output must never contain the key value")
	}
	if !strings.Contains(out, "no LLM backend is implemented yet") {
		t.Errorf("stub with a key should say the backend is not implemented:\n%s", out)
	}
	if !strings.Contains(out, "[supplier email]") {
		t.Errorf("draft placeholders missing:\n%s", out)
	}
}

func TestCmdAIErrors(t *testing.T) {
	bids := aiTestBids()
	if rc := cmdAI(bids, testToday(), nil); rc != 2 {
		t.Errorf("cmdAI no args = %d, want 2", rc)
	}
	if rc := cmdAI(bids, testToday(), []string{"bogus"}); rc != 2 {
		t.Errorf("cmdAI bogus = %d, want 2", rc)
	}
	if rc := cmdAI(bids, testToday(), []string{"summarize"}); rc != 2 {
		t.Errorf("cmdAI summarize no id = %d, want 2", rc)
	}
	if rc := cmdAI(bids, testToday(), []string{"draft", "9999999999"}); rc != 1 {
		t.Errorf("cmdAI draft unknown id = %d, want 1", rc)
	}
}

func TestReadOpsDocMissingIsFinding(t *testing.T) {
	t.Setenv("BIDFIND_OPS_ROOT", t.TempDir()) // empty ops root
	b := Bid{ID: "1", File: "bids/1/README.md"}
	if _, found, _ := readOpsDoc(b); found {
		t.Errorf("missing ops doc should report not found")
	}
	b.File = ""
	if _, found, _ := readOpsDoc(b); found {
		t.Errorf("empty file field should report not found")
	}
}
