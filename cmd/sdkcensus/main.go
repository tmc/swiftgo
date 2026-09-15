package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/tmc/swiftgo/swiftgen"
	"github.com/tmc/swiftgo/swiftinterface"
)

type FrameworkSummary struct {
	TotalDecls             int            `json:"total_declarations"`
	Accepted               int            `json:"accepted"`
	DifferentiallyExecuted int            `json:"differentially_executed"`
	Refused                int            `json:"refused"`
	Refusals               map[string]int `json:"refusals,omitempty"`
}

// A Detail is one declaration's verdict, written when -detail is set. It
// carries what the summary counts throw away: the declaration's identity,
// its type spelling and the facts about its parent that decide whether a
// receiver wrapper exists for it.
type Detail struct {
	Framework string `json:"framework"`
	Index     int    `json:"index"`
	Identity  string `json:"identity"`
	Name      string `json:"name"`
	Kind      string `json:"kind"`
	Reason    string `json:"reason,omitempty"`
	Type      string `json:"type,omitempty"`
	// SignatureKnown says that Params and Results were copied from the parsed
	// declaration. It lets offline consumers refuse older detail streams rather
	// than mistaking an omitted signature for an empty one.
	SignatureKnown bool          `json:"signature_known,omitempty"`
	Public         bool          `json:"public,omitempty"`
	Params         []DetailParam `json:"params,omitempty"`
	Results        []string      `json:"results,omitempty"`
	Static         bool          `json:"static,omitempty"`
	Async          bool          `json:"async,omitempty"`
	Throws         bool          `json:"throws,omitempty"`
	Generic        bool          `json:"generic,omitempty"`
	ParentType     string        `json:"parent_type,omitempty"`
	ParentKind     string        `json:"parent_kind,omitempty"`
	ParentFrozen   bool          `json:"parent_frozen,omitempty"`
	ParentGeneric  bool          `json:"parent_generic,omitempty"`
	Scope          string        `json:"scope,omitempty"`
	Accessors      []string      `json:"accessors,omitempty"`
	IsLet          bool          `json:"is_let,omitempty"`
	// ReceiverBound reports that the generator built a receiver wrapper for
	// the declaration's parent type, so a member refused only for its own
	// type would be admitted by a lowering of that type.
	ReceiverBound bool `json:"receiver_bound,omitempty"`
	// DifferentiallyExecuted reports whether an accepted declaration was
	// differentially executed and passing on this host.
	DifferentiallyExecuted bool `json:"differentially_executed,omitempty"`
}

// DetailParam is the part of a parsed parameter needed by an offline selector.
// It deliberately preserves the spelling rather than interpreting it.
type DetailParam struct {
	Type  string `json:"type"`
	InOut bool   `json:"inout,omitempty"`
}

func addDetailFacts(row *Detail, d *swiftinterface.Decl) {
	params := make([]DetailParam, len(d.Params))
	for i, p := range d.Params {
		params[i] = DetailParam{Type: strings.TrimSpace(p.Type), InOut: p.InOut}
	}
	row.SignatureKnown = true
	row.Public = d.IsPublic
	row.Params = params
	row.Results = append([]string(nil), d.Results...)
	row.Static = d.IsStatic
	row.Async = d.IsAsync
	row.Throws = d.IsThrows
	row.Generic = len(d.GenericParams) != 0 || d.GenericParamsUnread || d.GenericContextUnread
}

// A Reachability is the verdict on one refusal reason: whether a declaration
// refused for it could be bound at all under the fleet constraints (no cgo,
// no generated Swift on the binding path, no project-owned dylib, no
// @_cdecl). Basis names the fact the verdict rests on. A reason is marked
// unreachable only when the reason itself states a fact that no generator
// change can alter; every other reason is reachable until proved otherwise,
// so the reachable denominator errs toward counting.
type Reachability struct {
	Reachable bool   `json:"reachable"`
	Basis     string `json:"basis"`
	Count     int    `json:"count"`
}

// unreachableReasons maps a refusal-reason prefix to the basis on which a
// declaration refused for it is not bindable. Longer prefixes are tried
// first, so a specific entry wins over a general one.
var unreachableReasons = map[string]string{
	"emit-into-client":                      "the body is emitted into the client; no ABI symbol exists, and emitting one needs generated Swift (fleet constraint)",
	"unavailable":                           "the interface marks the declaration unavailable on macOS; there is nothing to call on this host",
	"deinitializer":                         "a Swift deinitializer is not an entry point; the runtime calls it on release",
	"deinitializer is not callable from Go": "a Swift deinitializer is not an entry point; the runtime calls it on release",
	"no-symbol":                             "the image exports no symbol for the declaration",
	"not a function; only functions are bound": "a type declaration, not a callable; its members are counted on their own",
	"noreturn result":                          "a Never-typed getter does not return; no call plan can read a result",
}

