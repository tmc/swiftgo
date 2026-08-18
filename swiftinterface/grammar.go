package swiftinterface

import (
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

// A Grammar is how the compiler that wrote a .swiftinterface prints the
// declarations in it. Only one production differs across the versions swiftgo
// has measured, and it is the module separator: Swift 6.4 prints a qualified
// name as Module::Type where 6.3.3 prints Module.Type.
//
// The grammar is selected from the swift-compiler-version line of the file
// being parsed, and from nothing else. It is not sniffed from the separators
// that appear, because that infers which printer wrote the file from what the
// file contains when the file states it outright, and because a parser that
// accepts both spellings everywhere accepts malformed input silently and
// cannot fail when a future printer changes something it did not anticipate.
//
// It is not read from the environment either. A toolchain and the SDK it ships
// with are built by different compilers, and in the shipping product the
// disagreement crosses the version line: Xcode 26 carries swiftc 6.3.3 beside
// SDK interfaces printed by 6.3.2, and Xcode-beta 27 carries swiftc 6.4.0.30.4
// beside interfaces printed by 6.4.0.31.4. A gate on swiftc --version would
// select the 6.3.3 grammar to parse 6.3.2 output. Those two grammars agree, so
// it would pass its own tests and fail on the first release where they do not.
//
// The gate is on the language version, not the build string: the printer
// grammar tracks the former, while build strings move with every seed for
// reasons unrelated to output format.
type Grammar struct {
	// Major and Minor are the language version the file states, as in 6
	// and 4 for "Apple Swift version 6.4". They are zero when Fallback is
	// set.
	Major, Minor int

	// Separator is how this grammar spells the module separator: "::" or
	// ".". It is empty when Fallback is set, because a file that does not
	// say which printer wrote it does not decide between them.
	Separator string

	// Fallback names why the version could not be read, and is empty for
	// every file that states one. A non-empty Fallback means the parser
	// accepted both spellings, which is a signal to add a version line to
	// whatever produced the input, not a state to sit in: it cannot fail
	// on a printer change, which is the whole reason the grammar is
	// version-selected. ParseModuleFile reports it to GrammarWarnings.
	Fallback string
}

// newestMeasured is the newest language version whose printing grammar swiftgo
// has measured against a compiler. A file printed by anything newer is parsed
// with this grammar — there is nothing better to guess — but Header.Validate
// refuses to generate against it, so a printer change in 6.5 fails loudly here
// rather than silently downstream.
var newestMeasured = Grammar{Major: 6, Minor: 4, Separator: "::"}

// doubleColonFrom is the first language version whose printer writes
// Module::Type. Measured on one fixture under two toolchains with identical
// flags: 6.3.3 prints "extension qq.QBox : qq.QTag", 6.4 prints
// "extension qq::QBox : qq::QTag".
var doubleColonFrom = [2]int{6, 4}

// SelectGrammar returns the printing grammar for a swift-compiler-version
// line, as Header.CompilerVersion holds it: the text after the prefix, as in
// "Apple Swift version 6.4 effective-5.10 (swiftlang-6.4.0.31.4 clang-...)".
func SelectGrammar(compilerVersion string) Grammar {
	major, minor, ok := languageVersion(compilerVersion)
	if !ok {
		if strings.TrimSpace(compilerVersion) == "" {
			return Grammar{Fallback: "no swift-compiler-version line"}
		}
		return Grammar{Fallback: fmt.Sprintf("swift-compiler-version %q states no language version", compilerVersion)}
	}
	g := Grammar{Major: major, Minor: minor, Separator: "."}
	if major > doubleColonFrom[0] || (major == doubleColonFrom[0] && minor >= doubleColonFrom[1]) {
		g.Separator = "::"
	}
	return g
}

// Unmeasured reports that the file was printed by a compiler newer than any
// whose grammar swiftgo has measured, so the productions it uses are assumed
// rather than known.
func (g Grammar) Unmeasured() bool {
	if g.Fallback != "" {
		return false
	}
	return g.Major > newestMeasured.Major || (g.Major == newestMeasured.Major && g.Minor > newestMeasured.Minor)
}

// String names the grammar the way a refusal or a warning should print it.
func (g Grammar) String() string {
	if g.Fallback != "" {
		return "unversioned (" + g.Fallback + ")"
	}
	return fmt.Sprintf("Swift %d.%d, module separator %q", g.Major, g.Minor, g.Separator)
}

// canonical rewrites one line of an interface into the spelling the rest of
// this package reads: a module separator is a single ".".
//
// This is the one place the separator difference is handled. Doing it per
// parsing site is how headerName kept cutting a qualified name at the first
// colon while splitExtensionSubject, holding the same rule, was already
// correct — the same defect in two functions, and only one of them fixed.
// Seven more sites split on ':' downstream: tuple results, refinement text,
// enum payloads, nominal headers, parameter types.
//
// Under a grammar that prints ".", a "::" is left alone rather than accepted:
// the file said which printer wrote it, and text that contradicts that is not
// silently repaired.
func (g Grammar) canonical(line string) string {
	if g.Separator == "::" || g.Fallback != "" {
		// CanonicalTypeSpelling rather than a bare ReplaceAll: a
		// printer that qualifies with "::" qualifies every component of
		// a NESTED type separately, and replacing the separator alone
		// turns AIModelCache.Policy into a three-level name that
		// resolves to nothing. This is the one place the separator is
		// handled, so it is the one place the repetition can be, too.
		return CanonicalTypeSpelling(line)
	}
	return line
}

// languageVersion reads the language version out of a swift-compiler-version
// line: the dotted number after the word "version". "Apple Swift version 6.4
// effective-5.10 (swiftlang-6.4.0.31.4 ...)" is 6.4 — not 6.4.0.31.4, which is
// the build string, and not 5.10, which is the language mode the module was
// compiled in and says nothing about how it is printed.
func languageVersion(s string) (major, minor int, ok bool) {
	fields := strings.Fields(s)
	for i, f := range fields {
		if f != "version" || i+1 >= len(fields) {
			continue
		}
		parts := strings.Split(fields[i+1], ".")
		if len(parts) < 2 {
			continue
		}
		major, err := strconv.Atoi(parts[0])
		if err != nil {
			continue
		}
		minor, err := strconv.Atoi(parts[1])
		if err != nil {
			continue
		}
		return major, minor, true
	}
	return 0, 0, false
}

// GrammarWarnings is where ParseModuleFile reports a file on disk that states
// no language version, naming the path. A fallback that fires without being
// seen is indistinguishable from accepting both spellings everywhere, which is
// the thing the version gate exists to avoid; naming the file makes it an
// action rather than a steady state.
//
// It is a variable so that a test reads the warning instead of the terminal.
var GrammarWarnings io.Writer = os.Stderr
