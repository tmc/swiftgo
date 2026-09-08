// Construct selects a small, offline construction-and-observation experiment
// from sdkcensus detail rows.
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
)

type detail struct {
	Identity       string   `json:"identity"`
	Name           string   `json:"name"`
	Kind           string   `json:"kind"`
	Reason         string   `json:"reason,omitempty"`
	SignatureKnown bool     `json:"signature_known,omitempty"`
	Public         bool     `json:"public,omitempty"`
	Params         []param  `json:"params,omitempty"`
	Results        []string `json:"results,omitempty"`
	Static         bool     `json:"static,omitempty"`
	Async          bool     `json:"async,omitempty"`
	Throws         bool     `json:"throws,omitempty"`
	Generic        bool     `json:"generic,omitempty"`
	ParentType     string   `json:"parent_type,omitempty"`
	ParentFrozen   bool     `json:"parent_frozen,omitempty"`
	ParentGeneric  bool     `json:"parent_generic,omitempty"`
	Accessors      []string `json:"accessors,omitempty"`
}

type param struct {
	Type  string `json:"type"`
	InOut bool   `json:"inout,omitempty"`
}

type result struct {
	Disposition string `json:"disposition"`
	Type        string `json:"type"`
	Construct   string `json:"construct,omitempty"`
	Observe     string `json:"observe,omitempty"`
	Missing     string `json:"missing,omitempty"`
	Reason      string `json:"reason,omitempty"`
}

func main() {
	in := flag.String("i", "", "read sdkcensus detail JSONL from this file (required)")
	seeds := flag.String("seed", "", "comma-separated exact seed type names (required)")
	flag.Parse()
	if *in == "" || *seeds == "" {
		fmt.Fprintln(os.Stderr, "construct: both -i and -seed are required")
		os.Exit(2)
	}
	file, err := os.Open(*in)
	if err != nil {
		fmt.Fprintln(os.Stderr, "construct: opening input:", err)
		os.Exit(1)
	}
	defer file.Close()
	rows, err := read(file)
	if err != nil {
		fmt.Fprintln(os.Stderr, "construct: reading input:", err)
		os.Exit(1)
	}
	out := selectPath(rows, seedSet(*seeds))
	if err := json.NewEncoder(os.Stdout).Encode(out); err != nil {
		fmt.Fprintln(os.Stderr, "construct: writing result:", err)
		os.Exit(1)
	}
}

func read(r io.Reader) ([]detail, error) {
	s := bufio.NewScanner(r)
	var rows []detail
	for n := 1; s.Scan(); n++ {
		var d detail
		if err := json.Unmarshal(s.Bytes(), &d); err != nil {
			return nil, fmt.Errorf("line %d: %w", n, err)
		}
		rows = append(rows, d)
	}
	if err := s.Err(); err != nil {
		return nil, err
	}
	return rows, nil
}

func seedSet(s string) map[string]bool {
	out := make(map[string]bool)
	for _, name := range strings.Split(s, ",") {
		if name = strings.TrimSpace(name); name != "" {
			out[name] = true
		}
	}
	return out
}

func selectPath(rows []detail, seeds map[string]bool) result {
	constructors := make(map[string][]detail)
	for _, d := range rows {
		if typ, ok := construction(d, seeds); ok {
			constructors[typ] = append(constructors[typ], d)
		}
	}
	if len(constructors) == 0 {
		return result{Disposition: "BLOCKED", Missing: "construction edge", Reason: "no public seedable constructor or static factory"}
	}

	var candidates []result
	for typ, cs := range constructors {
		for _, c := range cs {
			for _, d := range rows {
				if observation(d, typ, seeds) {
					candidates = append(candidates, result{Disposition: "CANDIDATE", Type: typ, Construct: c.Identity, Observe: d.Identity})
				}
			}
		}
	}
	if len(candidates) == 0 {
		return blockedObservation(rows, constructors)
	}
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].Type != candidates[j].Type {
			return candidates[i].Type < candidates[j].Type
		}
		if candidates[i].Construct != candidates[j].Construct {
			return candidates[i].Construct < candidates[j].Construct
		}
		return candidates[i].Observe < candidates[j].Observe
	})
	return candidates[0]
}

func construction(d detail, seeds map[string]bool) (string, bool) {
	if !common(d) || d.ParentGeneric {
		return "", false
	}
	var typ string
	switch d.Kind {
	case "init":
		typ = d.ParentType
	case "func":
		if !d.Static || len(d.Results) != 1 {
			return "", false
		}
		typ = d.Results[0]
	default:
		return "", false
	}
	if typ == "" || unsafeType(typ) {
		return "", false
	}
	if !seedableParams(d.Params, seeds) {
		return "", false
	}
	return typ, true
}

func observation(d detail, receiver string, seeds map[string]bool) bool {
	if !common(d) || d.ParentGeneric || d.Static || d.ParentType != receiver || len(d.Results) != 1 {
		return false
	}
	if unsafeType(d.Results[0]) || !seeds[d.Results[0]] {
		return false
	}
	switch d.Kind {
	case "func":
		return seedableParams(d.Params, seeds)
	case "var":
		if !hasGet(d.Accessors) {
			return false
		}
		// A frozen stored field is deliberately not an observation edge. The
		// apparent getter is an implementation detail of the client, not a call.
		return !(d.ParentFrozen && len(d.Accessors) == 0)
	default:
		return false
	}
}

func seedableParams(params []param, seeds map[string]bool) bool {
	for _, p := range params {
		if p.InOut || unsafeType(p.Type) || !seeds[p.Type] {
			return false
		}
	}
	return true
}

func common(d detail) bool {
	return d.Reason == "" && d.SignatureKnown && d.Public && !d.Generic && !d.Async && !d.Throws
}

func unsafeType(s string) bool {
	s = strings.TrimSpace(s)
	return s == "" || strings.Contains(s, "->") || strings.Contains(s, "inout ") || strings.Contains(s, "<") || strings.Contains(s, ">")
}

func hasGet(accessors []string) bool {
	for _, a := range accessors {
		if a == "get" {
			return true
		}
	}
	return false
}

func blockedObservation(rows []detail, constructors map[string][]detail) result {
	types := make([]string, 0, len(constructors))
	for typ := range constructors {
		types = append(types, typ)
	}
	sort.Strings(types)
	for _, typ := range types {
		for _, d := range rows {
			if d.ParentType == typ && d.Kind == "var" && d.ParentFrozen && len(d.Accessors) == 0 && d.Reason != "" {
				return result{Disposition: "BLOCKED", Type: typ, Missing: "observation edge", Reason: "frozen receiver direct-field observation"}
			}
		}
	}
	return result{Disposition: "BLOCKED", Type: types[0], Missing: "observation edge", Reason: "no public observer returning an explicit seed type"}
}
