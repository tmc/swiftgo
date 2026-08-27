package corpusaudit

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func TestAuditPolarity(t *testing.T) {
	files := map[string][]byte{
		"docs/specs/generated-a.json":         []byte(`{"population":[1,2]}`),
		"docs/specs/generated-b.json":         []byte(`{"population":[3]}`),
		"docs/specs/runtime-matrix/host.json": runtimeObservationJSON(),
	}
	paths := sortedMapKeys(files)
	index := Index{SchemaVersion: SchemaVersion, Records: []Record{
		resolvedRecord("docs/specs/generated-a.json", files["docs/specs/generated-a.json"]),
		resolvedRecord("docs/specs/generated-b.json", files["docs/specs/generated-b.json"]),
		observationRecord("docs/specs/runtime-matrix/host.json", files["docs/specs/runtime-matrix/host.json"]),
	}}
	readFile := mapReader(files)

	t.Run("fully complete null GREEN", func(t *testing.T) {
		result, err := Audit(paths, index, readFile, "")
		if err != nil {
			t.Fatal(err)
		}
		if err := result.Complete(); err != nil {
			t.Fatalf("complete scratch record RED: %v", err)
		}
		t.Logf("fully complete null GREEN: resolved=%d unresolved=%d observations=%d total=%d",
			result.Resolved, result.Unresolved, result.Observations, len(result.Records))
	})

	t.Run("enumerator decoy found", func(t *testing.T) {
		const decoy = "docs/specs/planted-decoy.json"
		mutatedFiles := cloneFiles(files)
		mutatedFiles[decoy] = []byte(`{"population":[4]}`)
		mutated := index
		mutated.Records = append(append([]Record(nil), index.Records...), resolvedRecord(decoy, mutatedFiles[decoy]))
		result, err := Audit(sortedMapKeys(mutatedFiles), mutated, mapReader(mutatedFiles), decoy)
		if err != nil {
			t.Fatal(err)
		}
		if !result.DecoyFound {
			t.Fatal("planted artifact was not enumerated: instrument broken, not a pass")
		}
		t.Logf("planted enumerator decoy found among %d tracked JSON files", len(result.Records))
	})

	t.Run("missing record RED", func(t *testing.T) {
		mutated := index
		mutated.Records = append([]Record(nil), index.Records[:2]...)
		if _, err := Audit(paths, mutated, readFile, ""); err == nil || !strings.Contains(err.Error(), "records for") {
			t.Fatalf("missing provenance record was accepted: %v", err)
		} else {
			t.Logf("planted missing record RED: %v", err)
		}
	})

	t.Run("artifact hash drift RED", func(t *testing.T) {
		mutatedFiles := cloneFiles(files)
		mutatedFiles[paths[0]] = append(mutatedFiles[paths[0]], '\n')
		if _, err := Audit(paths, index, mapReader(mutatedFiles), ""); err == nil || !strings.Contains(err.Error(), "sha256") {
			t.Fatalf("artifact hash drift was accepted: %v", err)
		} else {
			t.Logf("planted artifact hash drift RED: %v", err)
		}
	})

	t.Run("one unresolved prevents combined pass", func(t *testing.T) {
		mutated := index
		mutated.Records = append([]Record(nil), index.Records...)
		mutated.Records[1].Disposition = Unresolved
		mutated.Records[1].ProvenancePointer = ""
		mutated.Records[1].MissingInputs = []string{"SDK identity", "compiler version"}
		result, err := Audit(paths, mutated, readFile, "")
		if err != nil {
			t.Fatal(err)
		}
		if err := result.Complete(); err == nil || !strings.Contains(err.Error(), "generated-b.json: missing SDK identity, compiler version") {
			t.Fatalf("one unresolved artifact produced a combined pass: %v", err)
		} else {
			t.Logf("planted unresolved artifact RED: %v", err)
		}
	})

	t.Run("false observation disposition RED", func(t *testing.T) {
		mutated := index
		mutated.Records = append([]Record(nil), index.Records...)
		mutated.Records[0].Disposition = Observation
		mutated.Records[0].ProvenancePointer = ""
		if _, err := Audit(paths, mutated, readFile, ""); err == nil || !strings.Contains(err.Error(), "does not match the runtime observation schema") {
			t.Fatalf("generated population labeled observation was accepted: %v", err)
		} else {
			t.Logf("planted false observation disposition RED: %v", err)
		}
	})
}

func TestTrackedAuditIsIntentionallyRed(t *testing.T) {
	root := filepath.Join("..", "..")
	out, err := exec.Command("git", "-C", root, "ls-files", "-z", "--", ":(glob)docs/specs/**/*.json").Output()
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, field := range strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00") {
		if field != "" {
			paths = append(paths, field)
		}
	}
	data, err := os.ReadFile(filepath.Join("testdata", "provenance-records.json"))
	if err != nil {
		t.Fatal(err)
	}
	index, err := ParseIndex(data)
	if err != nil {
		t.Fatal(err)
	}
	result, err := Audit(paths, index, func(path string) ([]byte, error) {
		return os.ReadFile(filepath.Join(root, path))
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := result.Complete(); err == nil {
		t.Fatal("tracked provenance audit unexpectedly passed; unresolved inputs were silently lost")
	} else {
		t.Logf("tracked audit intentionally RED until inputs are recovered:\n%v", err)
	}
	t.Logf("tracked population derived: resolved=%d unresolved=%d observations=%d total=%d",
		result.Resolved, result.Unresolved, result.Observations, len(result.Records))
}

func resolvedRecord(path string, data []byte) Record {
	return Record{Path: path, SHA256: hashBytes(data), Disposition: Resolved, ProvenancePointer: "scratch provenance"}
}

func observationRecord(path string, data []byte) Record {
	return Record{Path: path, SHA256: hashBytes(data), Disposition: Observation}
}

func hashBytes(data []byte) string {
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

func mapReader(files map[string][]byte) ReadFile {
	return func(path string) ([]byte, error) {
		data, ok := files[path]
		if !ok {
			return nil, os.ErrNotExist
		}
		return append([]byte(nil), data...), nil
	}
}

func cloneFiles(files map[string][]byte) map[string][]byte {
	out := make(map[string][]byte, len(files))
	for path, data := range files {
		out[path] = append([]byte(nil), data...)
	}
	return out
}

func sortedMapKeys(files map[string][]byte) []string {
	paths := make([]string, 0, len(files))
	for path := range files {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	return paths
}

func runtimeObservationJSON() []byte {
	row := map[string]any{
		"status": "skeleton", "product_version": "27.0", "build": "build",
		"hardware": "machine", "sdk": "/SDK", "swift_runtime": "Swift", "go_version": "go1.27",
		"commands": nil, "artifact": nil,
		"physical": map[string]string{
			"add": "", "reset": "", "add_after_reset": "", "quit": "", "final_teardown": "", "observed_by": "",
		},
	}
	data, _ := json.Marshal(row)
	return data
}
