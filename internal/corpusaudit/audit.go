// Package corpusaudit audits provenance records for immutable specification
// artifacts.
package corpusaudit

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

const SchemaVersion = 1

type Disposition string

const (
	Resolved    Disposition = "resolved"
	Unresolved  Disposition = "unresolved"
	Observation Disposition = "observation"
)

type Index struct {
	SchemaVersion int      `json:"schema_version"`
	Records       []Record `json:"records"`
}

type Record struct {
	Path              string      `json:"path"`
	SHA256            string      `json:"sha256"`
	Disposition       Disposition `json:"disposition"`
	ProvenancePointer string      `json:"provenance_pointer,omitempty"`
	MissingInputs     []string    `json:"missing_inputs,omitempty"`
	Note              string      `json:"note,omitempty"`
}

type Result struct {
	Records      []Record
	Resolved     int
	Unresolved   int
	Observations int
	DecoyFound   bool
}

type ReadFile func(string) ([]byte, error)

func ParseIndex(data []byte) (Index, error) {
	var index Index
	if err := json.Unmarshal(data, &index); err != nil {
		return Index{}, fmt.Errorf("parse provenance index: %w", err)
	}
	return index, nil
}

func Audit(paths []string, index Index, readFile ReadFile, decoy string) (Result, error) {
	if index.SchemaVersion != SchemaVersion {
		return Result{}, fmt.Errorf("provenance index schema version %d, want %d: instrument broken, not a pass", index.SchemaVersion, SchemaVersion)
	}
	if len(paths) == 0 {
		return Result{}, fmt.Errorf("enumerated zero tracked docs/specs JSON files: instrument broken, not a pass")
	}
	paths = append([]string(nil), paths...)
	sort.Strings(paths)
	for i, path := range paths {
		if path == "" || i > 0 && path == paths[i-1] {
			return Result{}, fmt.Errorf("invalid or duplicate enumerated path %q", path)
		}
	}
	records := make(map[string]Record, len(index.Records))
	for _, record := range index.Records {
		if record.Path == "" || records[record.Path].Path != "" {
			return Result{}, fmt.Errorf("invalid or duplicate provenance record path %q", record.Path)
		}
		records[record.Path] = record
	}
	if len(records) != len(paths) {
		return Result{}, fmt.Errorf("provenance index has %d records for %d tracked JSON files", len(records), len(paths))
	}

	result := Result{Records: make([]Record, 0, len(paths))}
	for _, path := range paths {
		record, ok := records[path]
		if !ok {
			return Result{}, fmt.Errorf("tracked artifact %s has no provenance record", path)
		}
		data, err := readFile(path)
		if err != nil {
			return Result{}, fmt.Errorf("read tracked artifact %s: %w", path, err)
		}
		if got := fmt.Sprintf("%x", sha256.Sum256(data)); got != record.SHA256 {
			return Result{}, fmt.Errorf("tracked artifact %s sha256 %s, recorded %s", path, got, record.SHA256)
		}
		switch record.Disposition {
		case Resolved:
			if record.ProvenancePointer == "" || len(record.MissingInputs) != 0 {
				return Result{}, fmt.Errorf("resolved artifact %s must name provenance and have no missing inputs", path)
			}
			result.Resolved++
		case Unresolved:
			if len(record.MissingInputs) == 0 {
				return Result{}, fmt.Errorf("unresolved artifact %s names no missing inputs: work queue is incomplete", path)
			}
			result.Unresolved++
		case Observation:
			if record.ProvenancePointer != "" || len(record.MissingInputs) != 0 {
				return Result{}, fmt.Errorf("observation %s cannot carry generated-artifact provenance fields", path)
			}
			if err := checkRuntimeObservation(data); err != nil {
				return Result{}, fmt.Errorf("artifact %s was labeled observation but %w", path, err)
			}
			result.Observations++
		default:
			return Result{}, fmt.Errorf("artifact %s has unknown disposition %q", path, record.Disposition)
		}
		result.DecoyFound = result.DecoyFound || path == decoy
		result.Records = append(result.Records, record)
	}
	return result, nil
}

func (r Result) Complete() error {
	if len(r.Records) == 0 {
		return fmt.Errorf("audited zero provenance records: instrument broken, not a pass")
	}
	if r.Unresolved == 0 {
		return nil
	}
	var lines []string
	for _, record := range r.Records {
		if record.Disposition != Unresolved {
			continue
		}
		lines = append(lines, fmt.Sprintf("%s: missing %s", record.Path, strings.Join(record.MissingInputs, ", ")))
	}
	return fmt.Errorf("%d generated artifacts have unresolved provenance:\n%s", r.Unresolved, strings.Join(lines, "\n"))
}

func checkRuntimeObservation(data []byte) error {
	var object map[string]json.RawMessage
	if err := json.Unmarshal(data, &object); err != nil {
		return fmt.Errorf("does not parse as a runtime observation: %v", err)
	}
	topLevel := []string{"status", "product_version", "build", "hardware", "sdk", "swift_runtime", "go_version", "commands", "artifact", "physical"}
	if len(object) != len(topLevel) {
		return fmt.Errorf("does not match the runtime observation schema")
	}
	for _, name := range topLevel {
		if _, ok := object[name]; !ok {
			return fmt.Errorf("does not match the runtime observation schema")
		}
	}
	var row struct {
		Status         string          `json:"status"`
		ProductVersion string          `json:"product_version"`
		Build          string          `json:"build"`
		Hardware       string          `json:"hardware"`
		SDK            string          `json:"sdk"`
		SwiftRuntime   string          `json:"swift_runtime"`
		GoVersion      string          `json:"go_version"`
		Commands       json.RawMessage `json:"commands"`
		Artifact       json.RawMessage `json:"artifact"`
		Physical       map[string]any  `json:"physical"`
	}
	_ = json.Unmarshal(data, &row)
	if row.Status == "" || row.ProductVersion == "" || row.Build == "" || row.Hardware == "" || row.SDK == "" || row.SwiftRuntime == "" || row.GoVersion == "" {
		return fmt.Errorf("does not match the runtime observation schema")
	}
	physical := []string{"add", "reset", "add_after_reset", "quit", "final_teardown", "observed_by"}
	if len(row.Physical) != len(physical) {
		return fmt.Errorf("does not match the runtime observation schema")
	}
	for _, name := range physical {
		if _, ok := row.Physical[name]; !ok {
			return fmt.Errorf("does not match the runtime observation schema")
		}
	}
	if len(row.Commands) == 0 || len(row.Artifact) == 0 {
		return fmt.Errorf("does not match the runtime observation schema")
	}
	return nil
}
