//go:build darwin

package swiftgen

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

// TestAcceptedSymbolsArtifact requires every accepted fixture declaration to
// name the entry points it emitted. Set SWIFTGO_ACCEPTED_SYMBOLS_OUT to retain
// the exact index, identity, and symbol rows for an element-wise comparison.
func TestAcceptedSymbolsArtifact(t *testing.T) {
	res, _ := generate(t)
	for _, accepted := range res.Accepted {
		if len(accepted.Symbols) == 0 {
			t.Errorf("accepted index %d %q has no emitted symbol", accepted.Index, accepted.Identity)
		}
		for _, symbol := range accepted.Symbols {
			if symbol == "" {
				t.Errorf("accepted index %d %q has an empty emitted symbol", accepted.Index, accepted.Identity)
			}
		}
	}
	if t.Failed() {
		return
	}
	if path := os.Getenv("SWIFTGO_CONFORMANCE_OUT"); path != "" {
		if err := os.WriteFile(path, res.Files["conformance.json"], 0o644); err != nil {
			t.Fatal(err)
		}
	}

	path := os.Getenv("SWIFTGO_ACCEPTED_SYMBOLS_OUT")
	if path == "" {
		return
	}
	artifact := struct {
		Module   string                `json:"module"`
		Total    int                   `json:"total"`
		Accepted []AcceptedDeclaration `json:"accepted"`
	}{
		Module:   "swiftfixture",
		Total:    len(fixtureDecls),
		Accepted: res.Accepted,
	}
	data, err := json.MarshalIndent(artifact, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	data = append(data, '\n')
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestPlan013CompoundBindingsExecute(t *testing.T) {
	_, outDir := generate(t)
	const testName = "TestPlan013CompoundBindingsExecute"
	cmd := namedGoTestCommand(outDir, testName)
	out, err := runNamedGoTest(cmd, testName)
	if err != nil {
		t.Fatalf("generated package: %v\n%s", err, out)
	}
	t.Logf("required nested test %s ran and passed:\n%s", testName, out)
}

func TestPlan013InitializersAreUnique(t *testing.T) {
	res, _ := generate(t)
	accepted := make(map[int]AcceptedDeclaration, len(res.Accepted))
	for _, declaration := range res.Accepted {
		accepted[declaration.Index] = declaration
	}

	tests := []struct {
		parent string
		label  string
	}{
		{parent: "SwiftarrayxTracker", label: "id"},
		{parent: "SwifterrorxLocalizedError", label: "code"},
		{parent: "T2axTracker", label: "id"},
		{parent: "T2bxOwnedStorage", label: "code"},
		{parent: "T2bxAnyValueStorage", label: "code"},
	}
	for _, test := range tests {
		t.Run(test.parent, func(t *testing.T) {
			var candidates []int
			for i := range fixtureDecls {
				d := &fixtureDecls[i]
				if d.Kind == swiftinterface.KindInit && d.ParentType == test.parent {
					candidates = append(candidates, i)
				}
			}
			if len(candidates) != 1 {
				t.Fatalf("public initializer candidates = %d at indices %v, want exactly one", len(candidates), candidates)
			}
			i := candidates[0]
			d := &fixtureDecls[i]
			if len(d.Params) != 1 || d.Params[0].Label != test.label || d.Params[0].Type != "Swift.Int" {
				t.Fatalf("initializer parameters = %+v, want %s: Swift.Int", d.Params, test.label)
			}
			declaration, ok := accepted[i]
			if !ok {
				t.Fatalf("the only public initializer %q was not accepted", declIdentity(d))
			}
			if len(declaration.Symbols) != 1 {
				t.Fatalf("initializer symbols = %q, want exactly one", declaration.Symbols)
			}
		})
	}
}
