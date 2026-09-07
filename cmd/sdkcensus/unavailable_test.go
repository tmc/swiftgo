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

func TestUnavailableIsNotProofOfImpossibility(t *testing.T) {
	for _, reason := range []string{
		"unavailable: unavailable on macOS",
		"unavailable: unavailable on every platform",
	} {
		m, ok := Classify(reason)
		if !ok || m.Name != "not-on-this-platform" || m.Class != Addressable {
			t.Errorf("Classify(%q) = %+v, %t; want addressable not-on-this-platform", reason, m, ok)
		}
		if reachable, _ := reachabilityFor(reason); reachable {
			t.Errorf("reachabilityFor(%q) changed", reason)
		}
	}
}

// TestUnavailableRetainedCorpus checks the corrected population in the retained
// modified-accd4ef census. It excludes foreign-extension rows without classifying
// them and makes no claim about other mechanisms or SDK callability.
func TestUnavailableRetainedCorpus(t *testing.T) {
	path := os.Getenv("SWIFTGO_UNAVAILABLE_CORPUS")
	if path == "" {
		t.Skip("set SWIFTGO_UNAVAILABLE_CORPUS to the retained accd4ef detail JSONL")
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
	rows, refused, foreign := 0, 0, 0
	s := bufio.NewScanner(bytes.NewReader(data))
	for s.Scan() {
		var row struct {
			Reason string `json:"reason"`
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
		if strings.Contains(row.Reason, "unavailable: unavailable on ") {
			touched[row.Reason]++
		}
	}
	if err := s.Err(); err != nil {
		t.Fatal(err)
	}
	if rows != 50694 || refused != 47824 || len(reasons) != 3626 || foreign != 1696 {
		t.Fatalf("population: rows=%d refused=%d reasons=%d foreign=%d", rows, refused, len(reasons), foreign)
	}
	if len(touched) != 2 || touched["unavailable: unavailable on macOS"] != 1495 || touched["unavailable: unavailable on every platform"] != 4 {
		t.Fatalf("unavailable population = %v; want two reasons with 1495 and 4 rows", touched)
	}
	p := PartitionRefusals(touched)
	if p.Total != 1499 || p.ByClass[Addressable] != 1499 || p.ByMechanism["not-on-this-platform"] != 1499 || p.UnclassifiedRow != 0 {
		t.Fatalf("retained unavailable partition = %+v; want 1499 addressable rows", p)
	}
	if !strings.Contains(p.Report(), "UNMEASURED: SDK symbols and safe Go binding for 1499 unavailable rows; ADDRESSABLE is an evidence default") {
		t.Errorf("report omits unavailable callability limit:\n%s", p.Report())
	}
	t.Logf("retained corpus: %d rows, %d refused, %d reasons; %d opaque foreign exclusions; 1499 touched across 2 reasons", rows, refused, len(reasons), foreign)
}
