package main

import (
	"fmt"
	"os/exec"
	"runtime"
	"strings"

	"github.com/tmc/swiftgo/internal/gateledger"
	"github.com/tmc/swiftgo/internal/runtimematrix"
)

func r1Run(out string) error {
	root := gateledger.ModuleRoot()
	commit, err := gateledger.HeadCommit()
	if err != nil {
		return fmt.Errorf("resolve HEAD: %w", err)
	}
	treeBefore, err := gateledger.TreeState(root)
	if err != nil {
		return err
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
	generated, err := gateledger.ParseGeneratedCitationAccounting(speclintOut)
	if err != nil {
		return err
	}

	commitAfter, err := gateledger.HeadCommit()
	if err != nil {
		return fmt.Errorf("resolve HEAD after derivation: %w", err)
	}
	treeAfter, err := gateledger.TreeState(root)
	if err != nil {
		return err
	}
	tree := treeBefore
	if treeAfter != "clean" {
		tree = treeAfter
	}
	if commitAfter != commit {
		tree = fmt.Sprintf("dirty: HEAD changed from %s to %s", commit, commitAfter)
	}
	report := gateledger.DeriveR1(commit, tree, gateledger.HostIdentity(), runtime.Version(), gateledger.SDKIdentity(), gateledger.R1Probe{
		RuntimeRecords: records,
		Section5:       section5,
		RootParity:     rootParity,
		F1:             f1,
		F1Detail:       stateDetail(f1, f1Err),
		F2:             f2,
		StagedBinary:   staged,
		Generated:      generated,
	})
	if out != "" {
		if err := gateledger.WriteR1Report(out, report); err != nil {
			return err
		}
	}
	printR1("R1 AUDIT", report)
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
	return report.Complete()
}

func r1ComposeRun(paths []string) error {
	if len(paths) == 0 {
		return fmt.Errorf("compose R1: derived 0 reports: instrument broken, not a pass")
	}
	reports := make([]gateledger.R1Report, 0, len(paths))
	for _, path := range paths {
		if path = strings.TrimSpace(path); path == "" {
			return fmt.Errorf("compose R1: empty report path")
		}
		report, err := gateledger.ReadR1Report(path)
		if err != nil {
			return fmt.Errorf("compose R1 from %s: %w", path, err)
		}
		reports = append(reports, report)
	}
	report, err := gateledger.ComposeR1(reports...)
	if err != nil {
		return fmt.Errorf("compose R1: %w", err)
	}
	printR1("R1 COMPOSED AUDIT", report)
	return report.Complete()
}

func printR1(label string, report gateledger.R1Report) {
	fmt.Printf("%s\t%s\n", label, report.Commit)
	for _, clause := range report.Clauses {
		status := "RED"
		if clause.Pass {
			status = "HOLDS"
		}
		fmt.Printf("%s\t%d/6\t%s\t%s\tcommit=%s\ttree=%s\thost=%s\tgo=%s\tsdk=%s\n", status, clause.Number, clause.Name, clause.Detail, clause.Commit, clause.Tree, clause.Host, clause.Go, clause.SDK)
	}
	fmt.Printf("R1\t%d of %d clauses hold\n", report.Passed(), len(report.Clauses))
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
