package main

import "testing"

func TestCountTests(t *testing.T) {
	in := "ok  a 0.1s\n--- PASS: X (0s)\n--- FAIL: Y (0s)\n--- SKIP: Z (0s)\n"
	if got := countTests(in); got != 3 {
		t.Fatalf("countTests = %d, want 3", got)
	}
	if got := countTests("no tests to run\nPASS"); got != 0 {
		t.Fatalf("countTests empty = %d, want 0", got)
	}
}

func TestFirstFailure(t *testing.T) {
	in := "ok  a 0.1s\n--- FAIL: TestY (0.0s)\nFAIL\tb 0.2s\n"
	if got := firstFailure(in); got != "--- FAIL: TestY (0.0s)" {
		t.Fatalf("firstFailure = %q", got)
	}
}

func TestLedgerRowCount(t *testing.T) {
	// The ledger has 45 rows (10 + 8 + 6 + 5 + 21 minus overlaps as enumerated).
	n := len(rows())
	if n < 40 || n > 50 {
		t.Fatalf("rows() = %d, outside ledger range", n)
	}
	absent := 0
	for _, r := range rows() {
		if r.Run == "" {
			absent++
		}
	}
	if absent == 0 {
		t.Fatal("no ABSENT rows: runner claims everything is runnable")
	}
}

func TestVerdict(t *testing.T) {
	if s, _ := verdict(true, ""); s != "GREEN" {
		t.Fatal("verdict true should be GREEN")
	}
	if s, d := verdict(false, "x"); s != "RED" || d != "x" {
		t.Fatal("verdict false should be RED carrying detail")
	}
}
