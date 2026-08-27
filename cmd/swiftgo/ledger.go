package main

import (
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/tmc/swiftgo/swiftgen"
)

// ledgerCmd implements "swiftgo ledger", which writes and checks the frozen
// fixture-conformance ledger.
//
//	swiftgo ledger write -conformance path -source path -interface path -verified-at-commit hash -recipe command -o ledger.json
//	swiftgo ledger check -conformance path -ledger ledger.json -source path -interface path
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
	source := fs.String("source", "", "source file from which the interface was compiled")
	iface := fs.String("interface", "", "compiler-emitted interface consumed by the generator")
	verifiedAt := fs.String("verified-at-commit", "", "commit whose tracked tree reproduced the ledger")
	recipe := fs.String("recipe", "", "actual command that generated the conformance input")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *conformance == "" || *out == "" || *source == "" || *iface == "" || *verifiedAt == "" || *recipe == "" || fs.NArg() != 0 {
		return fmt.Errorf("usage: swiftgo ledger write -conformance path -source path -interface path -verified-at-commit hash -recipe command -o ledger.json")
	}
	c, err := readConformance(*conformance)
	if err != nil {
		return err
	}
	ledger, err := swiftgen.LedgerFromConformance(c)
	if err != nil {
		return fmt.Errorf("freeze conformance: %w", err)
	}
	ledger.Provenance, err = ledgerProvenance(*source, *iface, *verifiedAt, *recipe)
	if err != nil {
		return err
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

func ledgerProvenance(source, iface, verifiedAt, recipe string) (swiftgen.LedgerProvenance, error) {
	host, err := os.Hostname()
	if err != nil {
		return swiftgen.LedgerProvenance{}, fmt.Errorf("hostname: %w", err)
	}
	compiler, err := ledgerCommand("swiftc", "--version")
	if err != nil {
		return swiftgen.LedgerProvenance{}, err
	}
	target := ""
	for _, line := range strings.Split(compiler, "\n") {
		if strings.HasPrefix(line, "Target: ") {
			target = strings.TrimPrefix(line, "Target: ")
		}
	}
	if target == "" {
		return swiftgen.LedgerProvenance{}, fmt.Errorf("swiftc --version did not report a target")
	}
	sdkRoot, err := ledgerCommand("xcrun", "--show-sdk-path")
	if err != nil {
		return swiftgen.LedgerProvenance{}, err
	}
	sdkVersion, err := ledgerCommand("xcrun", "--show-sdk-version")
	if err != nil {
		return swiftgen.LedgerProvenance{}, err
	}
	sdkBuild, err := ledgerCommand("xcrun", "--show-sdk-build-version")
	if err != nil {
		return swiftgen.LedgerProvenance{}, err
	}
	sourceHash, err := ledgerFileHash(source)
	if err != nil {
		return swiftgen.LedgerProvenance{}, err
	}
	interfaceHash, err := ledgerFileHash(iface)
	if err != nil {
		return swiftgen.LedgerProvenance{}, err
	}
	return swiftgen.LedgerProvenance{
		Kind:             "verified reproduction",
		VerifiedAtCommit: verifiedAt,
		Host:             host,
		SwiftCompiler:    compiler,
		Target:           target,
		SDKRoot:          sdkRoot,
		SDKVersion:       sdkVersion,
		SDKBuild:         sdkBuild,
		SourcePath:       filepath.ToSlash(source),
		SourceSHA256:     sourceHash,
		InterfaceSHA256:  interfaceHash,
		HashRecipe:       "sha256(source bytes); sha256(compiler-emitted .swiftinterface bytes)",
		Recipe:           recipe,
	}, nil
}

func ledgerCommand(name string, args ...string) (string, error) {
	out, err := exec.Command(name, args...).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err)
	}
	return strings.TrimSpace(string(out)), nil
}

func ledgerFileHash(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read provenance input %s: %w", path, err)
	}
	return fmt.Sprintf("%x", sha256.Sum256(data)), nil
}

func ledgerCheck(args []string) error {
	fs := flag.NewFlagSet("ledger check", flag.ContinueOnError)
	conformance := fs.String("conformance", "", "conformance.json to check")
	ledgerPath := fs.String("ledger", "", "checked-in ledger to check against")
	source := fs.String("source", "", "source file from which the interface was compiled")
	iface := fs.String("interface", "", "compiler-emitted interface consumed by the generator")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *conformance == "" || *ledgerPath == "" || *source == "" || *iface == "" || fs.NArg() != 0 {
		return fmt.Errorf("usage: swiftgo ledger check -conformance path -ledger ledger.json -source path -interface path")
	}
	data, err := os.ReadFile(*ledgerPath)
	if err != nil {
		return fmt.Errorf("read ledger: %w", err)
	}
	ledger, err := swiftgen.LedgerUnmarshal(data)
	if err != nil {
		return err
	}
	provenance, err := ledgerProvenance(*source, *iface, ledger.Provenance.VerifiedAtCommit, ledger.Provenance.Recipe)
	if err != nil {
		return err
	}
	if err := ledger.CheckProvenance(provenance); err != nil {
		return fmt.Errorf("ledger provenance check failed: %w", err)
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
