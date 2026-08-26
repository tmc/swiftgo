package main

import (
	"fmt"
	"os/exec"
	"runtime"
	"strings"

	"github.com/tmc/swiftgo/internal/gateledger"
	"github.com/tmc/swiftgo/internal/runtimematrix"
)

func r1Run() error {
	root := gateledger.ModuleRoot()
	commit, err := gateledger.HeadCommit()
	if err != nil {
		return fmt.Errorf("resolve HEAD: %w", err)
	}
	records, err := runtimematrix.LoadDir(root + "/docs/specs/runtime-matrix")
	if err != nil {
		return fmt.Errorf("load runtime matrix: %w", err)
	}

	section5, section5Err := deriveCommands("R1 clause 1 local controls", []testCommand{
		{"./swiftgen", "TestG2RuntimeCompatibility"},
		{"./swiftgen", "TestB0LedgerGate$"},
		{"./internal/census", "TestM0CensusGate"},
	})
	rootParity, rootParityErr := deriveCommands("R1 clause 2 replacement contract", []testCommand{
		{"./internal/census", "TestS6RFreeze"},
	})
	f1, f1Err := deriveCommands("R1 clause 3", []testCommand{
		{"./internal/cryptokit", "TestF1Consumer|TestF1CryptoKitRunningConsumer"},
		{"./swiftgen", "TestF1ClosureAdmission"},
		{"./internal/coreaidelegates", "TestF1ModelChainReachability"},
	})
	f2, f2Err := deriveCommands("R1 clause 4", []testCommand{
		{"./swiftgen", "TestF2SDKWideAccounting|TestF2Teeth"},
	})
	staged, err := gateledger.StagedBinary(root)
	if err != nil {
		return err
	}
	speclint := exec.Command("go", "run", "./cmd/speclint")
	speclint.Dir = root
	speclintOut, _ := speclint.CombinedOutput()
	bare, err := gateledger.ParseBareGenerated(speclintOut)
	if err != nil {
		return err
	}

	report := gateledger.DeriveR1(commit, gateledger.HostIdentity(), runtime.Version(), gateledger.SDKIdentity(), gateledger.R1Probe{
		RuntimeRecords: records,
		Section5:       section5,
		RootParity:     rootParity,
		F1:             f1,
		F1Detail:       stateDetail(f1, f1Err),
		F2:             f2,
		StagedBinary:   staged,
		BareGenerated:  bare,
	})
	fmt.Printf("R1 AUDIT\t%s\t%s\t%s\t%s\n", report.Commit, report.Host, report.Go, report.SDK)
	for _, clause := range report.Clauses {
		status := "RED"
		if clause.Pass {
			status = "HOLDS"
		}
		fmt.Printf("%s\t%d/6\t%s\t%s\n", status, clause.Number, clause.Name, clause.Detail)
	}
	fmt.Printf("R1\t%d of %d clauses hold\n", report.Passed(), len(report.Clauses))
	for _, item := range []struct {
		name string
		err  error
	}{
		{"clause 1 local controls", section5Err},
		{"clause 2 replacement contract", rootParityErr},
		{"clause 4", f2Err},
	} {
		if item.err != nil {
			return fmt.Errorf("%s: %w", item.name, item.err)
		}
	}
	if report.Passed() != len(report.Clauses) {
		return fmt.Errorf("R1 is not complete: %d of %d clauses hold", report.Passed(), len(report.Clauses))
	}
	return nil
}

type testCommand struct {
	pkg     string
	pattern string
}

func deriveCommands(id string, commands []testCommand) (gateledger.State, error) {
	root := gateledger.ModuleRoot()
	row := gateledger.Row{ID: gateledger.RowID(id), ExpectPass: true}
	for _, tc := range commands {
		cmd := exec.Command("go", "test", tc.pkg, "-run", tc.pattern, "-count=1", "-timeout", "90m", "-v")
		cmd.Dir = root
		row.Cmds = append(row.Cmds, cmd)
	}
	return gateledger.Derive(row)
}

func stateDetail(state gateledger.State, err error) string {
	if err == nil {
		return string(state)
	}
	detail := strings.ReplaceAll(err.Error(), "\n", " ")
	if len(detail) > 500 {
		detail = detail[:500] + "..."
	}
	return string(state) + ": " + detail
}