func reachabilityFor(reason string) (bool, string) {
	best, basis := "", ""
	for prefix, why := range unreachableReasons {
		if strings.HasPrefix(reason, prefix) && len(prefix) > len(best) {
			best, basis = prefix, why
		}
	}
	if best != "" {
		return false, basis
	}
	return true, "not proved unreachable"
}

// defaultTarget is the macOS deployment target the census classifies
// against. It is the generator's own default and not the host's version: a
// declaration introduced after it is refused as unavailable even where the
// host and SDK both have it, which is why -target exists.
const defaultTarget = "26.0"

type Summary struct {
	Commit                 string `json:"commit,omitempty"`
	Dirty                  int    `json:"dirty_paths,omitempty"`
	SDK                    string `json:"sdk"`
	SDKVersion             string `json:"sdk_version,omitempty"`
	Target                 string `json:"target"`
	TotalFrameworks        int    `json:"total_frameworks"`
	TotalDecls             int    `json:"total_declarations"`
	Accepted               int    `json:"accepted"`
	DifferentiallyExecuted int    `json:"differentially_executed"`
	Refused                int    `json:"refused"`
	// Unreachable counts the refused declarations whose reason is marked
	// unreachable; ReachableDenominator is TotalDecls minus that, and
	// ReachablePct is Accepted over it. The naive Accepted/TotalDecls ratio
	// is deliberately not recorded.
	Unreachable          int                         `json:"unreachable"`
	ReachableDenominator int                         `json:"reachable_denominator"`
	ReachablePct         float64                     `json:"reachable_pct"`
	ByFramework          map[string]FrameworkSummary `json:"by_framework"`
	Refusals             map[string]int              `json:"refusals"`
	Reachability         map[string]Reachability     `json:"reachability"`
}

