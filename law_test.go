package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sreenivas-sadhu-prabhakara/digital-consignment-note-bilty-lr/internal/consignment"
)

// testdata/published.json was written by the version published before the law
// update: 12% with credit, and the small-consignment exemption switched on.
func TestARegisterFromThePublishedVersionKeepsItsFigures(t *testing.T) {
	raw, err := os.ReadFile("testdata/published.json")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "register.json")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := openStore(path)
	if err != nil {
		t.Fatal(err)
	}

	// The tax each note showed in that version, by number.
	want := map[int]consignment.Paise{1: 120000, 2: 120000, 3: 120000, 4: 50000, 5: 180000, 6: 0, 7: 0}
	check := func(when string) {
		t.Helper()
		d := s.snapshot()
		if len(d.Notes) != len(want) {
			t.Fatalf("%s: %d notes", when, len(d.Notes))
		}
		for _, r := range consignment.Rows(d.Notes, d.Rates, d.Carrier, d.Books, consignment.Today()) {
			if r.TaxPaise != want[r.Seq] {
				t.Errorf("%s: %s tax ₹%s, want ₹%s", when, r.Number, r.TaxPaise.Format(), want[r.Seq].Format())
			}
			if ended := r.Seq == 2 || r.Seq == 3 || r.Seq == 7; r.TaxEnded != ended {
				t.Errorf("%s: %s reported on an ended rule = %v", when, r.Number, r.TaxEnded)
			}
		}
	}
	check("opened")

	if err := s.putRates(consignment.DefaultRates()); err != nil {
		t.Fatal(err)
	}
	check("after the new figures")
	if s, err = openStore(path); err != nil {
		t.Fatal(err)
	}
	check("opened again")

	// A change that has nothing to do with the tax leaves it alone, whatever
	// the page sends as the saved figure.
	note := s.snapshot().Notes[2]
	note.Remarks, note.Tax.Saved = "Tarpaulin used", consignment.SavedTax{Rate: 1}
	if _, err := s.putNote(note); err != nil {
		t.Fatal(err)
	}
	check("after a remark")

	// The button moves one note; changing the freight works it out again too.
	if _, err := s.reworkTax(note.Number); err != nil {
		t.Fatal(err)
	}
	seven := s.snapshot().Notes[6]
	if _, err := s.reworkTax(seven.Number); err != nil {
		t.Fatal(err)
	}
	two := s.snapshot().Notes[1]
	two.Charges.FreightOverridePaise = 2000000
	if _, err := s.putNote(two); err != nil {
		t.Fatal(err)
	}
	d := s.snapshot()
	for i, wantTax := range map[int]consignment.Paise{1: 360000, 2: 180000, 6: 6000} {
		if got := consignment.TaxOn(d.Notes[i], d.Rates); got.Amount != wantTax || got.Ended != "" {
			t.Errorf("note %d: ₹%s, want ₹%s (%s)", i+1, got.Amount.Format(), wantTax.Format(), got.Ended)
		}
	}
}
