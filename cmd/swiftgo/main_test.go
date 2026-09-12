package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDecodeJSONRejectsUnknownAndTrailingValues(t *testing.T) {
	for _, test := range []struct {
		name string
		data string
	}{
		{name: "unknown field", data: `{"value": 1, "extra": 2}`},
		{name: "trailing value", data: `{"value": 1} {"value": 2}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			var got struct {
				Value int `json:"value"`
			}
			if err := decodeJSON([]byte(test.data), &got); err == nil {
				t.Fatal("decodeJSON succeeded")
			}
		})
	}
}

func TestCensusRejectsInvalidConfigBeforeProbing(t *testing.T) {
	dir := t.TempDir()
	config := filepath.Join(dir, "census.json")
	if err := os.WriteFile(config, []byte(`{"inputs": [{"name": "Demo"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := census([]string{"-config", config, "-o", filepath.Join(dir, "report.json")}); err == nil {
		t.Fatal("census accepted incomplete input")
	}
}

func TestCensusInputExpectedTotal(t *testing.T) {
	input := censusInput{Name: "Demo", ExpectedTotal: 3}
	if err := validateCensusTotal(input, 2); err == nil {
		t.Fatal("census accepted a mutated declaration total")
	}
}

// TestGoTestRequiresDifferentialToRun pins the property that makes verify a
// gate: go test exits 0 when -run matches no test, so a package whose
// differential is absent or renamed must fail, not pass by finding nothing.
func TestGoTestRequiresDifferentialToRun(t *testing.T) {
	for _, test := range []struct {
		name string
		test string
		want string
	}{
		{
			name: "no differential",
			test: "package p\n\nimport \"testing\"\n\nfunc TestOther(t *testing.T) {}\n",
			want: "no TestDifferential ran",
		},
		{
			name: "differential runs",
			test: "package p\n\nimport \"testing\"\n\nfunc TestDifferential(t *testing.T) {}\n",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module p\n\ngo 1.22\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "p_test.go"), []byte(test.test), 0o644); err != nil {
				t.Fatal(err)
			}
			err := goTest(dir, ".")
			if test.want == "" {
				if err != nil {
					t.Fatalf("goTest: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatal("goTest accepted a package with no differential")
			}
			if !strings.Contains(err.Error(), test.want) {
				t.Fatalf("goTest error = %v, want it to contain %q", err, test.want)
			}
		})
	}
}

func TestClassifyResolvesQualifiedExtension(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "Demo.swiftinterface")
	if err := os.WriteFile(path, []byte("public final class Box {}\nextension Demo::Box {\n public init(_ value: Swift.Int)\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	parsed, err := classify(path, "Demo", nil)
	if err != nil {
		t.Fatal(err)
	}
	decls := parsed.Decls
	if len(decls) != 2 || !decls[1].ExtensionResolved {
		t.Fatalf("classify declarations = %+v", decls)
	}
}

// TestIdentityListHoldsAMultiParameterIdentity pins the reason -failableinits
// is a repeated flag and not a comma-separated one.
//
// A declaration identity spells its parameter list, so a two-parameter
// initializer's identity contains ", " inside itself. Under splitList that
// identity became two fragments, neither of which named any declaration; the
// admission was therefore unrepresentable, and it failed silently.
func TestIdentityListHoldsAMultiParameterIdentity(t *testing.T) {
	const twoParams = "Foundation.URL.init?(string: Swift.String, encodingInvalidCharacters: Swift.Bool)"
	const oneParam = "Foundation.URL.init?(string: Swift.String)"

	if got := splitList(twoParams); len(got) != 2 {
		t.Fatalf("splitList(%q) = %v (%d entries), want the 2 fragments that motivated the repeated flag", twoParams, got, len(got))
	}

	var l identityList
	for _, id := range []string{oneParam, twoParams} {
		if err := l.Set(id); err != nil {
			t.Fatalf("Set(%q): %v", id, err)
		}
	}
	if len(l) != 2 || l[0] != oneParam || l[1] != twoParams {
		t.Fatalf("identityList = %#v, want both identities whole and in order", []string(l))
	}
	if err := l.Set(""); err == nil {
		t.Error("Set(\"\") succeeded; an empty identity names nothing and must not be collected")
	}
}
