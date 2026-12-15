package main

import (
	"strings"
	"testing"
)

// alertBids is synthetic data around testToday (2027-03-06).
func alertBids() []Bid {
	return []Bid{
		{ID: "DUE-TODAY", Title: "Synthetic Due Today", Status: "open",
			Due: "2027-03-06T14:00:00-06:00"},
		{ID: "OVERDUE", Title: "Synthetic Overdue", Status: "target",
			Due: "2027-03-04T10:00:00-06:00"},
		{ID: "REPLY-TODAY", Title: "Synthetic Reply Today", Status: "open",
			Due: "2027-03-10T10:00:00-06:00", ReplyBy: "2027-03-06T12:00:00-06:00"},
		{ID: "REPLY-OVERDUE", Title: "Synthetic Reply Overdue", Status: "open",
			Due: "2027-03-09T10:00:00-06:00", ReplyBy: "2027-03-05T12:00:00-06:00"},
		{ID: "SOON", Title: "Synthetic Soon No ReplyBy", Status: "open",
			Due: "2027-03-11T10:00:00-06:00"},
		{ID: "FAR", Title: "Synthetic Far", Status: "open",
			Due: "2027-04-01T10:00:00-06:00", ReplyBy: "2027-03-30T12:00:00-06:00"},
		{ID: "UNDATED", Title: "Synthetic Undated", Status: "target"},
		{ID: "CLOSED-TODAY", Title: "Synthetic Closed", Status: "closed-unknown",
			Due: "2027-03-06T10:00:00-06:00", ReplyBy: "2027-03-06T09:00:00-06:00"},
		{ID: "NOGO-TODAY", Title: "Synthetic NoGo", Status: "no-go",
			Due: "2027-03-06T10:00:00-06:00"},
	}
}

func TestCollectAlertsBuckets(t *testing.T) {
	sameDay, replySoon, dueSoon, undated := collectAlerts(alertBids(), testToday(), 7)
	// DUE-TODAY, OVERDUE, REPLY-TODAY, REPLY-OVERDUE. Closed/no-go never alert.
	if len(sameDay) != 4 {
		t.Fatalf("sameDay = %d, want 4: %+v", len(sameDay), sameDay)
	}
	for _, a := range sameDay {
		if !a.sameDay() {
			t.Errorf("alert %s kind %s not same-day", a.Bid.ID, a.Kind)
		}
		if a.Bid.ID == "CLOSED-TODAY" || a.Bid.ID == "NOGO-TODAY" {
			t.Errorf("closed/no-go bid alerted: %s", a.Bid.ID)
		}
	}
	// Most overdue first.
	if sameDay[0].Days > sameDay[len(sameDay)-1].Days {
		t.Errorf("sameDay not sorted by days: %+v", sameDay)
	}
	// REPLY-TODAY/REPLY-OVERDUE also have deadlines in window;
	// SOON too. FAR is outside the 7-day window.
	if len(dueSoon) != 3 {
		t.Errorf("dueSoon = %d, want 3: %+v", len(dueSoon), dueSoon)
	}
	if len(replySoon) != 0 {
		t.Errorf("replySoon = %d, want 0 (today/overdue are same-day, far is outside)", len(replySoon))
	}
	if len(undated) != 1 || undated[0].Bid.ID != "UNDATED" {
		t.Errorf("undated = %+v, want [UNDATED]", undated)
	}
}

func TestAlertDigestContent(t *testing.T) {
	out, sameDay := alertDigest(alertBids(), testToday(), 7, "SAMPLE DATA — synthetic")
	if sameDay != 4 {
		t.Fatalf("sameDay count = %d, want 4", sameDay)
	}
	for _, want := range []string{
		"ALERTS — 2027-03-06",
		"SAME-DAY / OVERDUE (4):",
		"DUE TODAY",
		"DUE 2d AGO",
		"REPLY-BY TODAY",
		"REPLY-BY 2027-03-05 (1d ago",
		"DEADLINES — next 7 days (3):",
		"suggested reply-by 2027-03-09 (due-2d, not set)", // SOON: due Mar 11
		"reply-by 2027-03-06",                             // REPLY-TODAY explicit date shown
		"UNDATED open/target (1)",
		"spec WATCH",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("digest missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "CLOSED-TODAY") || strings.Contains(out, "Synthetic Far") {
		t.Errorf("digest leaked closed/far bids:\n%s", out)
	}
}

func TestAlertDigestQuietDay(t *testing.T) {
	bids := []Bid{{ID: "FAR", Title: "Synthetic Far", Status: "open",
		Due: "2027-04-01T10:00:00-06:00"}}
	out, sameDay := alertDigest(bids, testToday(), 7, "SAMPLE DATA")
	if sameDay != 0 {
		t.Fatalf("sameDay = %d, want 0", sameDay)
	}
	if !strings.Contains(out, "none — nothing due or reply-by today") {
		t.Errorf("quiet digest should say so:\n%s", out)
	}
	if strings.Contains(out, "UNDATED") {
		t.Errorf("no undated section expected:\n%s", out)
	}
}

func TestCmdAlertsStrictExitCodes(t *testing.T) {
	if rc := cmdAlerts(alertBids(), testToday(), "SAMPLE DATA", nil); rc != 0 {
		t.Errorf("alerts = %d, want 0", rc)
	}
	if rc := cmdAlerts(alertBids(), testToday(), "SAMPLE DATA", []string{"--strict"}); rc != 3 {
		t.Errorf("alerts --strict with same-day warnings = %d, want 3", rc)
	}
	quiet := []Bid{{ID: "FAR", Title: "Synthetic Far", Status: "open", Due: "2027-04-01T10:00:00-06:00"}}
	if rc := cmdAlerts(quiet, testToday(), "SAMPLE DATA", []string{"--strict"}); rc != 0 {
		t.Errorf("alerts --strict quiet = %d, want 0", rc)
	}
	if rc := cmdAlerts(quiet, testToday(), "SAMPLE DATA", []string{"--days", "-1"}); rc != 2 {
		t.Errorf("alerts --days -1 = %d, want 2", rc)
	}
	if rc := cmdAlerts(quiet, testToday(), "SAMPLE DATA", []string{"--bogus"}); rc != 2 {
		t.Errorf("alerts --bogus = %d, want 2", rc)
	}
}

func TestSuggestedReplyBy(t *testing.T) {
	b := Bid{Due: "2027-03-11T10:00:00-06:00"}
	sug, ok := b.suggestedReplyBy()
	if !ok || sug.Format("2006-01-02") != "2027-03-09" {
		t.Errorf("suggestedReplyBy = %v %v, want 2027-03-09", sug, ok)
	}
	if _, ok := (Bid{}).suggestedReplyBy(); ok {
		t.Errorf("undated bid must have no suggested reply-by")
	}
	if _, ok := (Bid{ReplyBy: "not-a-date"}).replyByDate(); ok {
		t.Errorf("unparseable replyBy must not parse")
	}
}
