package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/tmc/swiftgo/swiftgen"
	"github.com/tmc/swiftgo/swiftinterface"
)

type FrameworkSummary struct {
	TotalDecls int            `json:"total_declarations"`
	Accepted   int            `json:"accepted"`
	Refused    int            `json:"refused"`
	Refusals   map[string]int `json:"refusals,omitempty"`
}

// A Detail is one declaration's verdict, written when -detail is set. It
// carries what the summary counts throw away: the declaration's identity,
// its type spelling and the facts about its parent that decide whether a
// receiver wrapper exists for it.
type Detail struct {
	Framework     string   `json:"framework"`
	Index         int      `json:"index"`
	Identity      string   `json:"identity"`
	Name          string   `json:"name"`
	Kind          string   `json:"kind"`
	Reason        string   `json:"reason,omitempty"`
	Type          string   `json:"type,omitempty"`
	ParentType    string   `json:"parent_type,omitempty"`
	ParentKind    string   `json:"parent_kind,omitempty"`
	ParentFrozen  bool     `json:"parent_frozen,omitempty"`
	ParentGeneric bool     `json:"parent_generic,omitempty"`
	Scope         string   `json:"scope,omitempty"`
	Accessors     []string `json:"accessors,omitempty"`
	IsLet         bool     `json:"is_let,omitempty"`
	// ReceiverBound reports that the generator built a receiver wrapper for
	// the declaration's parent type, so a member refused only for its own
	// type would be admitted by a lowering of that type.
	ReceiverBound bool `json:"receiver_bound,omitempty"`
}

type Summary struct {
	TotalFrameworks int                         `json:"total_frameworks"`
	TotalDecls      int                         `json:"total_declarations"`
	Accepted        int                         `json:"accepted"`
	Refused         int                         `json:"refused"`
	ByFramework     map[string]FrameworkSummary `json:"by_framework"`
	Refusals        map[string]int              `json:"refusals"`
}

func main() {
	outPath := flag.String("o", "", "optional JSON summary output path")
	detailPath := flag.String("detail", "", "optional JSON Lines output path, one Detail per declaration")
	flag.Parse()

	var detail *os.File
	if *detailPath != "" {
		f, err := os.Create(*detailPath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error creating detail file: %v\n", err)
			os.Exit(1)
		}
		defer f.Close()
		detail = f
	}

	sdkOut, err := exec.Command("xcrun", "--show-sdk-path").Output()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error getting sdk path: %v\n", err)
		os.Exit(1)
	}
	sdk := strings.TrimSpace(string(sdkOut))

	findCmd := fmt.Sprintf("find %s/System/Library/Frameworks -name arm64e-apple-macos.swiftinterface", sdk)
	findOut, err := exec.Command("sh", "-c", findCmd).Output()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error finding swiftinterfaces: %v\n", err)
		os.Exit(1)
	}

	lines := strings.Split(strings.TrimSpace(string(findOut)), "\n")
	sort.Strings(lines)

	summary := Summary{
		ByFramework: make(map[string]FrameworkSummary),
		Refusals:    make(map[string]int),
	}

	for _, iface := range lines {
		if iface == "" {
			continue
		}
		parts := strings.Split(iface, "/")
		var mod string
		for _, p := range parts {
			if strings.HasSuffix(p, ".framework") {
				mod = strings.TrimSuffix(p, ".framework")
				break
			}
		}
		if mod == "" {
			continue
		}

		parsed, err := swiftinterface.ParseModuleFile(iface, mod)
		if err != nil {
			fmt.Fprintf(os.Stderr, "parse error on %s: %v\n", mod, err)
			continue
		}
		for i := range parsed.Decls {
			parsed.Decls[i].Module = mod
			swiftinterface.Classify(&parsed.Decls[i], 0)
		}

		dylib := "/System/Library/Frameworks/" + mod + ".framework/" + mod
		probe, err := swiftgen.ProbeImage(dylib)
		if err != nil {
			fmt.Fprintf(os.Stderr, "probe error on %s: %v\n", mod, err)
			continue
		}

		req, err := swiftgen.RequirementsFor(mod, "arm64e")
		if err != nil {
			req = swiftgen.Requirements(mod)
		}

		g := swiftgen.Generator{
			Module:       mod,
			Library:      dylib,
			Interface:    iface,
			Header:       parsed.Header,
			MinimumMacOS: "26.0",
			Decls:        parsed.Decls,
			Protocols:    parsed.Protocols,
			Typealiases:  parsed.Typealiases,
			Probe:        probe,
			Require:      &req,
		}

		res, err := g.Generate()
		if err != nil {
			fmt.Fprintf(os.Stderr, "generate error on %s: %v\n", mod, err)
			continue
		}

		summary.TotalFrameworks++
		nAcc := len(res.Accepted)
		nRef := len(res.Refused)
		summary.TotalDecls += nAcc + nRef
		summary.Accepted += nAcc
		summary.Refused += nRef

		fwRefusals := make(map[string]int)
		for _, ref := range res.Refused {
			summary.Refusals[ref.Reason]++
			fwRefusals[ref.Reason]++
		}
		if detail != nil {
			bound := make(map[string]bool, len(res.Receivers))
			for _, r := range res.Receivers {
				bound[r.TypeName] = true
			}
			enc := json.NewEncoder(detail)
			write := func(index int, identity, reason string) {
				d := &parsed.Decls[index]
				row := Detail{Framework: mod, Index: index, Identity: identity, Name: d.Name, Kind: string(d.Kind), Reason: reason,
					ParentType: d.ParentType, ParentKind: string(d.ParentKind), ParentFrozen: d.ParentFrozen, ParentGeneric: d.ParentGeneric,
					Scope: string(d.Scope), Accessors: d.Accessors, IsLet: d.IsLet, ReceiverBound: bound[d.ParentType]}
				if d.Kind == swiftinterface.KindVar && len(d.Results) == 1 {
					row.Type = strings.TrimSpace(d.Results[0])
				}
				if err := enc.Encode(row); err != nil {
					fmt.Fprintf(os.Stderr, "error writing detail: %v\n", err)
					os.Exit(1)
				}
			}
			for _, acc := range res.Accepted {
				write(acc.Index, acc.Identity, "")
			}
			for _, ref := range res.Refused {
				write(ref.Index, ref.Identity, ref.Reason)
			}
		}

		summary.ByFramework[mod] = FrameworkSummary{
			TotalDecls: nAcc + nRef,
			Accepted:   nAcc,
			Refused:    nRef,
			Refusals:   fwRefusals,
		}
	}

	type Pair struct {
		Reason string
		Count  int
	}
	var pairs []Pair
	for r, c := range summary.Refusals {
		pairs = append(pairs, Pair{r, c})
	}
	sort.Slice(pairs, func(i, j int) bool {
		return pairs[i].Count > pairs[j].Count
	})

	fmt.Printf("%d frameworks | %d declarations | %d accepted (%.2f%%) | %d refused\n",
		summary.TotalFrameworks, summary.TotalDecls, summary.Accepted,
		float64(summary.Accepted)*100/float64(summary.TotalDecls), summary.Refused)

	fmt.Println("\nTop Refusals:")
	for i, p := range pairs {
		if i >= 30 {
			break
		}
		fmt.Printf("  %6d  %s\n", p.Count, p.Reason)
	}

	if *outPath != "" {
		data, err := json.MarshalIndent(summary, "", "  ")
		if err == nil {
			if err := os.MkdirAll(filepath.Dir(*outPath), 0755); err == nil {
				_ = os.WriteFile(*outPath, append(data, 10), 0644)
			}
		}
	}
}
