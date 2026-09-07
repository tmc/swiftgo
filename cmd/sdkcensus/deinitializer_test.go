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

func TestDeinitializerIsNotProofOfImpossibility(t *testing.T) {
	reasons := []string{
		"deinitializer is not callable from Go",
		"deinitializer: deinitializer; the runtime calls it when the last reference drops",
	}
	for _, reason := range reasons {
		m, ok := Classify(reason)
		if !ok || m.Name != "deinitializer" || m.Class != Addressable {
			t.Errorf("Classify(%q) = %+v, %t; want addressable deinitializer", reason, m, ok)
		}
		if reachable, _ := reachabilityFor(reason); reachable {
			t.Errorf("reachabilityFor(%q) changed; the partition correction must not change the census verdict", reason)
		}
	}
	for _, reason := range []string{
		"deinitializer is callable from Go",
		"deinitializer: deinitializer; the runtime calls it under a future convention",
		"deinitializer has a future refusal nobody has read",
		"parameter 0 type deinitializer: a future refusal nobody has read",
	} {
		if m, ok := Classify(reason); ok {
			t.Errorf("Classify(%q) = %+v; want unclassified", reason, m)
		}
	}
	p := PartitionRefusals(map[string]int{reasons[0]: 404, reasons[1]: 41})
	if p.Total != 445 || p.ByClass[Addressable] != 445 || p.ByMechanism["deinitializer"] != 445 || p.UnclassifiedRow != 0 {
		t.Errorf("deinitializer partition = %+v; want 445 addressable rows", p)
	}
	if !strings.Contains(p.Report(), "UNMEASURED: ownership-aware Go binding for 445 deinitializer rows; ADDRESSABLE is an evidence default") {
		t.Errorf("report omits the deinitializer callability limit:\n%s", p.Report())
	}
	t.Log("deinitializer controls: 2 known reasons, 4 novel refusals, 445 weighted rows, 2 unchanged reachability verdicts")
}

// TestDeinitializerRetainedCorpus checks only the repaired population. The
// opt-in input is a retained modified-accd4ef measurement, not a current SDK
// census. Foreign-extension rows are counted as opaque exclusions and never
// submitted to Classify. Other mechanisms are not adjudicated by this test.
func TestDeinitializerRetainedCorpus(t *testing.T) {
	path := os.Getenv("SWIFTGO_DEINITIALIZER_CORPUS")
	if path == "" {
		t.Skip("set SWIFTGO_DEINITIALIZER_CORPUS to the retained accd4ef detail JSONL")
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
	rows, refused, foreign, deinitializers := 0, 0, 0, 0
	s := bufio.NewScanner(bytes.NewReader(data))
	for s.Scan() {
		var row struct {
			Kind   string `json:"kind"`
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
		if row.Kind == "deinit" {
			deinitializers++
		}
		switch row.Reason {
		case "deinitializer is not callable from Go",
			"deinitializer: deinitializer; the runtime calls it when the last reference drops":
			if row.Kind != "deinit" {
				t.Fatalf("deinitializer refusal on kind %q", row.Kind)
			}
			touched[row.Reason]++
		}
	}
	if err := s.Err(); err != nil {
		t.Fatal(err)
	}
	if rows != 50694 || refused != 47824 || len(reasons) != 3626 || foreign != 1696 || deinitializers != 452 {
		t.Fatalf("population: rows=%d refused=%d reasons=%d foreign=%d deinitializers=%d", rows, refused, len(reasons), foreign, deinitializers)
	}
	if len(touched) != 2 || touched["deinitializer is not callable from Go"] != 404 || touched["deinitializer: deinitializer; the runtime calls it when the last reference drops"] != 41 {
		t.Fatalf("deinitializer population = %v; want two reasons with 404 and 41 rows", touched)
	}
	p := PartitionRefusals(touched)
	if p.Total != 445 || p.ByClass[Addressable] != 445 || p.ByMechanism["deinitializer"] != 445 || p.UnclassifiedRow != 0 {
		t.Fatalf("retained deinitializer partition = %+v; want 445 addressable rows", p)
	}
	t.Logf("retained corpus: %d rows, %d refusals, %d reasons; %d opaque foreign exclusions; %d deinit rows, 445 touched across 2 reasons, 7 earlier availability refusals excluded", rows, refused, len(reasons), foreign, deinitializers)
}
