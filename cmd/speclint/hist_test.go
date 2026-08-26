package main

import "testing"

func TestHistRE(t *testing.T) {
	hist := "By declaring file: `app.go` 23, `view.go` 15, `views.go` 12, `state.go` 4,"
	if !histRE.MatchString(hist) {
		t.Errorf("histogram NOT matched as data: %q", hist)
	}
	real := "see `swiftgen/swiftgen.go:144-153` for the policy"
	if histRE.MatchString(real) {
		t.Error("real citation falsely matched as histogram")
	}
}
