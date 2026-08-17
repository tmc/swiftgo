package swiftinterface

import "strings"

// An OriginallyDefinedIn is what one @_originallyDefinedIn clause says: the
// module a declaration mangles in, for one platform.
//
//	@_originallyDefinedIn(module: "CoreAIRuntime", macOS 27.0)
//
// The attribute is printed once per platform, so one declaration carries a run
// of them naming the same module. The run's length is not fixed. Measured over
// the 261 public arm64e-apple-macos interfaces of MacOSX27.0.sdk, the 2,160
// declarations carrying the attribute carry 1 of them 39 times, 2 twelve times,
// 3 four hundred and ninety-three times, 4 one thousand five hundred and twelve
// times and 5 one hundred and four times. A parser that consumed a fixed five —
// the shape CoreAIDelegates happens to have — would misread all but those 104.
// The run is therefore consumed until the first line that is not an attribute.
//
// The subject is not always an extension either: 1,216 of those 2,160 are, and
// the other ~944 sit on a public struct, var, class, enum, protocol or member.
// The attribute is read here as a general fact about whatever declaration is
// being mangled, and extension membership is orthogonal to it.
type OriginallyDefinedIn struct {
	// Module is the module the declaration mangles in. It is independent of
	// the module of the interface that declares it and of the library that
	// ships it: AIModel.loadFunction(named:) is declared in CoreAIDelegates,
	// mangles as 13CoreAIRuntime and ships in CoreAIDelegates.
	Module string
	// Platform and Version are the platform the clause applies to and the
	// version it applies from, as written. Neither changes the symbol; they
	// decide which deployment targets the move applies to. swiftc rejects
	// the attribute unless the same declaration carries an explicit
	// @available for the same platform, so a written run is never shorter
	// than one @available plus one of these.
	Platform string
	Version  string
}

// originallyDefinedInPrefix is what a clause starts with, matched with its open
// parenthesis so that no other attribute beginning with the same letters can be
// read as one.
const originallyDefinedInPrefix = "@_originallyDefinedIn("

// readOriginallyDefinedIn returns every @_originallyDefinedIn clause on the
// line, in the order written. The clauses are read here rather than off
// [Decl.Attributes] because that field splits a line on whitespace: the module
// is a separate field there, so every clause in a run collapses to the one
// token "@_originallyDefinedIn(module:" and the module string is discarded.
func readOriginallyDefinedIn(line string) []OriginallyDefinedIn {
	var out []OriginallyDefinedIn
	for {
		i := strings.Index(line, originallyDefinedInPrefix)
		if i == -1 {
			return out
		}
		args, rest, ok := clauseArgs(line[i+len(originallyDefinedInPrefix)-1:])
		if !ok {
			return out
		}
		if o, ok := parseOriginallyDefinedIn(args); ok {
			out = append(out, o)
		}
		line = rest
	}
}

// parseOriginallyDefinedIn parses one clause's arguments. A clause naming no
// module is dropped rather than recorded with an empty one: the module is the
// whole content of the attribute, and a clause recorded without it would say
// "this declaration moved somewhere" — a fact with no use and a wrong symbol
// behind it.
func parseOriginallyDefinedIn(args string) (OriginallyDefinedIn, bool) {
	var o OriginallyDefinedIn
	for _, item := range splitArguments(args) {
		if key, value, found := strings.Cut(item, ":"); found && strings.TrimSpace(key) == "module" {
			o.Module = strings.Trim(strings.TrimSpace(value), `"`)
			continue
		}
		if item == "*" || o.Platform != "" {
			continue
		}
		platform, version, _ := strings.Cut(item, " ")
		o.Platform, o.Version = strings.TrimSpace(platform), strings.TrimSpace(version)
	}
	if o.Module == "" {
		return OriginallyDefinedIn{}, false
	}
	return o, true
}

// manglingOverride reports the module a run of clauses moves a declaration to,
// and whether the run says more than one thing.
//
// A symbol names exactly one module, so a run naming two is a run this package
// did not read: it reports unread rather than taking the first, because taking
// the first is how a wrong module reaches a mangler and resolves to a null
// address with no error.
func manglingOverride(clauses []OriginallyDefinedIn) (module string, unread bool) {
	for _, c := range clauses {
		switch {
		case module == "":
			module = c.Module
		case c.Module != module:
			return "", true
		}
	}
	return module, false
}

// splitExtensionSubject splits an extension's subject into the module that
// qualifies it and the type within that module.
//
// Both spellings are accepted for the same declaration. The MacOSX27.0.sdk
// interfaces write "Module::Type" — 1,216 extension subjects of 1,216, none
// unqualified — while swiftc 6.3.3 prints the same header back as
// "Module.Type", and prints it that way even where the source wrote the type
// bare. A parser recognizing only "::" therefore read every extension of a
// locally compiled interface as unqualified, with the module glued onto the
// front of the nominal.
//
// The split is at the first separator rather than the last, because an
// extension of a nested type prints as "swiftfixture.Outer.Inner", whose module
// is swiftfixture and whose nominal is Outer.Inner. The cost is that a
// hand-written subject that qualifies nothing but names a nested type,
// "Outer.Inner", reads as module Outer; no compiled interface spells it that
// way, and the declaration is refused either way, with a different reason.
func splitExtensionSubject(subject string) (qualified bool, module, nominal string) {
	if i := strings.Index(subject, "::"); i >= 0 {
		return true, subject[:i], subject[i+2:]
	}
	if i := strings.Index(subject, "."); i >= 0 {
		return true, subject[:i], subject[i+1:]
	}
	return false, "", subject
}
