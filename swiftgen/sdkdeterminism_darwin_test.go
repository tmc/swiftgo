//go:build darwin

package swiftgen

// G1's second half: "the complete expanded fixture and selected SDK inputs
// parse deterministically" (generic-interop-roadmap-2026-08-14.md:193). The
// fixture half is gated by the per-fact deletion tests. This file gates the
// SDK half, and it replaces swiftinterface/swiftinterface_test.go's
// TestP4GateSDK, which walked the SDK, parsed exactly ONE file exactly ONCE,
// discarded the parse error, asserted nothing, and ended in a t.Logf. A gate
// that never parses anything twice says nothing about determinism.
//
// [LIMIT] "Selected SDK inputs" is read here as the interfaces the checked-in
// selection manifest names -- testdata/f0/f0-selection.json, the CryptoKit and
// CoreML arm64e interfaces of the SDK it pins BY BUILD -- and not as every
// .swiftinterface the host happens to carry. That is the reading the roadmap's
// own "explicit selection" gate uses (:133): selection is a checked-in
// manifest, and what is not selected is refused rather than absent. The
// consequence is that determinism is gated over two files this project
// actually generates from, and is NOT gated over the other ~886 interfaces in
// the SDK. Those are unmeasured, and this gate does not claim them.
//
// [LIMIT] DEV only. Nothing here has run on H27.

import (
	"fmt"
	"path/filepath"
	"sort"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

// g1ParseFacts parses one selected interface and returns one fact per retained
// thing: every field of every declaration, every protocol, and every typealias
// entry. The facts are what a later run must agree with.
//
// The whole struct is formatted rather than a chosen handful of fields,
// because a comparison over a field list can only see the fields someone
// thought to list: a parser that filled Substitutions in map order would pass
// a gate that compared names, modules and verdicts.
//
// The typealias table is a map and is therefore sorted here. That sort is the
// one place this gate deliberately cannot see an ordering difference, and it
// is sorted because Go's own map iteration is randomized -- an unsorted
// comparison would report the runtime's randomization as a parser defect every
// run. What the sort gives up is stated rather than hidden: a parser that
// changed WHICH aliases it retained is still caught, one that changed only the
// order they were inserted in is not, and a map has no order to change.
func g1ParseFacts(t *testing.T, path, module string) []string {
	t.Helper()
	// The parse error is a verdict. TestP4GateSDK wrote `parsed, _ :=` and
	// classified whatever came back, so a file that failed to parse was
	// indistinguishable from one that parsed to nothing.
	parsed, err := swiftinterface.ParseModuleFile(path, module)
	if err != nil {
		t.Fatalf("parse %s as %s: %v", path, module, err)
	}
	facts := make([]string, 0, len(parsed.Decls)+len(parsed.Protocols)+len(parsed.Typealiases))
	for i := range parsed.Decls {
		swiftinterface.Classify(&parsed.Decls[i], 0)
		facts = append(facts, fmt.Sprintf("decl %+v", parsed.Decls[i]))
	}
	for _, p := range parsed.Protocols {
		facts = append(facts, fmt.Sprintf("protocol %+v", p))
	}
	aliases := make([]string, 0, len(parsed.Typealiases))
	for k, v := range parsed.Typealiases {
		aliases = append(aliases, fmt.Sprintf("typealias %s = %s", k, v))
	}
	sort.Strings(aliases)
	facts = append(facts, aliases...)
	return facts
}

// g1Identity names a fact in a failure message. It is derived from the fact
// itself so that a fact whose spelling changed cannot be reported under its
// old name.
func g1Identity(fact string) string {
	if len(fact) > 120 {
		return fact[:120] + "..."
	}
	return fact
}

// TestG1SelectedSDKInputsParseDeterministically parses each selected SDK
// interface TWICE and requires the two runs to agree fact by fact.
//
// Element-wise, not a count and not a digest of the whole file: a count agrees
// when one declaration is gained and another lost, and a digest says only that
// something moved, never what. The gate names the first index that disagrees
// and prints both readings.
func TestG1SelectedSDKInputsParseDeterministically(t *testing.T) {
	man := readSelectionManifestFile(t, selectionManifestPath)
	root := selectionSDKRoot(t, man)

	// More than one file. TestP4GateSDK's `count == 1` was half of its
	// vacuity: one file cannot distinguish "this parser is deterministic"
	// from "this one input happens to be".
	if len(man.Scenarios) < 2 {
		t.Fatalf("the selection manifest names %d interfaces; determinism over one input is not measured", len(man.Scenarios))
	}
	for _, s := range man.Scenarios {
		t.Run(s.Module, func(t *testing.T) {
			path := filepath.Join(root, filepath.FromSlash(s.InterfaceRelative))
			first := g1ParseFacts(t, path, s.Module)
			second := g1ParseFacts(t, path, s.Module)

			// A file that parsed to nothing would make every
			// comparison below trivially true.
			if len(first) == 0 {
				t.Fatalf("%s parsed to no facts at all, so agreement between two runs says nothing", path)
			}
			if len(first) != len(second) {
				t.Fatalf("%s parsed to %d facts and then %d; the two runs disagree on how much is there",
					s.Module, len(first), len(second))
			}
			for i := range first {
				if first[i] != second[i] {
					t.Fatalf("%s fact %d differs between two parses of the same bytes:\nfirst:  %s\nsecond: %s",
						s.Module, i, g1Identity(first[i]), g1Identity(second[i]))
				}
			}
			t.Logf("%s: %d facts agreed across two parses of %s", s.Module, len(first), s.InterfaceRelative)
		})
	}
}
