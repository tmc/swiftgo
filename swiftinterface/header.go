package swiftinterface

import (
	"fmt"
	"strings"
)

// Header records what a .swiftinterface states about itself. Every field is
// read from the comment lines swiftc prints ahead of the declarations:
//
//	// swift-interface-format-version: 1.0
//	// swift-compiler-version: Apple Swift version 6.4 (swiftlang-6.4.0.30.4)
//	// swift-module-flags: -target arm64-apple-macosx26.0 -enable-library-evolution -module-name M
//
// Those lines are the only place an interface says which compiler wrote it,
// which target it describes, and whether it was built with library evolution.
// A declaration is only as portable as the file it came from, so the header
// travels with the declarations instead of being skipped as a comment.
//
// The zero Header is what a file with no such lines yields. Validate reports
// that as absent provenance rather than as an interface that happens to
// satisfy every requirement.
type Header struct {
	FormatVersion   string // swift-interface-format-version
	CompilerVersion string // swift-compiler-version, verbatim
	Module          string // -module-name
	Target          string // -target, the whole triple

	// Architecture, Vendor, Platform and MinimumOS are the target triple
	// split apart: arm64-apple-macosx26.0 is arm64, apple, macosx, 26.0.
	// They are empty when the triple is absent or unparseable, which
	// Validate refuses rather than guesses at.
	Architecture string
	Vendor       string
	Platform     string
	MinimumOS    string

	LibraryEvolution bool     // -enable-library-evolution present
	Flags            []string // swift-module-flags, as written
}

// Header comment prefixes. swift-module-flags-ignorable is deliberately not
// read: swiftc marks those flags as ones a consumer may ignore, so a fact
// found only there is not a fact this package will refuse on.
const (
	formatVersionPrefix   = "// swift-interface-format-version:"
	compilerVersionPrefix = "// swift-compiler-version:"
	moduleFlagsPrefix     = "// swift-module-flags:"
)

// readHeaderLine records what line says about the interface and reports
// whether it was a header line at all. Later lines win, matching swiftc, which
// prints each of these once.
func (h *Header) readHeaderLine(line string) bool {
	switch {
	case strings.HasPrefix(line, formatVersionPrefix):
		h.FormatVersion = strings.TrimSpace(strings.TrimPrefix(line, formatVersionPrefix))
	case strings.HasPrefix(line, compilerVersionPrefix):
		h.CompilerVersion = strings.TrimSpace(strings.TrimPrefix(line, compilerVersionPrefix))
	case strings.HasPrefix(line, moduleFlagsPrefix):
		h.readModuleFlags(strings.TrimSpace(strings.TrimPrefix(line, moduleFlagsPrefix)))
	default:
		return false
	}
	return true
}

// readModuleFlags reads the swift-module-flags line. Flags that take a value
// print it as the next field, so -target and -module-name are read by
// position rather than by splitting on "=".
func (h *Header) readModuleFlags(flags string) {
	h.Flags = strings.Fields(flags)
	for i, f := range h.Flags {
		switch f {
		case "-target":
			if i+1 < len(h.Flags) {
				h.setTarget(h.Flags[i+1])
			}
		case "-module-name":
			if i+1 < len(h.Flags) {
				h.Module = h.Flags[i+1]
			}
		case "-enable-library-evolution":
			h.LibraryEvolution = true
		}
	}
}

// setTarget records the triple and, when it is the arch-vendor-os form Swift
// prints, its parts. An unrecognised triple is kept whole and left unsplit so
// that Validate can name what it could not read.
func (h *Header) setTarget(target string) {
	h.Target = target
	h.Architecture, h.Vendor, h.Platform, h.MinimumOS = "", "", "", ""
	parts := strings.Split(target, "-")
	if len(parts) < 3 {
		return
	}
	h.Architecture, h.Vendor = parts[0], parts[1]
	// The OS field carries its minimum version as a suffix: macosx26.0.
	os := parts[2]
	i := strings.IndexAny(os, "0123456789")
	if i == -1 {
		h.Platform = os
		return
	}
	h.Platform, h.MinimumOS = os[:i], os[i:]
}

// samePlatform reports whether two spellings name the same platform. swiftc
// writes macosx in an interface it emits and macos in the ones shipped in the
// SDK, and both mean the same operating system.
func samePlatform(a, b string) bool {
	if a == b {
		return true
	}
	return (a == "macos" || a == "macosx") && (b == "macos" || b == "macosx")
}

// Requirements are the facts an interface must state before swiftgo will
// generate against it. An empty field is not checked.
type Requirements struct {
	Architecture string // required Architecture, as in "arm64"
	Platform     string // required Platform, as in "macosx"
	Module       string // module the caller asked to generate
}

// Validate reports why the header does not describe an interface swiftgo can
// generate against. Absent provenance is a refusal: a file that does not say
// which compiler, target, or evolution mode produced it cannot be shown to
// match the runtime the generated code will call.
func (h Header) Validate(req Requirements) error {
	switch {
	case h.FormatVersion == "":
		return fmt.Errorf("interface header: no swift-interface-format-version line; provenance is required")
	case h.CompilerVersion == "":
		return fmt.Errorf("interface header: no swift-compiler-version line; provenance is required")
	case len(h.Flags) == 0:
		return fmt.Errorf("interface header: no swift-module-flags line; provenance is required")
	case h.Target == "":
		return fmt.Errorf("interface header: no -target in swift-module-flags")
	case h.Architecture == "" || h.Platform == "":
		return fmt.Errorf("interface header: target %q is not an architecture-vendor-os triple", h.Target)
	case h.Module == "":
		return fmt.Errorf("interface header: no -module-name in swift-module-flags")
	}
	if req.Architecture != "" && h.Architecture != req.Architecture {
		return fmt.Errorf("interface header: target %q is %s; swiftgo generates for %s only", h.Target, h.Architecture, req.Architecture)
	}
	if req.Platform != "" && !samePlatform(h.Platform, req.Platform) {
		return fmt.Errorf("interface header: target %q is %s; swiftgo generates for %s only", h.Target, h.Platform, req.Platform)
	}
	if req.Module != "" && h.Module != req.Module {
		return fmt.Errorf("interface header: -module-name is %s; the requested module is %s", h.Module, req.Module)
	}
	if !h.LibraryEvolution {
		return fmt.Errorf("interface header: module %s was built without -enable-library-evolution", h.Module)
	}
	// A file printed by a compiler newer than any whose printing grammar
	// swiftgo has measured was parsed with the newest grammar it knows.
	// That is a guess, and it is the guess that fails silently: the
	// declarations parse, the verdicts look ordinary, and a production that
	// changed shows up as a wrong binding rather than as an error. Refusing
	// here is what makes the version gate loud on 6.5.
	if g := h.Grammar(); g.Unmeasured() {
		return fmt.Errorf("interface header: %s was printed by Swift %d.%d; swiftgo has measured the printing grammar through %d.%d only",
			h.CompilerVersion, g.Major, g.Minor, newestMeasured.Major, newestMeasured.Minor)
	}
	return nil
}

// Grammar is the printing grammar this header states, and the one Parse used
// to read the declarations under it.
func (h Header) Grammar() Grammar { return SelectGrammar(h.CompilerVersion) }
