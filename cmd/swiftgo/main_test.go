package main

import (
	"os"
	"path/filepath"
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
