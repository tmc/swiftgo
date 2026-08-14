// Swiftcensus generates and checks the M0 SwiftUI migration census of the
// frozen github.com/tmc/swiftui sibling commit.
//
// Usage:
//
//	swiftcensus write -o manifest.json
//	swiftcensus check -manifest manifest.json
//
// write generates the census from the frozen sibling commit (see
// internal/census FrozenCommit) and writes the machine-readable manifest.
// check regenerates the census from the same frozen tree and requires it to
// equal the checked-in manifest byte for byte, then runs the semantic gate:
// non-zero exact denominators read back from disk, every row classified
// exactly once, every example referencing accounted capabilities, and no
// SwiftUI completion percentage published.
//
// The sibling checkout defaults to the swiftui directory next to this module
// and can be overridden with SWIFTUI_SIBLING_REPO.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/tmc/swiftgo/internal/census"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "swiftcensus: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: swiftcensus <write|check> ...")
	}
	switch args[0] {
	case "write":
		return write(args[1:])
	case "check":
		return check(args[1:])
	default:
		return fmt.Errorf("unknown command %q", args[0])
	}
}

// materializeTree resolves the sibling repo and writes the frozen commit's
// tree into a fresh temporary directory, so the census never reads a dirty
// worktree. The caller removes the directory.
func materializeTree() (string, error) {
	repo, err := census.SiblingRepo()
	if err != nil {
		return "", err
	}
	dir, err := os.MkdirTemp("", "swiftcensus-*")
	if err != nil {
		return "", err
	}
	if err := census.MaterializeFrozenTree(repo, dir); err != nil {
		os.RemoveAll(dir)
		return "", err
	}
	return dir, nil
}

func write(args []string) error {
	fs := flag.NewFlagSet("write", flag.ContinueOnError)
	out := fs.String("o", "", "manifest file to write")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *out == "" {
		return fmt.Errorf("usage: swiftcensus write -o manifest.json")
	}
	tree, err := materializeTree()
	if err != nil {
		return err
	}
	defer os.RemoveAll(tree)
	policy := census.M0Policy()
	m, err := census.Generate(tree, policy)
	if err != nil {
		return fmt.Errorf("generate census: %w", err)
	}
	data, err := m.MarshalJSON()
	if err != nil {
		return fmt.Errorf("marshal manifest: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(*out), 0o755); err != nil {
		return fmt.Errorf("create output directory: %w", err)
	}
	if err := os.WriteFile(*out, append(data, '\n'), 0o644); err != nil {
		return fmt.Errorf("write manifest: %w", err)
	}
	fmt.Printf("census %s: root %d, overlays %d, examples %d, tagged files %d, cdecl %d\n",
		census.FrozenCommit[:8], m.Root.Denominator, len(m.Overlays), m.Examples.Denominator,
		m.BuildTags.Denominator, m.Bridge.CdeclDecls)
	return nil
}

func check(args []string) error {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	manifestPath := fs.String("manifest", "", "checked-in manifest to check")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *manifestPath == "" {
		return fmt.Errorf("usage: swiftcensus check -manifest manifest.json")
	}
	data, err := os.ReadFile(*manifestPath)
	if err != nil {
		return fmt.Errorf("read manifest: %w", err)
	}
	want, err := census.ManifestFromJSON(data)
	if err != nil {
		return fmt.Errorf("parse manifest: %w", err)
	}
	tree, err := materializeTree()
	if err != nil {
		return err
	}
	defer os.RemoveAll(tree)
	if err := census.CheckTree(tree, want, census.M0Policy()); err != nil {
		return fmt.Errorf("census check failed: %w", err)
	}
	fmt.Printf("census check passed: root %d, overlays %d, examples %d, tagged files %d\n",
		want.Root.Denominator, len(want.Overlays), want.Examples.Denominator, want.BuildTags.Denominator)
	return nil
}
