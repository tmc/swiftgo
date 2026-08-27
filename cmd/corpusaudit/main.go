// Command corpusaudit reports unresolved provenance for immutable
// documentation artifacts.
package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/tmc/swiftgo/internal/corpusaudit"
)

const indexPath = "internal/corpusaudit/testdata/provenance-records.json"

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	root, err := repositoryRoot()
	if err != nil {
		return err
	}
	paths, err := trackedJSON(root)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(filepath.Join(root, indexPath))
	if err != nil {
		return fmt.Errorf("read provenance index: %w", err)
	}
	index, err := corpusaudit.ParseIndex(data)
	if err != nil {
		return err
	}
	result, err := corpusaudit.Audit(paths, index, func(path string) ([]byte, error) {
		return os.ReadFile(filepath.Join(root, path))
	}, "")
	if err != nil {
		return err
	}
	for _, record := range result.Records {
		switch record.Disposition {
		case corpusaudit.Unresolved:
			fmt.Printf("UNRESOLVED %s\n", record.Path)
			for _, missing := range record.MissingInputs {
				fmt.Printf("  missing: %s\n", missing)
			}
		case corpusaudit.Resolved:
			fmt.Printf("RESOLVED   %s -> %s\n", record.Path, record.ProvenancePointer)
		case corpusaudit.Observation:
			fmt.Printf("OBSERVATION %s (mechanically verified runtime record)\n", record.Path)
		}
	}
	fmt.Printf("docs/specs corpus: resolved=%d unresolved=%d observations=%d total=%d\n",
		result.Resolved, result.Unresolved, result.Observations, len(result.Records))
	return result.Complete()
}

func repositoryRoot() (string, error) {
	out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return "", fmt.Errorf("find repository root: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}

func trackedJSON(root string) ([]string, error) {
	out, err := exec.Command("git", "-C", root, "ls-files", "-z", "--", ":(glob)docs/specs/**/*.json").Output()
	if err != nil {
		return nil, fmt.Errorf("enumerate tracked docs/specs JSON: %w", err)
	}
	fields := bytes.Split(bytes.TrimSuffix(out, []byte{0}), []byte{0})
	paths := make([]string, 0, len(fields))
	for _, field := range fields {
		if path := strings.TrimSpace(string(field)); path != "" {
			paths = append(paths, path)
		}
	}
	return paths, nil
}
