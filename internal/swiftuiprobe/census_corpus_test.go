package swiftuiprobe

import (
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// censusCorpusDir names an intentionally host-specific verified reproduction,
// not a live SDK comparison. Its hashes preserve the corpus reproduced from
// the recorded m4max, SwiftUI, compiler, and SDK inputs; a different host or
// SDK must not rewrite the pin to match its ambient environment.
const censusCorpusDir = "testdata/census"

type censusProvenance struct {
	SchemaVersion       int              `json:"schema_version"`
	Kind                string           `json:"kind"`
	VerifiedAtSwiftGo   string           `json:"verified_at_swiftgo_commit"`
	Host                string           `json:"host"`
	SwiftUICommit       string           `json:"swiftui_commit"`
	SwiftCompiler       string           `json:"swift_compiler"`
	Target              string           `json:"target"`
	SDKRoot             string           `json:"sdk_root"`
	SDKVersion          string           `json:"sdk_version"`
	SDKBuild            string           `json:"sdk_build"`
	SourceGlob          string           `json:"source_glob"`
	SourceFiles         int              `json:"source_files"`
	SourceTreeSHA256    string           `json:"source_tree_sha256"`
	SourceHashRecipe    string           `json:"source_hash_recipe"`
	SILGenRecipe        string           `json:"silgen_recipe"`
	NormalizedSILSHA256 string           `json:"normalized_silgen_sha256"`
	SILGenHashRecipe    string           `json:"silgen_hash_recipe"`
	TBDPath             string           `json:"tbd_path"`
	TBDSHA256           string           `json:"tbd_sha256"`
	GeneratorRef        string           `json:"generator_ref"`
	GeneratorSHA256     string           `json:"generator_sha256"`
	CensusGeneratorPath string           `json:"census_generator_path"`
	CensusGeneratorHash string           `json:"census_generator_sha256"`
	InterfaceInputs     []string         `json:"interface_inputs"`
	CensusNestedRows    int              `json:"census_nested_rows"`
	ExportedRows        int              `json:"exported_rows"`
	Artifacts           []censusArtifact `json:"artifacts"`
}

type censusArtifact struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Rows   int    `json:"rows"`
}

type censusCorpusStats struct {
	CensusRows int
	NestedRows int
	ExportRows int
	Exported   int
	DecoyFound bool
}

func TestCensusCorpusProvenance(t *testing.T) {
	provenance := readCensusProvenance(t)
	censusData := readCensusCorpusFile(t, "census.csv")
	exportData := readCensusCorpusFile(t, "swiftuicore-exports.csv")

	stats, err := validateCensusCorpus(provenance, censusData, exportData, "")
	if err != nil {
		t.Fatalf("null control RED: %v", err)
	}
	t.Logf("null control GREEN: kind=%q census_rows=%d export_rows=%d exported=%d sibling=%s sdk=%s build=%s",
		provenance.Kind, stats.CensusRows, stats.ExportRows, stats.Exported, provenance.SwiftUICommit, provenance.SDKVersion, provenance.SDKBuild)

	t.Run("missing provenance RED", func(t *testing.T) {
		mutated := provenance
		mutated.Kind = ""
		if _, err := validateCensusCorpus(mutated, censusData, exportData, ""); err == nil || !strings.Contains(err.Error(), "provenance missing, not a pass") {
			t.Fatalf("corpus without provenance was accepted: %v", err)
		} else {
			t.Logf("planted missing provenance RED: %v", err)
		}
	})

	t.Run("enumerator decoy found", func(t *testing.T) {
		const decoy = "__PLANTED_CENSUS_DECOY__"
		mutatedData := append(bytes.Clone(censusData), []byte("zz_planted.swift,"+decoy+",false\n")...)
		mutated := provenance
		setCensusArtifact(t, &mutated, "census.csv", mutatedData, 300)
		stats, err := validateCensusCorpus(mutated, mutatedData, exportData, decoy)
		if err != nil {
			t.Fatalf("planted decoy RED: %v", err)
		}
		if !stats.DecoyFound {
			t.Fatal("planted census row was not enumerated: instrument broken, not a pass")
		}
		t.Logf("planted enumerator decoy found among %d census rows", stats.CensusRows)
	})

	t.Run("invalid export verdict RED", func(t *testing.T) {
		mutatedData := bytes.Replace(exportData, []byte(",yes,"), []byte(",maybe,"), 1)
		if bytes.Equal(mutatedData, exportData) {
			t.Fatal("planted export mutation did not apply")
		}
		mutated := provenance
		setCensusArtifact(t, &mutated, "swiftuicore-exports.csv", mutatedData, 181)
		if _, err := validateCensusCorpus(mutated, censusData, mutatedData, ""); err == nil || !strings.Contains(err.Error(), "exported_in_tbd") {
			t.Fatalf("invalid export verdict was accepted: %v", err)
		} else {
			t.Logf("planted invalid export verdict RED: %v", err)
		}
	})
}

