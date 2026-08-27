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
//	gateledger            # derive all wired non-heavy rows; writes records
//	gateledger -heavy     # derive Heavy rows only (tagged teeth, ~15m)
//	gateledger -merge -records <file>
//	                        # reconcile records: any row missing, or derived
//	                        # at a commit that is not an ancestor of HEAD,
//	                        # is RED — never absent, never stale-warned
//	gateledger -r1 -r1-out <file>
//	                        # derive and retain a host-stamped R1 report
//	gateledger -r1-compose <file1>,<file2>
//	                        # compose same-commit clauses across hosts
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/tmc/swiftgo/internal/gateledger"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "gateledger:", err)
		os.Exit(1)
	}
}

func run() error {
	heavy := flag.Bool("heavy", false, "derive only Heavy rows (tagged mutation-teeth suites)")
	merge := flag.Bool("merge", false, "reconcile derivation records instead of deriving")
	r1 := flag.Bool("r1", false, "derive the six R1 release-candidate clauses from the current tree and host")
	r1Out := flag.String("r1-out", "", "write the host-stamped R1 report here")
	r1Compose := flag.String("r1-compose", "", "compose comma-separated host-stamped R1 reports")
	records := flag.String("records", "", "derivation records file to WRITE (set this on both light and heavy runs, merging the files between them)")
	out := flag.String("out", "", "write derivation records here instead of -records")
	flag.Parse()

	if *merge {
		return mergeRun([]string{*records})
	}
	if *r1Compose != "" {
		return r1ComposeRun(strings.Split(*r1Compose, ","))
	}
	if *r1 {
		return r1Run(*r1Out)
	}

	all := gateledger.Table()
	var rows []gateledger.Row
	for _, r := range all {
		if *heavy == r.Heavy {
			rows = append(rows, r)
		}
	}
	head, err := gateledger.HeadCommit()
	if err != nil {
		return fmt.Errorf("resolve HEAD: %w", err)
	}

	disagreements := 0
	var recs []gateledger.DerivationRecord
	for _, r := range rows {
		state, derr := gateledger.Derive(r)
		recs = append(recs, gateledger.DerivationRecord{
			Row:       r.ID,
			Commit:    head,
			State:     state,
			DerivedAt: time.Now().UTC().Format(time.RFC3339),
			Detail:    r.Note,
		})
		switch {
		case derr != nil:
			disagreements++
			fmt.Printf("DISAGREE\t%s\t%s\t%v\n", r.ID, state, derr)
		case state == gateledger.NotDerivable:
			fmt.Printf("NOT-DERIVABLE\t%s\t%s\n", r.ID, r.NoControl)
		default:
			fmt.Printf("%s\t%s\t%s\n", state, r.ID, r.Note)
		}
	}

	dest := *out
	if dest == "" {
		dest = *records
	}
	if dest != "" {
		existing, lerr := gateledger.LoadRecords(dest)
		if lerr == nil {
			byRow := map[gateledger.RowID]bool{}
			for _, r := range recs {
				byRow[r.Row] = true
			}
			for _, old := range existing {
				if !byRow[old.Row] {
					recs = append(recs, old) // keep the other lane's fresh records
				}
			}
		}
		if serr := gateledger.SaveRecords(dest, recs); serr != nil {
			return fmt.Errorf("write records: %w", serr)
		}
	}

	if disagreements > 0 {
		return fmt.Errorf("%d row(s) disagree with hand-written status", disagreements)
	}
	return nil
}
