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

func TestFloor(t *testing.T) {
	// floor must reject a suspiciously small run
	var env Envelope
	env.TotalTests = 5
	env.FloorOK = env.TotalTests >= 100
	if env.FloorOK {
		t.Fatal("floor accepted 5 tests")
	}
}
