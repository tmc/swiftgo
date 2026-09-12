// Swiftgo generates and verifies Go bindings for a Swift module.
//
// Usage:
//
//	swiftgo inspect <interface> <Module>
//	swiftgo gen -macos <version> [-arch arm64|arm64e] [-async list] [-nonfinal-throws list] [-voidfuncs list] [-imports list] [-select path] [-substitutions path] [-swiftflags list] [-swiftenv list] [-swiftimports list] <interface> <Module> <library> -o <dir>
//	swiftgo census -config path -o report.json
//	swiftgo ledger write -conformance path -o ledger.json
//	swiftgo ledger check -conformance path -ledger ledger.json
//	swiftgo verify <dir>
//
// The interface is a .swiftinterface file, the library the dylib or framework
// binary the generated package loads. Swiftflags and swiftenv are
// comma-separated lists the generated differential test needs in order to
// compile and run a Swift program importing the module; a module outside the
// SDK needs at least -I, -L and -l. Substitutions is a JSON list of
// {"name", "types"} objects naming the generic declarations to bind and the
// concrete types to bind their type parameters to; without it no generic
// declaration is bound, because an interface has no call site to read a
// substitution from. Macos is the oldest macOS the generated
// package targets: a declaration introduced after it, or unavailable on it, is
// refused rather than bound. Gen resolves every candidate symbol
// against that library and emits nothing for a declaration whose symbol is
// absent. Verify runs the generated differential test, which compares each
// binding against the same declaration compiled by Swift.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/tmc/swiftgo/swiftgen"
	"github.com/tmc/swiftgo/swiftinterface"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "swiftgo: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: swiftgo <inspect|gen|census|ledger|verify|runtime-matrix> ...")
	}
	switch args[0] {
	case "inspect":
		return inspect(args[1:])
	case "gen":
		return gen(args[1:])
	case "census":
		return census(args[1:])
	case "ledger":
		return ledgerCmd(args[1:])
	case "verify":
		return verify(args[1:])
	case "runtime-matrix":
		return runtimeMatrix(args[1:])
	default:
		return fmt.Errorf("unknown command %s", args[0])
	}
}

// classify reads an interface file and assigns every declaration a verdict.
// It returns the file's own header alongside them, because what the file says
// about itself decides whether any of those verdicts may be generated against.
// imported names the interfaces of the modules this one extends but does not
// declare, as "Module=path". A member of an extension of a foreign type is
// refused without them: the symbol carries the extended type's nominal kind,
// and only that type's own module states it.
// parseImports splits the -imports entries into the form the manifest records.
// It parses the same spelling classify does and refuses the same way, so a
// generation cannot record an import list that differs from the one it read.
func parseImports(imported []string) ([]swiftgen.Import, error) {
	var out []swiftgen.Import
	for _, entry := range imported {
		name, ifacePath, ok := strings.Cut(entry, "=")
		if !ok {
			return nil, fmt.Errorf("imports: %q is not Module=path", entry)
		}
		out = append(out, swiftgen.Import{Module: name, Path: ifacePath})
	}
	return out, nil
}

func classify(path, module string, imported []string) (*swiftinterface.File, error) {
	f, err := swiftinterface.ParseModuleFile(path, module)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	if len(imported) > 0 {
		nominals := make(map[string]swiftinterface.ImportedNominal)
		for _, entry := range imported {
			name, ifacePath, ok := strings.Cut(entry, "=")
			if !ok {
				return nil, fmt.Errorf("imports: %q is not Module=path", entry)
			}
			other, err := swiftinterface.ParseModuleFile(ifacePath, name)
			if err != nil {
				return nil, fmt.Errorf("parse %s: %w", ifacePath, err)
			}
			for k, v := range swiftinterface.NominalsWithProtocols(other.Decls, other.Protocols, name) {
				nominals[k] = v
			}
		}
		swiftinterface.ResolveImportedExtensions(f.Decls, module, nominals)
	}
	for i := range f.Decls {
		f.Decls[i].Module = module
		swiftinterface.Classify(&f.Decls[i], 0)
	}
	return f, nil
}

