package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestEmitIntoClientIsAnUnresolvedPopulation(t *testing.T) {
	const reason = "emit-into-client: body is emitted into the client; no ABI symbol exists to call"
	m, ok := Classify(reason)
	if !ok || m.Name != "emit-into-client" || m.Class != Addressable {
		t.Errorf("Classify(%q) = %+v, %t; want addressable emit-into-client", reason, m, ok)
	}
	if reachable, _ := reachabilityFor(reason); reachable {
		t.Errorf("reachabilityFor(%q) changed", reason)
	}
}

// TestEmitIntoClientRetainedCorpus checks only the unresolved combined bucket
// in the retained modified-accd4ef corpus. Missing attributes prevent an AEIC
// versus back-deployed split; they do not prove that either population is zero.
func TestEmitIntoClientRetainedCorpus(t *testing.T) {
	path := os.Getenv("SWIFTGO_EMIT_INTO_CLIENT_CORPUS")
	if path == "" {
		t.Skip("set SWIFTGO_EMIT_INTO_CLIENT_CORPUS to retained accd4ef detail JSONL")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	const wantHash = "70e6cc4112e4553afe81735b22b9674b49f6d0fa0a903b0eb57e78242dcbc15c"
	if got := fmt.Sprintf("%x", sha256.Sum256(data)); got != wantHash {
		t.Fatalf("corpus SHA-256 = %s, want %s", got, wantHash)
	}
	reasons := make(map[string]int)
	touched := make(map[string]int)
	rows, refused, foreign, attributes := 0, 0, 0, 0
	s := bufio.NewScanner(bytes.NewReader(data))
	for s.Scan() {
		var row struct {
			Reason     string          `json:"reason"`
			Attributes json.RawMessage `json:"attributes"`
		}
		if err := json.Unmarshal(s.Bytes(), &row); err != nil {
			t.Fatal(err)
		}
		rows++
		if row.Reason == "" {
			continue
		}
		refused++
		reasons[row.Reason]++
		if strings.Contains(row.Reason, "extension target is foreign module") {
			foreign++
			continue
		}
		if strings.Contains(row.Reason, "emit-into-client:") {
			touched[row.Reason]++
			if len(row.Attributes) != 0 {
				attributes++
			}
		}
	}
	if err := s.Err(); err != nil {
		t.Fatal(err)
	}
	if rows != 50694 || refused != 47824 || len(reasons) != 3626 || foreign != 1696 {
		t.Fatalf("population: rows=%d refused=%d reasons=%d foreign=%d", rows, refused, len(reasons), foreign)
	}
	if len(touched) != 1 || touched["emit-into-client: body is emitted into the client; no ABI symbol exists to call"] != 1925 {
		t.Fatalf("emit-into-client population = %v; want one reason with 1925 rows", touched)
	}
	if attributes != 0 {
		t.Fatalf("attributes present in %d of 1925 touched rows; retained schema changed", attributes)
	}
	p := PartitionRefusals(touched)
	if p.Total != 1925 || p.ByClass[Addressable] != 1925 || p.ByMechanism["emit-into-client"] != 1925 || p.UnclassifiedRow != 0 {
		t.Fatalf("retained emit-into-client partition = %+v; want 1925 addressable rows", p)
	}
	if !strings.Contains(p.Report(), "UNMEASURED: attribute split, SDK symbols, targets and safe Go binding for 1925 combined emit-into-client rows; ADDRESSABLE is an evidence default") {
		t.Errorf("report omits unresolved population limit:\n%s", p.Report())
	}
	t.Logf("retained corpus: %d rows, %d refused, %d reasons; %d opaque foreign exclusions; 1925 touched, one reason, attributes present in %d/1925; subtype split UNMEASURED", rows, refused, len(reasons), foreign, attributes)
}
