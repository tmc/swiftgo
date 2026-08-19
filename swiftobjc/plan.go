package swiftobjc

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// This file is the part of a plan that is derivation rather than dispatch: the
// names an Objective-C message send is made of, spelled from facts a
// .swiftinterface line carries. It has no build tag because a generator that
// writes a plan down runs on any host, while sending the message needs the
// Objective-C runtime and arm64 register placement.

// SwiftClassName returns the Objective-C name of a Swift class declared in
// module with the given name and no explicit @objc name. It is the spelling
// objc_getClass answers to, and it is not the mangled Swift symbol.
func SwiftClassName(module, class string) string {
	var b strings.Builder
	b.WriteString("_TtC")
	b.WriteString(strconv.Itoa(len(module)))
	b.WriteString(module)
	b.WriteString(strconv.Itoa(len(class)))
	b.WriteString(class)
	return b.String()
}

// SelectorName returns the selector Swift infers for an @objc method with the
// given base name and argument labels, or an error for a shape whose inference
// this package has not measured.
//
// The rule is not concatenation. Swift folds the FIRST argument label into the
// base name, capitalized, and appends the remaining labels each followed by a
// colon. Measured on a compiled fixture:
//
//	func objcPing(_ x: Int)            -> objcPing:
//	func d2bxAdd(to x: Int, by y: Int) -> d2bxAddTo:by:
//
// A method whose first parameter is unlabeled makes the fold the identity,
// which is why it cannot tell a derived selector apart from an echoed one.
//
// An unlabeled parameter after the first is refused. Swift spells its selector
// piece as an empty component, and nothing here has measured one.
func SelectorName(base string, labels []string) (string, error) {
	if base == "" {
		return "", fmt.Errorf("objc selector: empty base name")
	}
	if len(labels) == 0 {
		return base, nil
	}
	var b strings.Builder
	b.WriteString(base)
	if labels[0] != "" {
		b.WriteString(upperFirst(labels[0]))
	}
	b.WriteString(":")
	for _, label := range labels[1:] {
		if label == "" {
			return "", fmt.Errorf("objc selector %s: an unlabeled parameter after the first is unmeasured", base)
		}
		b.WriteString(label)
		b.WriteString(":")
	}
	return b.String(), nil
}

func upperFirst(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	if r == utf8.RuneError {
		return s
	}
	return string(unicode.ToUpper(r)) + s[n:]
}

// A Plan describes one Objective-C message send.
//
// Class and Selector are names, not addresses. They are what the plan is,
// and resolving them is [Plan.Resolve]'s job; a plan is therefore inert data
// that can be written down, compared, and serialized without a loaded image.
//
// Args is the number of explicit integer-class arguments. It is checked
// against the selector's colon count on resolve, because a selector whose
// arity disagrees with the plan is the defect this type exists to catch: the
// runtime will happily send any selector to any object and read whatever the
// argument registers hold.
type Plan struct {
	Class    string
	Selector string
	Args     int

	// Result is true when the message returns an integer-class value.
	// A false Result makes [Plan.Send] discard x0, which is what says the
	// plan knows the difference rather than returning a register that
	// happens to be there.
	Result bool
}
