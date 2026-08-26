package main

import (
	"flag"
	"fmt"

	"github.com/tmc/swiftgo/internal/gateledger"
)

// mergeRun reconciles derivation records against the full row table.
// A row whose record is MISSING, or whose derivation commit is not an
// ancestor of HEAD, is a FAILING row — enumeration is not execution, and a
// guard on results misses missing runs.
func mergeRun(args []string) error {
	fs := flag.NewFlagSet("merge", flag.ContinueOnError)
	recordsPath := fs.String("records", "gateledger-records.json", "derivation records file (merged of light+heavy runs)")
	fs.Parse(args)
	records := []string{*recordsPath}

	head, err := gateledger.HeadCommit()
	if err != nil {
		return fmt.Errorf("resolve HEAD: %w", err)
	}
	var allRecs []gateledger.DerivationRecord
	for _, path := range records {
		rs, err := gateledger.LoadRecords(path)
		if err != nil {
			return fmt.Errorf("read records %s: %w", path, err)
		}
		allRecs = append(allRecs, rs...)
	}
	recs := allRecs
	byRow := map[gateledger.RowID]gateledger.DerivationRecord{}
	for _, r := range recs {
		byRow[r.Row] = r
	}

	bad := 0
	for _, row := range gateledger.Table() {
		rec, ok := byRow[row.ID]
		switch {
		case !ok:
			bad++
			fmt.Printf("RED\t%s\tno derivation record — never run\n", row.ID)
			continue
		case rec.Commit == "":
			bad++
			fmt.Printf("RED\t%s\trecord carries no commit\n", row.ID)
			continue
		}
		if !gateledger.IsAncestor(rec.Commit, head) {
			bad++
			fmt.Printf("RED\t%s\tderived at %s which is NOT an ancestor of HEAD %s\n",
				row.ID, rec.Commit[:8], head[:8])
			continue
		}
		fmt.Printf("OK\t%s\t%s @ %s\n", row.ID, rec.State, rec.Commit[:8])
	}

	// Planted-positive support: an injected fake row id must be reported RED.
	const decoy = "PLANTED-DECOY-NEVER-DERIVED"
	if _, ok := byRow[decoy]; !ok {
		bad++
		fmt.Printf("RED\t%s\t(planted positive) no derivation record\n", decoy)
	}

	if bad > 0 {
		return fmt.Errorf("%d row(s) failed merge validation (RED above)", bad)
	}
	return nil
}
