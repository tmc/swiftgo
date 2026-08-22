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
