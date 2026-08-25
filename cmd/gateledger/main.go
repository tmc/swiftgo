// Command gateledger runs the derivation table for the section-5/6 gate
// ledger and prints a machine-derived column beside the hand-written one.
//
// DISAGREEMENT between derived and hand-written status is an ERROR, not a
// warning: either the evidence rotted or the ledger misdescribes reality.
// NOT-DERIVABLE rows are listed with their reason — they are first-class,
// never guesses.
//
// Usage:
//
//	gateledger            # derive all wired rows
package main

import (
	"fmt"
	"os"

	"github.com/tmc/swiftgo/internal/gateledger"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "gateledger:", err)
		os.Exit(1)
	}
}

func run() error {
	rows := gateledger.Table()
	disagreements := 0
	for _, r := range rows {
		state, err := gateledger.Derive(r)
		switch {
		case err != nil:
			disagreements++
			fmt.Printf("DISAGREE\t%s\t%s\t%v\n", r.ID, state, err)
		case state == gateledger.NotDerivable:
			fmt.Printf("NOT-DERIVABLE\t%s\t%s\n", r.ID, r.NoControl)
		default:
			fmt.Printf("%s\t%s\t%s\n", state, r.ID, r.Note)
		}
	}
	if disagreements > 0 {
		return fmt.Errorf("%d row(s) disagree with hand-written status", disagreements)
	}
	return nil
}