func gitOutput(args ...string) string {
	out, err := exec.Command("git", args...).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// A censusRun is one walk of the SDK. Target is the macOS deployment target
// the generator classifies against; Detail, when non-nil, receives one
// [Detail] per declaration as a JSON Lines stream; Only, when non-empty,
// restricts the walk to the framework of that name, which is what makes a
// test of one framework cheap.
//
// Detail is an [io.Writer] and not a file so that an in-process gate can read
// the stream back without a second walk. The walk costs minutes, and a gate
// that needs per-declaration facts should share the one the other gates run
// rather than pay for its own.
type censusRun struct {
	Target string
	Detail io.Writer
	Only   string
}

func main() {
	outPath := flag.String("o", "", "optional JSON summary output path")
	detailPath := flag.String("detail", "", "optional JSON Lines output path, one Detail per declaration")
	target := flag.String("target", defaultTarget, "macOS deployment target the census classifies against")
	only := flag.String("only", "", "restrict the census to one framework name")
	flag.Parse()

	run := censusRun{Target: *target, Only: *only}
	if *detailPath != "" {
		f, err := os.Create(*detailPath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error creating detail file: %v\n", err)
			os.Exit(1)
		}
		defer f.Close()
		run.Detail = f
	}

	summary, err := run.census()
	if err != nil {
		fmt.Fprintf(os.Stderr, "census: %v\n", err)
		os.Exit(1)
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

	fmt.Printf("%d frameworks | %d declarations | %d accepted (%d differentially executed) | %d refused | %d unreachable\n",
		summary.TotalFrameworks, summary.TotalDecls, summary.Accepted, summary.DifferentiallyExecuted, summary.Refused, summary.Unreachable)
	fmt.Printf("reachable: %d accepted of %d reachable declarations (%.2f%%)\n",
		summary.Accepted, summary.ReachableDenominator, summary.ReachablePct)

	fmt.Println("\nTop Refusals:")
	for i, p := range pairs {
		if i >= 30 {
			break
		}
		fmt.Printf("  %6d  %s\n", p.Count, p.Reason)
	}

	partition := PartitionRefusals(summary.Refusals)
	fmt.Println("\nTractability partition:")
	fmt.Print(partition.Report())
	if len(partition.Unclassified) != 0 {
		fmt.Fprintln(os.Stderr, "census: unclassified refusal reasons")
		os.Exit(1)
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

// census parses every arm64e swiftinterface in the active SDK, runs the
// generator over each, and returns the accepted and refused accounting. A
// framework whose interface does not parse, whose image does not probe or
// whose generation fails is reported on stderr and skipped, as it was when
// this walk was written inline in main.
func (r censusRun) census() (Summary, error) {
	var summary Summary
	sdkOut, err := exec.Command("xcrun", "--show-sdk-path").Output()
	if err != nil {
		return summary, fmt.Errorf("getting sdk path: %w", err)
	}
	sdk := strings.TrimSpace(string(sdkOut))
	sdkVersion, _ := exec.Command("xcrun", "--show-sdk-version").Output()

	findCmd := fmt.Sprintf("find %s/System/Library/Frameworks -name arm64e-apple-macos.swiftinterface", sdk)
	findOut, err := exec.Command("sh", "-c", findCmd).Output()
	if err != nil {
		return summary, fmt.Errorf("finding swiftinterfaces: %w", err)
	}

	lines := strings.Split(strings.TrimSpace(string(findOut)), "\n")
	sort.Strings(lines)

	summary = Summary{
		Commit:       gitOutput("rev-parse", "HEAD"),
		Target:       r.Target,
		SDK:          sdk,
		SDKVersion:   strings.TrimSpace(string(sdkVersion)),
		ByFramework:  make(map[string]FrameworkSummary),
		Refusals:     make(map[string]int),
		Reachability: make(map[string]Reachability),
	}
	if dirty := gitOutput("status", "--porcelain"); dirty != "" {
		summary.Dirty = len(strings.Split(dirty, "\n"))
	}

	for _, iface := range lines {
		if iface == "" {
			continue
		}
		mod := frameworkName(iface)
		if !includeFramework(mod, r.Only) {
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
			MinimumMacOS: r.Target,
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
		// executedIdentities are the accepted identities the committed
		// conformance.json for this framework records as differentially
		// executed against the Swift oracle. A framework with no committed
		// bindings has none, and every accepted declaration there counts as
		// unexecuted.
		executedIdentities := make(map[string]bool)
		for _, candidateDir := range []string{
			filepath.Join("internal", strings.ToLower(mod)),
			filepath.Join("..", "internal", strings.ToLower(mod)),
		} {
			confPath := filepath.Join(candidateDir, "conformance.json")
			if data, err := os.ReadFile(confPath); err == nil {
				var conf struct {
					Accepted []struct {
						Identity string `json:"identity"`
					} `json:"accepted"`
				}
				if json.Unmarshal(data, &conf) == nil {
					for _, acc := range conf.Accepted {
						executedIdentities[acc.Identity] = true
					}
				}
				break
			}
		}

		fwExecuted := 0
		for _, acc := range res.Accepted {
			if executedIdentities[acc.Identity] {
				fwExecuted++
			}
		}
		summary.DifferentiallyExecuted += fwExecuted

		if r.Detail != nil {
			bound := make(map[string]bool, len(res.Receivers))
			for _, rb := range res.Receivers {
				bound[rb.TypeName] = true
			}
			enc := json.NewEncoder(r.Detail)
			write := func(index int, identity, reason string, executed bool) error {
				d := &parsed.Decls[index]
				row := Detail{Framework: mod, Index: index, Identity: identity, Name: d.Name, Kind: string(d.Kind), Reason: reason,
					ParentType: d.ParentType, ParentKind: string(d.ParentKind), ParentFrozen: d.ParentFrozen, ParentGeneric: d.ParentGeneric,
					Scope: string(d.Scope), Accessors: d.Accessors, IsLet: d.IsLet, ReceiverBound: bound[d.ParentType],
					DifferentiallyExecuted: executed}
				addDetailFacts(&row, d)
				if d.Kind == swiftinterface.KindVar && len(d.Results) == 1 {
					row.Type = strings.TrimSpace(d.Results[0])
				}
				return enc.Encode(row)
			}
			for _, acc := range res.Accepted {
				if err := write(acc.Index, acc.Identity, "", executedIdentities[acc.Identity]); err != nil {
					return summary, fmt.Errorf("writing detail: %w", err)
				}
			}
			for _, ref := range res.Refused {
				if err := write(ref.Index, ref.Identity, ref.Reason, false); err != nil {
					return summary, fmt.Errorf("writing detail: %w", err)
				}
			}
		}

		summary.ByFramework[mod] = FrameworkSummary{
			TotalDecls:             nAcc + nRef,
			Accepted:               nAcc,
			DifferentiallyExecuted: fwExecuted,
			Refused:                nRef,
			Refusals:               fwRefusals,
		}
	}

	for reason, count := range summary.Refusals {
		reachable, basis := reachabilityFor(reason)
		summary.Reachability[reason] = Reachability{Reachable: reachable, Basis: basis, Count: count}
		if !reachable {
			summary.Unreachable += count
		}
	}
	summary.ReachableDenominator = summary.TotalDecls - summary.Unreachable
	if summary.ReachableDenominator > 0 {
		summary.ReachablePct = float64(summary.Accepted) * 100 / float64(summary.ReachableDenominator)
	}
	return summary, nil
}

func frameworkName(path string) string {
	for _, part := range strings.Split(path, "/") {
		if strings.HasSuffix(part, ".framework") {
			return strings.TrimSuffix(part, ".framework")
		}
	}
	return ""
}

func includeFramework(name, only string) bool {
	return name != "" && (only == "" || name == only)
}