func readCensusProvenance(t *testing.T) censusProvenance {
	t.Helper()
	data := readCensusCorpusFile(t, "provenance.json")
	var provenance censusProvenance
	if err := json.Unmarshal(data, &provenance); err != nil {
		t.Fatalf("parse census provenance: %v", err)
	}
	return provenance
}

func readCensusCorpusFile(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(censusCorpusDir, name))
	if err != nil {
		t.Fatalf("read census corpus %s: %v", name, err)
	}
	return data
}

func setCensusArtifact(t *testing.T, provenance *censusProvenance, name string, data []byte, rows int) {
	t.Helper()
	for i := range provenance.Artifacts {
		if provenance.Artifacts[i].Path == name {
			provenance.Artifacts[i].SHA256 = fmt.Sprintf("%x", sha256.Sum256(data))
			provenance.Artifacts[i].Rows = rows
			return
		}
	}
	t.Fatalf("provenance does not enumerate artifact %s", name)
}

func validateCensusCorpus(provenance censusProvenance, censusData, exportData []byte, decoy string) (censusCorpusStats, error) {
	if provenance.SchemaVersion != 1 {
		return censusCorpusStats{}, fmt.Errorf("census provenance schema version %d, want 1: provenance missing, not a pass", provenance.SchemaVersion)
	}
	required := []struct {
		name  string
		value string
	}{
		{"kind", provenance.Kind}, {"verified_at_swiftgo_commit", provenance.VerifiedAtSwiftGo},
		{"host", provenance.Host}, {"swiftui_commit", provenance.SwiftUICommit},
		{"swift_compiler", provenance.SwiftCompiler}, {"target", provenance.Target},
		{"sdk_root", provenance.SDKRoot}, {"sdk_version", provenance.SDKVersion}, {"sdk_build", provenance.SDKBuild},
		{"source_glob", provenance.SourceGlob}, {"source_tree_sha256", provenance.SourceTreeSHA256},
		{"source_hash_recipe", provenance.SourceHashRecipe}, {"silgen_recipe", provenance.SILGenRecipe},
		{"normalized_silgen_sha256", provenance.NormalizedSILSHA256}, {"silgen_hash_recipe", provenance.SILGenHashRecipe},
		{"tbd_path", provenance.TBDPath}, {"tbd_sha256", provenance.TBDSHA256},
		{"generator_ref", provenance.GeneratorRef}, {"generator_sha256", provenance.GeneratorSHA256},
		{"census_generator_path", provenance.CensusGeneratorPath}, {"census_generator_sha256", provenance.CensusGeneratorHash},
	}
	for _, field := range required {
		if field.value == "" {
			return censusCorpusStats{}, fmt.Errorf("census provenance %s is empty: provenance missing, not a pass", field.name)
		}
	}
	if provenance.Kind != "verified reproduction" {
		return censusCorpusStats{}, fmt.Errorf("census provenance kind %q, want verified reproduction", provenance.Kind)
	}
	if len(provenance.InterfaceInputs) != 0 {
		return censusCorpusStats{}, fmt.Errorf("interface_inputs has %d entries, want zero: this corpus consumes source, SILGen, and TBD inputs", len(provenance.InterfaceInputs))
	}
	generatorData, err := os.ReadFile(filepath.Join("..", "..", provenance.CensusGeneratorPath))
	if err != nil {
		return censusCorpusStats{}, fmt.Errorf("read census generator: %w", err)
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(generatorData)); got != provenance.CensusGeneratorHash {
		return censusCorpusStats{}, fmt.Errorf("census generator sha256 %s, recorded %s", got, provenance.CensusGeneratorHash)
	}
	artifacts := map[string]censusArtifact{}
	for _, artifact := range provenance.Artifacts {
		if artifact.Path == "" || artifacts[artifact.Path].Path != "" {
			return censusCorpusStats{}, fmt.Errorf("invalid or duplicate artifact path %q", artifact.Path)
		}
		artifacts[artifact.Path] = artifact
	}
	if len(artifacts) != 2 {
		return censusCorpusStats{}, fmt.Errorf("provenance enumerated %d artifacts, want 2: instrument broken, not a pass", len(artifacts))
	}
	censusRows, nestedRows, decoyFound, err := validateCensusCSV(censusData, decoy)
	if err != nil {
		return censusCorpusStats{}, err
	}
	if provenance.SourceFiles <= 0 {
		return censusCorpusStats{}, fmt.Errorf("source_files is %d: provenance missing, not a pass", provenance.SourceFiles)
	}
	if nestedRows != provenance.CensusNestedRows {
		return censusCorpusStats{}, fmt.Errorf("census nested rows %d, recorded %d", nestedRows, provenance.CensusNestedRows)
	}
	exportRows, exported, err := validateExportCSV(exportData)
	if err != nil {
		return censusCorpusStats{}, err
	}
	if exported != provenance.ExportedRows {
		return censusCorpusStats{}, fmt.Errorf("exported rows %d, recorded %d", exported, provenance.ExportedRows)
	}
	checks := []struct {
		name string
		data []byte
		rows int
	}{
		{"census.csv", censusData, censusRows},
		{"swiftuicore-exports.csv", exportData, exportRows},
	}
	for _, check := range checks {
		artifact, ok := artifacts[check.name]
		if !ok {
			return censusCorpusStats{}, fmt.Errorf("provenance omitted %s: instrument broken, not a pass", check.name)
		}
		if got := fmt.Sprintf("%x", sha256.Sum256(check.data)); got != artifact.SHA256 {
			return censusCorpusStats{}, fmt.Errorf("%s sha256 %s, recorded %s", check.name, got, artifact.SHA256)
		}
		if check.rows != artifact.Rows {
			return censusCorpusStats{}, fmt.Errorf("%s rows %d, recorded %d", check.name, check.rows, artifact.Rows)
		}
	}
	return censusCorpusStats{CensusRows: censusRows, NestedRows: nestedRows, ExportRows: exportRows, Exported: exported, DecoyFound: decoyFound}, nil
}

