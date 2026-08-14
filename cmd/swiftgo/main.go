// Swiftgo generates and verifies Go bindings for a Swift module.
//
// Usage:
//
//	swiftgo inspect <interface> <Module>
//	swiftgo gen [-swiftflags list] [-swiftenv list] <interface> <Module> <library> -o <dir>
//	swiftgo verify <dir>
//
// The interface is a .swiftinterface file, the library the dylib or framework
// binary the generated package loads. Swiftflags and swiftenv are
// comma-separated lists the generated differential test needs in order to
// compile and run a Swift program importing the module; a module outside the
// SDK needs at least -I, -L and -l. Gen resolves every candidate symbol
// against that library and emits nothing for a declaration whose symbol is
// absent. Verify runs the generated differential test, which compares each
// binding against the same declaration compiled by Swift.
package main

import (
	"encoding/json"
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
		return fmt.Errorf("usage: swiftgo <inspect|gen|verify> ...")
	}
	switch args[0] {
	case "inspect":
		return inspect(args[1:])
	case "gen":
		return gen(args[1:])
	case "verify":
		return verify(args[1:])
	default:
		return fmt.Errorf("unknown command %s", args[0])
	}
}

// classify reads an interface file and assigns every declaration a verdict.
func classify(path, module string) ([]swiftinterface.Decl, error) {
	decls, err := swiftinterface.ParseModuleFile(path, module)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	for i := range decls {
		decls[i].Module = module
		swiftinterface.Classify(&decls[i], 0)
	}
	return decls, nil
}

func inspect(args []string) error {
	if len(args) != 2 {
		return fmt.Errorf("usage: swiftgo inspect <interface> <Module>")
	}
	decls, err := classify(args[0], args[1])
	if err != nil {
		return err
	}
	for _, d := range decls {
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
	if err := fs.Parse(args); err != nil {
		return err
	}
	rest := fs.Args()
	if len(rest) != 5 || rest[3] != "-o" {
		return fmt.Errorf("usage: swiftgo gen [-select path] [-swiftflags list] [-swiftenv list] <interface> <Module> <library> -o <dir>")
	}
	iface, module, library, outdir := rest[0], rest[1], rest[2], rest[4]

	decls, err := classify(iface, module)
	if err != nil {
		return err
	}
	probe, err := swiftgen.ProbeImage(library)
	if err != nil {
		return err
	}
	g := swiftgen.Generator{
		Module:     module,
		Library:    library,
		Decls:      decls,
		Probe:      probe,
		SwiftFlags: splitList(*swiftFlags),
		SwiftEnv:   splitList(*swiftEnv),
	}
	if *selectionPath != "" {
		data, err := os.ReadFile(*selectionPath)
		if err != nil {
			return fmt.Errorf("read selection: %w", err)
		}
		var selection swiftgen.Selection
		dec := json.NewDecoder(strings.NewReader(string(data)))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&selection); err != nil {
			return fmt.Errorf("decode selection: %w", err)
		}
		var extra any
		if err := dec.Decode(&extra); err != io.EOF {
			if err == nil {
				return fmt.Errorf("decode selection: multiple JSON values")
			}
			return fmt.Errorf("decode selection: trailing data: %w", err)
		}
		g.Selection = &selection
	}
	res, err := g.Generate()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(outdir, 0o755); err != nil {
		return fmt.Errorf("create %s: %w", outdir, err)
	}
	for name, content := range res.Files {
		if err := os.WriteFile(filepath.Join(outdir, name), content, 0o644); err != nil {
			return fmt.Errorf("write %s: %w", name, err)
		}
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

func goTest(dir, pattern string) error {
	cmd := exec.Command("go", "test", "-run", "TestDifferential", "-v", pattern)
	cmd.Dir = dir
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("differential test: %w", err)
	}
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
