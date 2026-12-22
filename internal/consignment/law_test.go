package consignment

import (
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
