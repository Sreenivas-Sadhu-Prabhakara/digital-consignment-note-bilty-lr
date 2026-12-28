package consignment

import (
	"strings"
	"testing"
	"time"
)

func TestForwardRateWithCreditByTheNotesDate(t *testing.T) {
	for _, c := range []struct {
		date Date
		want Pct
	}{
		{MustDate(2025, time.September, 21), 1200},
		{MustDate(2025, time.September, 22), 1800},
		{MustDate(2026, time.December, 22), 1800},
	} {
		n := carried()
		n.Date = c.date
		n.Tax = TaxStated{Position: PositionGTAForwardWithITC}
		if got := TaxOn(n, DefaultRates()); got.Rate != c.want || got.Ended != "" {
			t.Errorf("%s: rate %s, want %s (%s)", c.date, got.Rate, c.want, got.Ended)
		}
		// The two 5% positions did not change.
		for _, p := range []Position{PositionRecipientReverseCharge, PositionGTAForwardNoITC} {
			n.Tax.Position = p
			if got := TaxOn(n, DefaultRates()); got.Rate != 500 {
				t.Errorf("%s %s: rate %s", c.date, p, got.Rate)
			}
		}
	}
}

func TestSmallConsignmentSwitchStopsWithTheExemption(t *testing.T) {
	rates := DefaultRates()
	rates.ApplyConsignmentExemption = true
	for _, c := range []struct {
		date   Date
		exempt bool
	}{
		{MustDate(2022, time.July, 17), true},
		{MustDate(2022, time.July, 18), false},
	} {
		n := carried()
		n.Date = c.date
		n.Charges = Charges{Basis: BasisLumpsum, FreightOverridden: true, FreightOverridePaise: 120000}
		n.Tax = TaxStated{Position: PositionRecipientReverseCharge}
		got := TaxOn(n, rates)
		if got.ExemptionApplied != c.exempt || (got.Amount == 0) != c.exempt || got.ExemptionWouldApply != c.exempt {
			t.Errorf("%s: applied %v, amount ₹%s", c.date, got.ExemptionApplied, got.Amount.Format())
		}
	}
}

func TestOutdatedFiguresAreNamedAndPutRightOneAtATime(t *testing.T) {
	if got := DefaultRates().Outdated(); len(got) != 0 {
		t.Fatalf("the shipped figures are reported out of date: %+v", got)
	}
	old := DefaultRates()
	old.GTAForwardWithITC, old.ApplyConsignmentExemption = 1200, true
	got := old.Outdated()
	if len(got) != 2 {
		t.Fatalf("%d figures reported, want 2", len(got))
	}
	if r := got[0].Rates; r.GTAForwardWithITC != 1800 || !r.ApplyConsignmentExemption {
		t.Errorf("the rate: %+v", r)
	}
	if r := got[1].Rates; r.GTAForwardWithITC != 1200 || r.ApplyConsignmentExemption {
		t.Errorf("the switch: %+v", r)
	}
}

func TestAnEndedRateBlocksAnOpenNote(t *testing.T) {
	n := issuable()
	n.Tax = TaxStated{Position: PositionGTAForwardWithITC, Saved: SavedTax{Rate: 1200}}
	if got := Check(n, DefaultRates(), testCarrier()); !found(got, SeverityBlocker, "tax.position") {
		t.Errorf("an open note at the ended rate is not blocked:\n%s", fields(got, SeverityBlocker))
	}
	n.Date = MustDate(2025, time.September, 21)
	if got := Check(n, DefaultRates(), testCarrier()); found(got, SeverityBlocker, "tax.position") {
		t.Error("a note from before the change is blocked")
	}
}

// An owner who had already typed 18% got it on every date in the published
// version. Notes from before the rate began keep it, and are named.
func TestTheNewRateIsNotRightBeforeItBegan(t *testing.T) {
	n := issuable()
	for date, ended := range map[Date]bool{MustDate(2025, time.September, 21): true, MustDate(2025, time.September, 22): false} {
		n.Date = date
		n.Tax = TaxStated{Position: PositionGTAForwardWithITC, Saved: SavedTax{Rate: 1800}}
		got := TaxOn(n, DefaultRates())
		if got.Rate != 1800 || (got.Ended != "") != ended || found(Check(n, DefaultRates(), testCarrier()), SeverityBlocker, "tax.position") != ended {
			t.Errorf("%s: rate %s, %q", date, got.Rate, got.Ended)
		}
		for _, c := range got.Caveats {
			if strings.Contains(c, "figures have changed") {
				t.Errorf("%s: the register's figures did not change: %s", date, c)
			}
		}
	}
}

