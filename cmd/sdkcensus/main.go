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
	flag.Parse()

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