func validateCensusCSV(data []byte, decoy string) (int, int, bool, error) {
	rows, err := csv.NewReader(bytes.NewReader(data)).ReadAll()
	if err != nil {
		return 0, 0, false, fmt.Errorf("parse census.csv: %w", err)
	}
	if len(rows) == 0 || !equalCSVRow(rows[0], []string{"file", "cdecl_name", "has_nested_block"}) {
		return 0, 0, false, fmt.Errorf("census.csv header is missing or changed")
	}
	seen := map[string]bool{}
	decoyFound := false
	nested := 0
	for i, row := range rows[1:] {
		if len(row) != 3 || row[0] == "" || row[1] == "" {
			return 0, 0, false, fmt.Errorf("census.csv row %d is incomplete", i+2)
		}
		isNested, err := strconv.ParseBool(row[2])
		if err != nil {
			return 0, 0, false, fmt.Errorf("census.csv row %d has_nested_block %q", i+2, row[2])
		}
		if isNested {
			nested++
		}
		if seen[row[1]] {
			return 0, 0, false, fmt.Errorf("census.csv duplicate cdecl_name %q", row[1])
		}
		seen[row[1]] = true
		decoyFound = decoyFound || row[1] == decoy
	}
	if len(rows) == 1 {
		return 0, 0, false, fmt.Errorf("census.csv contains zero data rows: instrument broken, not a pass")
	}
	return len(rows) - 1, nested, decoyFound, nil
}

func validateExportCSV(data []byte) (int, int, error) {
	rows, err := csv.NewReader(bytes.NewReader(data)).ReadAll()
	if err != nil {
		return 0, 0, fmt.Errorf("parse swiftuicore-exports.csv: %w", err)
	}
	if len(rows) == 0 || !equalCSVRow(rows[0], []string{"cdecl_name", "swift_api", "mangled_symbol", "exported_in_tbd", "notes"}) {
		return 0, 0, fmt.Errorf("swiftuicore-exports.csv header is missing or changed")
	}
	seen := map[string]bool{}
	exported := 0
	for i, row := range rows[1:] {
		if len(row) != 5 || row[0] == "" {
			return 0, 0, fmt.Errorf("swiftuicore-exports.csv row %d is incomplete", i+2)
		}
		if row[3] != "yes" && row[3] != "no" {
			return 0, 0, fmt.Errorf("swiftuicore-exports.csv row %d exported_in_tbd %q, want yes or no", i+2, row[3])
		}
		if seen[row[0]] {
			return 0, 0, fmt.Errorf("swiftuicore-exports.csv duplicate cdecl_name %q", row[0])
		}
		seen[row[0]] = true
		if row[3] == "yes" {
			exported++
		}
	}
	if len(rows) == 1 {
		return 0, 0, fmt.Errorf("swiftuicore-exports.csv contains zero data rows: instrument broken, not a pass")
	}
	return len(rows) - 1, exported, nil
}

func equalCSVRow(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range want {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}