func inspect(args []string) error {
	if len(args) != 2 {
		return fmt.Errorf("usage: swiftgo inspect <interface> <Module>")
	}
	f, err := classify(args[0], args[1], nil)
	if err != nil {
		return err
	}
	// Which printer wrote the file decides how every line below was read,
	// so it is stated alongside them rather than left implicit.
	fmt.Printf("// %s\n", f.Grammar)
	for _, d := range f.Decls {
		name := d.Name
		if name == "" {
			name = "(unnamed)"
		}
		fmt.Printf("%-10s %-40s %-20s %s\n", d.Kind, name, d.Verdict, d.Reason)
	}
	return nil
}

func gen(args []string) error {
	fs := flag.NewFlagSet("gen", flag.ContinueOnError)
	swiftFlags := fs.String("swiftflags", "", "comma-separated swiftc flags for the differential test")
	swiftEnv := fs.String("swiftenv", "", "comma-separated environment entries for the differential test")
	selectionPath := fs.String("select", "", "JSON receiver selection manifest")
	substitutionPath := fs.String("substitutions", "", "JSON list of generic substitutions to bind")
	verifySamplesPath := fs.String("verify-samples", "", "JSON declaration-specific differential samples with provenance")
	asyncFuncs := fs.String("async", "", "comma-separated async declarations qualified for generation")
	nonFinalThrows := fs.String("nonfinal-throws", "", "comma-separated qualified non-final throwing method identities")
	voidFuncs := fs.String("voidfuncs", "", "comma-separated non-throwing top-level Void functions with explicit lifecycle witnesses")
	iterators := fs.String("iterators", "", "comma-separated concrete IteratorProtocol types qualified for witness generation")
	var failableInits identityList
	fs.Var(&failableInits, "failableinits", "qualified failable initializer identity; repeat the flag to name more than one")
	minimumMacOS := fs.String("macos", "", "minimum macOS version the generated package targets, as in 26.0")
	arch := fs.String("arch", "arm64", "architecture the interface must name: arm64, or arm64e for a module that ships no arm64 slice")
	importList := fs.String("imports", "", "comma-separated Module=path interfaces read for their public nominal kinds, for extensions of foreign types")
	swiftImports := fs.String("swiftimports", "", "comma-separated modules the differential test imports, when the module name is not importable")
	if err := fs.Parse(args); err != nil {
		return err
	}
	rest := fs.Args()
	if len(rest) != 5 || rest[3] != "-o" {
		return fmt.Errorf("usage: swiftgo gen -macos <version> [-arch arm64|arm64e] [-async list] [-nonfinal-throws list] [-voidfuncs list] [-iterators list] [-failableinits identity] [-imports list] [-select path] [-substitutions path] [-verify-samples path] [-swiftflags list] [-swiftenv list] [-swiftimports list] <interface> <Module> <library> -o <dir>")
	}
	iface, module, library, outdir := rest[0], rest[1], rest[2], rest[4]
	if *minimumMacOS == "" {
		return fmt.Errorf("gen: -macos is required; a declaration's availability cannot be decided without a target")
	}

	// arm64e is admitted only when it is asked for. swiftgo generates arm64
	// code, and the Swift calling convention it implements is measured on
	// arm64; what an arm64e interface adds is pointer authentication, which
	// this project has not measured and cannot claim. A module shipping no
	// arm64 slice at all -- CoreAI is one -- is unreachable without this
	// flag, and giving it is the caller stating the call has been measured
	// on that path rather than the generator assuming it.
	require, err := swiftgen.RequirementsFor(module, *arch)
	if err != nil {
		return err
	}
	imports, err := parseImports(splitList(*importList))
	if err != nil {
		return err
	}
	f, err := classify(iface, module, splitList(*importList))
	if err != nil {
		return err
	}
	// Refuse an interface swiftgo cannot generate against before opening the
	// image: a header that names the wrong target says so on its own, and
	// probing symbols first would report the second problem instead.
	if err := f.Header.Validate(require); err != nil {
		return fmt.Errorf("%s: %w", iface, err)
	}
	probe, err := swiftgen.ProbeImage(library)
	if err != nil {
		return err
	}
	g := swiftgen.Generator{
		Module:                  module,
		Library:                 library,
		Interface:               iface,
		MinimumMacOS:            *minimumMacOS,
		Header:                  f.Header,
		Decls:                   f.Decls,
		Protocols:               f.Protocols,
		Probe:                   probe,
		SwiftFlags:              splitList(*swiftFlags),
		SwiftEnv:                splitList(*swiftEnv),
		SwiftImports:            splitList(*swiftImports),
		AsyncFuncs:              splitList(*asyncFuncs),
		NonFinalThrowingMethods: splitList(*nonFinalThrows),
		// Recorded, not used: classify above has already consumed these.
		Imports:              imports,
		SelectionFile:        *selectionPath,
		SubstitutionsFile:    *substitutionPath,
		VerifySamplesFile:    *verifySamplesPath,
		VoidFuncs:            splitList(*voidFuncs),
		IteratorTypes:        splitList(*iterators),
		FailableInitializers: failableInits,
		Typealiases:          f.Typealiases,
		Require:              &require,
	}
	if *selectionPath != "" {
		data, err := os.ReadFile(*selectionPath)
		if err != nil {
			return fmt.Errorf("read selection: %w", err)
		}
		var selection swiftgen.Selection
		if err := decodeJSON(data, &selection); err != nil {
			return fmt.Errorf("decode selection: %w", err)
		}
		g.Selection = &selection
	}
	if *substitutionPath != "" {
		data, err := os.ReadFile(*substitutionPath)
		if err != nil {
			return fmt.Errorf("read substitutions: %w", err)
		}
		if err := decodeJSON(data, &g.Substitutions); err != nil {
			return fmt.Errorf("decode substitutions: %w", err)
		}
	}
	if *verifySamplesPath != "" {
		data, err := os.ReadFile(*verifySamplesPath)
		if err != nil {
			return fmt.Errorf("read verify samples: %w", err)
		}
		var samples swiftgen.VerifySamples
		if err := decodeJSON(data, &samples); err != nil {
			return fmt.Errorf("decode verify samples: %w", err)
		}
		g.VerifySamples = &samples
	}
	res, err := g.Generate()
	if err != nil {
		return err
	}
	// One transaction: every file and the manifest describing them land
	// together or not at all, and files a previous generation owned and
	// this one does not are removed.
	if err := g.Write(outdir, res); err != nil {
		return err
	}
	fmt.Printf("%d accepted, %d refused\n", len(res.Accepted), len(res.Refused))
	return nil
}

