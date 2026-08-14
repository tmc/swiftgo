package swiftgen

import "testing"

func mkConformance(total int, accepted []AcceptedDeclaration, refused []Refusal) Conformance {
	return Conformance{Module: "swiftfixture", Total: total, Accepted: accepted, Refused: refused}
}

func ledgerOf(c Conformance) *Ledger {
	l, err := LedgerFromConformance(c)
	if err != nil {
		panic(err)
	}
	return l
}

// baseDecls returns the five ledger entries [TestLedgerCheck] freezes into
// its base conformance, so a test can hand the same entries to a malformed
// ledger of its own.
func baseDecls() []LedgerEntry {
	return []LedgerEntry{
		{Index: 0, Identity: "a", Verdict: VerdictAccepted},
		{Index: 1, Identity: "b", Verdict: VerdictAccepted},
		{Index: 2, Identity: "c", Verdict: VerdictAccepted},
		{Index: 3, Identity: "d", Verdict: VerdictRefused, Reason: "r1"},
		{Index: 4, Identity: "e", Verdict: VerdictRefused, Reason: "r1"},
	}
}

func TestLedgerCheck(t *testing.T) {
	base := mkConformance(5,
		[]AcceptedDeclaration{{Index: 0, Identity: "a"}, {Index: 1, Identity: "b"}, {Index: 2, Identity: "c"}},
		[]Refusal{{Index: 3, Identity: "d", Name: "d", Reason: "r1"}, {Index: 4, Identity: "e", Name: "e", Reason: "r1"}},
	)
	tests := []struct {
		name      string
		ledger    *Ledger
		got       Conformance
		wantError bool
	}{
		{name: "identical", ledger: ledgerOf(base), got: base, wantError: false},
		{
			name:   "missing index",
			ledger: ledgerOf(base),
			got: mkConformance(5,
				[]AcceptedDeclaration{{Index: 0, Identity: "a"}, {Index: 1, Identity: "b"}, {Index: 2, Identity: "c"}},
				[]Refusal{{Index: 3, Identity: "d", Name: "d", Reason: "r1"}}, // index 4 missing
			),
			wantError: true,
		},
		{
			name:   "duplicate index",
			ledger: ledgerOf(base),
			got: mkConformance(5,
				[]AcceptedDeclaration{{Index: 0, Identity: "a"}, {Index: 1, Identity: "b"}, {Index: 2, Identity: "c"}},
				[]Refusal{{Index: 3, Identity: "d", Name: "d", Reason: "r1"}, {Index: 3, Identity: "e", Name: "e", Reason: "r1"}},
			),
			wantError: true,
		},
		{
			name:   "changed identity",
			ledger: ledgerOf(base),
			got: mkConformance(5,
				[]AcceptedDeclaration{{Index: 0, Identity: "a"}, {Index: 1, Identity: "b"}, {Index: 2, Identity: "c"}},
				[]Refusal{{Index: 3, Identity: "d-changed", Name: "d", Reason: "r1"}, {Index: 4, Identity: "e", Name: "e", Reason: "r1"}},
			),
			wantError: true,
		},
		{
			name:   "verdict flip",
			ledger: ledgerOf(base),
			got: mkConformance(5,
				[]AcceptedDeclaration{{Index: 0, Identity: "a"}, {Index: 1, Identity: "b"}, {Index: 2, Identity: "c"}, {Index: 3, Identity: "d"}},
				[]Refusal{{Index: 4, Identity: "e", Name: "e", Reason: "r1"}},
			),
			wantError: true,
		},
		{
			name:   "histogram drift",
			ledger: ledgerOf(base),
			got: mkConformance(5,
				[]AcceptedDeclaration{{Index: 0, Identity: "a"}, {Index: 1, Identity: "b"}, {Index: 2, Identity: "c"}},
				[]Refusal{{Index: 3, Identity: "d", Name: "d", Reason: "r1"}, {Index: 4, Identity: "e", Name: "e", Reason: "r2"}},
			),
			wantError: true,
		},
		{
			// The check is total on both sides: a ledger that lost an
			// entry, duplicated one, or carries an out-of-range index must
			// fail even though the conformance is the untouched base.
			name:      "ledger missing index",
			ledger:    mkLedger(5, baseDecls()[:4]...),
			got:       base,
			wantError: true,
		},
		{
			name:      "ledger duplicate index",
			ledger:    mkLedger(5, append(append([]LedgerEntry{}, baseDecls()[:2]...), baseDecls()[1])...),
			got:       base,
			wantError: true,
		},
		{
			name:      "ledger out-of-range index",
			ledger:    mkLedger(5, append(append([]LedgerEntry{}, baseDecls()[:2]...), LedgerEntry{Index: 9})...),
			got:       base,
			wantError: true,
		},
		{
			name:      "total mismatch",
			ledger:    ledgerOf(base),
			got:       mkConformance(4, base.Accepted, base.Refused[:1]),
			wantError: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.ledger.Check(tt.got)
			if (err != nil) != tt.wantError {
				t.Errorf("Check() error = %v, wantError %v", err, tt.wantError)
			}
		})
	}
}

func mkLedger(total int, decls ...LedgerEntry) *Ledger {
	return &Ledger{Module: "swiftfixture", Total: total, Declarations: decls}
}

func TestLedgerFromConformance(t *testing.T) {
	c := mkConformance(4,
		[]AcceptedDeclaration{{Index: 0, Identity: "a"}, {Index: 2, Identity: "c"}},
		[]Refusal{{Index: 1, Identity: "b", Name: "b", Reason: "r1"}, {Index: 3, Identity: "d", Name: "d", Reason: "r2"}},
	)
	l, err := LedgerFromConformance(c)
	if err != nil {
		t.Fatal(err)
	}
	if l.Module != "swiftfixture" || l.Total != 4 {
		t.Errorf("module=%q total=%d, want swiftfixture 4", l.Module, l.Total)
	}
	wantVerdicts := []Verdict{VerdictAccepted, VerdictRefused, VerdictAccepted, VerdictRefused}
	for i, want := range wantVerdicts {
		if l.Declarations[i].Verdict != want {
			t.Errorf("declaration %d verdict = %q, want %q", i, l.Declarations[i].Verdict, want)
		}
	}
	if l.ReasonHistogram["r1"] != 1 || l.ReasonHistogram["r2"] != 1 {
		t.Errorf("histogram = %v, want r1=1 r2=1", l.ReasonHistogram)
	}
	// The frozen ledger must round-trip and still check cleanly.
	data, err := LedgerJSON(l, "  ")
	if err != nil {
		t.Fatal(err)
	}
	back, err := LedgerUnmarshal(data)
	if err != nil {
		t.Fatal(err)
	}
	if err := back.Check(c); err != nil {
		t.Errorf("round-tripped ledger no longer checks: %v", err)
	}
}
