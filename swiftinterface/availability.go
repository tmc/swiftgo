package swiftinterface

import (
	"fmt"
	"strconv"
	"strings"
)

// An Availability is what one @available clause says about one platform.
// swiftc prints two forms, and both appear in the SDK:
//
//	@available(iOS 13.0, macOS 10.15, watchOS 6.0, *)
//	@available(macOS, introduced: 10.15, obsoleted: 26.0, message: "...")
//
// The first names a platform and the version it was introduced in, once per
// platform. The second names one platform and states each fact separately. A
// clause whose platform is "*" applies to every platform.
type Availability struct {
	Platform    string // "macOS", "iOS", "swift", or "*"
	Introduced  string // version, or empty
	Deprecated  string // version, or empty; a bare "deprecated" leaves this empty
	Obsoleted   string // version, or empty
	Unavailable bool
}

// availabilityPrefix is what a clause starts with. It is matched with its open
// parenthesis so that no other attribute beginning with the same letters can
// be read as one.
const availabilityPrefix = "@available("

// readAvailability returns every @available clause on the line. Anything the
// clause says that this package does not model — message, renamed, and the
// trailing "*" — is skipped rather than guessed at.
func readAvailability(line string) []Availability {
	var out []Availability
	for {
		i := strings.Index(line, availabilityPrefix)
		if i == -1 {
			return out
		}
		args, rest, ok := clauseArgs(line[i+len(availabilityPrefix)-1:])
		if !ok {
			return out
		}
		out = append(out, parseAvailability(args)...)
		line = rest
	}
}

// clauseArgs reads the parenthesised argument list s opens with, and returns
// it without its parentheses along with what follows. Nesting and quoted
// strings are tracked because a message argument holds both, as in
// message: "Use withMultiArray(for:) instead".
func clauseArgs(s string) (args, rest string, ok bool) {
	depth, quoted := 0, false
	for i, r := range s {
		switch {
		case quoted:
			if r == '"' {
				quoted = false
			}
		case r == '"':
			quoted = true
		case r == '(':
			depth++
		case r == ')':
			depth--
			if depth == 0 {
				return s[1:i], s[i+1:], true
			}
		}
	}
	return "", "", false
}

// parseAvailability parses one clause's arguments. The short form yields one
// entry per platform; the long form yields exactly one.
func parseAvailability(args string) []Availability {
	items := splitArguments(args)
	if len(items) == 0 {
		return nil
	}
	if len(items) > 1 && !strings.Contains(items[0], " ") {
		return []Availability{longAvailability(items)}
	}
	var out []Availability
	for _, item := range items {
		platform, version, found := strings.Cut(item, " ")
		if !found || platform == "*" {
			// The trailing "*" says the clause is exhaustive for the
			// platforms it names, which is not a fact about any one of
			// them.
			continue
		}
		out = append(out, Availability{Platform: platform, Introduced: strings.TrimSpace(version)})
	}
	return out
}

// longAvailability parses the form that names one platform and then states
// each fact as its own argument.
func longAvailability(items []string) Availability {
	a := Availability{Platform: items[0]}
	for _, item := range items[1:] {
		key, value, found := strings.Cut(item, ":")
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		switch {
		case key == "unavailable":
			a.Unavailable = true
		case !found:
			// A bare "deprecated" with no version, or an argument
			// this package does not model.
			if key == "deprecated" {
				a.Deprecated = "*"
			}
		case key == "introduced":
			a.Introduced = value
		case key == "deprecated":
			a.Deprecated = value
		case key == "obsoleted":
			a.Obsoleted = value
		}
	}
	return a
}

// splitArguments splits an argument list at the commas that separate its
// arguments, leaving those inside parentheses or a string alone.
func splitArguments(args string) []string {
	var out []string
	depth, quoted, start := 0, false, 0
	for i, r := range args {
		switch {
		case quoted:
			if r == '"' {
				quoted = false
			}
		case r == '"':
			quoted = true
		case r == '(':
			depth++
		case r == ')':
			depth--
		case r == ',' && depth == 0:
			out = append(out, strings.TrimSpace(args[start:i]))
			start = i + 1
		}
	}
	if s := strings.TrimSpace(args[start:]); s != "" {
		out = append(out, s)
	}
	return out
}

// MacOSAvailability reports whether the declaration may be called on macOS
// target, and names the first requirement it does not meet. A declaration with
// no clause about macOS is available: swiftc prints a clause only where the
// declaration is restricted.
//
// Deprecation is not a refusal. A deprecated declaration is still callable,
// and refusing it would remove a working binding for a reason the runtime does
// not enforce.
func (d *Decl) MacOSAvailability(target string) (bool, string) {
	for _, a := range d.Availability {
		if !strings.EqualFold(a.Platform, "macOS") && a.Platform != "*" {
			continue
		}
		where := "macOS"
		if a.Platform == "*" {
			where = "every platform"
		}
		switch {
		case a.Unavailable:
			return false, fmt.Sprintf("unavailable on %s", where)
		case a.Introduced != "" && compareVersions(a.Introduced, target) > 0:
			return false, fmt.Sprintf("introduced in macOS %s; the target is macOS %s", a.Introduced, target)
		case a.Obsoleted != "" && compareVersions(a.Obsoleted, target) <= 0:
			return false, fmt.Sprintf("obsoleted in macOS %s; the target is macOS %s", a.Obsoleted, target)
		}
	}
	return true, ""
}

// compareVersions orders two dotted version numbers. A component that is not a
// number sorts as zero, which is what an unreadable version deserves: it must
// not silently outrank a real one.
func compareVersions(a, b string) int {
	as, bs := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(as) || i < len(bs); i++ {
		x, y := 0, 0
		if i < len(as) {
			x, _ = strconv.Atoi(as[i])
		}
		if i < len(bs) {
			y, _ = strconv.Atoi(bs[i])
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}