// verify runs the generated differential test in dir. The comparison lives in
// the generated test rather than here, so that a user running go test and a
// user running swiftgo verify are running the same gate.
func verify(args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("usage: swiftgo verify <dir>")
	}
	dir := args[0]
	if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
		// A generated package with its own module is tested from inside
		// it; one inside a larger module is tested by path.
		return goTest(dir, ".")
	}
	return goTest("", "./"+filepath.ToSlash(dir))
}

// runMarker is the line go test -v prints when it starts the differential
// test. Its absence from a zero-exit run means -run matched nothing.
const runMarker = "=== RUN   TestDifferential"

func goTest(dir, pattern string) error {
	// -count=1 because the test cache keys on package inputs, not on the
	// framework the differential calls: a cached ok proves nothing about
	// the SDK in front of it today.
	cmd := exec.Command("go", "test", "-count=1", "-timeout", "60m", "-run", "TestDifferential", "-v", pattern)
	cmd.Dir = dir
	var buf bytes.Buffer
	cmd.Stdout = io.MultiWriter(os.Stdout, &buf)
	cmd.Stderr = io.MultiWriter(os.Stderr, &buf)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("differential test: %w", err)
	}
	// go test exits 0 when -run matches no test at all. A gate that
	// matched nothing is not a pass.
	if !strings.Contains(buf.String(), runMarker) {
		return fmt.Errorf("verify: no TestDifferential ran in %s: go test printed no %q", pattern, runMarker)
	}
	return nil
}

// identityList collects a flag that may be repeated, one whole value per
// occurrence.
//
// A declaration identity spells out its parameter list —
// "Foundation.URL.init?(string: Swift.String, encodingInvalidCharacters:
// Swift.Bool)" — so it contains commas of its own and cannot survive
// [splitList]. Under a comma-separated flag every multi-parameter identity was
// shredded into fragments that matched no declaration, which is unrepresentable
// rather than merely awkward.
type identityList []string

func (l *identityList) String() string { return strings.Join(*l, "; ") }

func (l *identityList) Set(v string) error {
	if v == "" {
		return fmt.Errorf("empty identity")
	}
	*l = append(*l, v)
	return nil
}

// splitList splits a comma-separated flag value, and returns nil for an empty
// one so that the generated source carries nil rather than a one-element slice
// holding the empty string.
func splitList(v string) []string {
	if v == "" {
		return nil
	}
	return strings.Split(v, ",")
}
