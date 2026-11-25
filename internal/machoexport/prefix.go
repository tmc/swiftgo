package machoexport

import (
	"strconv"
	"strings"
)

// SwiftSymbolPrefix derives a conservative Mach-O export-trie prefix for a
// module-qualified Swift symbol name (such as "MyModule.add(_:_:)",
// "Foundation.URL", or "Foundation.URL.init(string:)").
//
// It returns ("", false) for unqualified names, standard-library/Clang
// abbreviated modules ("Swift", "__C", "__C_Synthesized"), or names with
// non-ASCII/operator identifiers where Swift's mangler uses a different prefix.
// Callers should fall back to scanning "_$s" when ok is false or when the
// prefix subtree yields no matches (for example, cross-module extensions).
func SwiftSymbolPrefix(name string) (string, bool) {
	if name == "" {
		return "", false
	}
	// Strip parameter list, return arrow, or generic clause to get the
	// dotted declaration path (e.g. "MyModule.Point.distance").
	head := name
	if i := strings.IndexAny(head, "(< "); i >= 0 {
		head = head[:i]
	}
	dot := strings.IndexByte(head, '.')
	if dot <= 0 {
		return "", false
	}
	mod := head[:dot]
	if mod == "Swift" || mod == "__C" || mod == "__C_Synthesized" {
		return "", false
	}
	if !isASCIIIdent(mod) {
		return "", false
	}
	rest := head[dot+1:]
	if rest == "" {
		// Module-only prefix like "MyModule." -> "_$s8MyModule"
		return "_$s" + strconv.Itoa(len(mod)) + mod, true
	}
	decl := rest
	if nextDot := strings.IndexByte(rest, '.'); nextDot >= 0 {
		decl = rest[:nextDot]
	}
	if !isASCIIIdent(decl) {
		return "_$s" + strconv.Itoa(len(mod)) + mod, true
	}
	// Swift 5+ mangling encodes "<len><Module><len><Decl>" right after "_$s"
	// for top-level functions, types, and members of types in that module.
	// Stopping after the first declaration component keeps the prefix valid
	// across struct (V), class (C), enum (O), protocol (P), and function tags.
	return "_$s" + strconv.Itoa(len(mod)) + mod + strconv.Itoa(len(decl)) + decl, true
}

func isASCIIIdent(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		isAlpha := (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || c == '_'
		isDigit := c >= '0' && c <= '9'
		if i == 0 && !isAlpha {
			return false
		}
		if !isAlpha && !isDigit {
			return false
		}
	}
	return true
}
