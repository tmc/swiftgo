package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/tmc/swiftgo/swiftgen"
)

// ledgerCmd implements "swiftgo ledger", which writes and checks the frozen
// fixture-conformance ledger.
//
//	swiftgo ledger write -conformance path -o ledger.json
//	swiftgo ledger check -conformance path -ledger ledger.json
//
// write freezes a generated conformance.json into a ledger. check reads a
// ledger and a conformance.json back from disk and reports the first
// divergence. The printout counts refused declarations, not distinct reasons,
// so a reader does not mistake the histogram width for the refusal count.
func ledgerCmd(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: swiftgo ledger <write|check> ...")
	}
	switch args[0] {
	case "write":
		return ledgerWrite(args[1:])
	case "check":
		return ledgerCheck(args[1:])
	default:
		return fmt.Errorf("unknown ledger subcommand %q", args[0])
	}
}

func ledgerWrite(args []string) error {
	fs := flag.NewFlagSet("ledger write", flag.ContinueOnError)
	conformance := fs.String("conformance", "", "conformance.json to freeze")
	out := fs.String("o", "", "ledger file to write")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *conformance == "" || *out == "" {
		return fmt.Errorf("usage: swiftgo ledger write -conformance path -o ledger.json")
	}
	c, err := readConformance(*conformance)
	if err != nil {
		return err
	}
	ledger, err := swiftgen.LedgerFromConformance(c)
	if err != nil {
		return fmt.Errorf("freeze conformance: %w", err)
	}
	data, err := swiftgen.LedgerJSON(ledger, "  ")
	if err != nil {
		return fmt.Errorf("marshal ledger: %w", err)
	}
	if err := os.WriteFile(*out, append(data, '\n'), 0o644); err != nil {
		return fmt.Errorf("write ledger: %w", err)
	}
	fmt.Printf("ledger %s: %d declarations, %d refused\n", *out, ledger.Total, len(c.Refused))
	return nil
}

func ledgerCheck(args []string) error {
	fs := flag.NewFlagSet("ledger check", flag.ContinueOnError)
	conformance := fs.String("conformance", "", "conformance.json to check")
	ledgerPath := fs.String("ledger", "", "checked-in ledger to check against")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *conformance == "" || *ledgerPath == "" {
		return fmt.Errorf("usage: swiftgo ledger check -conformance path -ledger ledger.json")
	}
	data, err := os.ReadFile(*ledgerPath)
	if err != nil {
		return fmt.Errorf("read ledger: %w", err)
	}
	ledger, err := swiftgen.LedgerUnmarshal(data)
	if err != nil {
		return err
	}
	c, err := readConformance(*conformance)
	if err != nil {
		return err
	}
	if err := ledger.Check(c); err != nil {
		return fmt.Errorf("ledger check failed: %w", err)
	}
	fmt.Printf("ledger check passed: %d declarations, %d accepted, %d refused\n",
		ledger.Total, len(c.Accepted), len(c.Refused))
	return nil
}

// readConformance reads a generated conformance.json. The file's accepted
// entries are plain index/identity pairs; the refused entries carry a reason.
func readConformance(path string) (swiftgen.Conformance, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return swiftgen.Conformance{}, fmt.Errorf("read conformance: %w", err)
	}
	var c swiftgen.Conformance
	if err := json.Unmarshal(data, &c); err != nil {
		return swiftgen.Conformance{}, fmt.Errorf("parse conformance: %w", err)
	}
	return c, nil
}