// Section 14 can keep the other rate alive, and the README says to enter it on
// the note, so a rate entered there is questioned but does not block the note.
func TestARateEnteredForSection14IsAskedAboutNotBlocked(t *testing.T) {
	n := issuable()
	for date, rate := range map[Date]Pct{MustDate(2025, time.September, 23): 1200, MustDate(2025, time.September, 20): 1800} {
		n.Date = date
		n.Tax = TaxStated{Position: PositionGTAForwardWithITC, RateOverride: rate}
		tax, report := TaxOn(n, DefaultRates()), Check(n, DefaultRates(), testCarrier())
		if tax.Rate != rate || !strings.Contains(tax.Ended, "section 14") || found(report, SeverityBlocker, "tax.position") || !found(report, SeverityCheck, "tax.position") {
			t.Errorf("%s at %s: %q\n%s", date, rate, tax.Ended, fields(report, SeverityBlocker))
		}
		if NewRow(n, DefaultRates(), testCarrier(), 4, date).TaxEnded {
			t.Errorf("%s: named at the top of the page although entered on purpose", date)
		}
	}
}

func TestTheStatementSaysWhichRateAndWhy(t *testing.T) {
	n := issuable()
	say := func(date Date, tax TaxStated) string {
		n.Date, n.Tax = date, tax
		return TaxOn(n, DefaultRates()).Statement
	}
	withCredit := TaxStated{Position: PositionGTAForwardWithITC}
	if s := say(MustDate(2025, time.September, 21), withCredit); !strings.Contains(s, "up to 21 September 2025") || strings.Contains(s, "register's rate") {
		t.Errorf("12%% is not the register's rate: %s", s)
	}
	if s := say(MustDate(2025, time.September, 22), withCredit); !strings.Contains(s, "from 22 September 2025") {
		t.Error(s)
	}
	// The exemption that ended is not left for the reader to confirm.
	if s := say(MustDate(2022, time.July, 18), TaxStated{Position: PositionRecipientReverseCharge, Saved: SavedTax{Rate: 500, Exempt: true}}); !strings.Contains(s, "ended on 17 July 2022") || strings.Contains(s, "for you to confirm") {
		t.Error(s)
	}
	// Reasons for no tax that the law has taken away, each from its own day.
	none := TaxStated{Position: PositionNoTaxCharged, Reason: "small load"}
	for _, c := range []struct {
		date       Date
		small, eco bool
	}{
		{MustDate(2022, time.July, 17), false, false},
		{MustDate(2022, time.July, 18), true, false},
		{MustDate(2026, time.October, 31), true, false},
		{MustDate(2026, time.November, 1), true, true},
	} {
		s := say(c.date, none)
		if strings.Contains(s, "17 July 2022") != c.small || strings.Contains(s, "07/2026") != c.eco {
			t.Errorf("%s: %s", c.date, s)
		}
	}
}

// A copy printed from a note on a rule not in force on its date must say so on
// paper, not only on screen: here 12% after it ended, as old registers hold.
func TestAPrintedCopyOnAnEndedRuleSaysSo(t *testing.T) {
	n := issuable()
	n.Date = MustDate(2025, time.October, 15)
	printed := func(tax TaxStated) string {
		n.Tax = tax
		return strings.Join(BuildCopy(n, DefaultRates(), testCarrier(), CopyConsignor, 4).Notes, "\n")
	}
	if s := printed(TaxStated{Position: PositionGTAForwardWithITC, Saved: SavedTax{Rate: 1200}}); !strings.Contains(s, "NOT READY TO ISSUE") || !strings.Contains(s, "18%") {
		t.Errorf("a 12%% copy dated after 21 September 2025 prints with no mark:\n%s", s)
	}
	if s := printed(TaxStated{Position: PositionGTAForwardWithITC}); strings.Contains(s, "NOT READY TO ISSUE") {
		t.Errorf("a copy at the right rate is marked:\n%s", s)
	}
	// A rate entered on the note for section 14 is the user's case, not an ended rule.
	if s := printed(TaxStated{Position: PositionGTAForwardWithITC, RateOverride: 1200}); strings.Contains(s, "NOT READY TO ISSUE") {
		t.Errorf("a rate entered on purpose is marked:\n%s", s)
	}
}
