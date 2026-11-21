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

// maxArgs is the number of explicit arguments a plan may carry. The receiver
// takes x0 and the selector takes x1, so six integer registers are left. An
// argument past them belongs on the stack, and a stack placement this package
// has not measured is refused rather than guessed at.
const maxArgs = 6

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

// ObjCProtocolName returns the Objective-C name of a Swift @objc protocol
// declared in module with the given name and no explicit @objc name. It is the
// spelling objc_getProtocol answers to.
//
// It is not SwiftClassName with a letter changed. A protocol's name carries a
// trailing underscore that a class's does not, because the mangling admits a
// protocol LIST and the underscore terminates it; a one-protocol list and a
// class differ in that character alone.
func ObjCProtocolName(module, proto string) string {
	var b strings.Builder
	b.WriteString("_TtP")
	b.WriteString(strconv.Itoa(len(module)))
	b.WriteString(module)
	b.WriteString(strconv.Itoa(len(proto)))
	b.WriteString(proto)
	b.WriteString("_")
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
	if strings.ContainsRune(base, 0) {
		return "", fmt.Errorf("objc selector: base name contains NUL byte")
	}
	if strings.ContainsRune(base, ':') {
		return "", fmt.Errorf("objc selector %q: base name must not contain ':'", base)
	}
	if len(labels) == 0 {
		return base, nil
	}
	for i, label := range labels {
		if strings.ContainsRune(label, 0) {
			return "", fmt.Errorf("objc selector %s: label %d contains NUL byte", base, i)
		}
		if strings.ContainsRune(label, ':') {
			return "", fmt.Errorf("objc selector %s: label %d (%q) must not contain ':'", base, i, label)
		}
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

// A Method is one requirement a Go-realized class answers.
//
// Args counts explicit integer-class arguments; the receiver and the selector
// are not among them. Result says the method returns an integer-class value,
// which is what decides the first character of the encoding.
type Method struct {
	Selector string
	Args     int
	Result   bool
}

// Encoding returns the Objective-C type encoding the Swift compiler emits for a
// method of this shape.
//
// The encoding is not a list of type letters. Each letter is followed by the
// byte offset of that value in the notional argument frame, and the return
// type's number is the frame's whole size, so the string carries an arithmetic
// this derives rather than copies. Measured against the compiler on the
// fixture's own @objc methods:
//
//	objcPing(_ x: Int) -> Int          q24@0:8q16
//	d2bxAdd(to: Int, by: Int) -> Int   q32@0:8q16q24
//
// The receiver occupies offset 0 and the selector offset 8, so the first
// explicit argument stands at 16 and the frame is eight bytes per word of
// receiver, selector and arguments together.
//
// Nothing on an ordinary objc_msgSend consults this string: a wrong encoding
// returns the right answer. It is derived correctly anyway, and gated against
// the compiler's own, because the paths that DO read it -- forwarding, and any
// tool that reflects over the method list -- are reached by a caller that
// cannot then be told the class was built wrong.
func (m Method) Encoding() (string, error) {
	if m.Selector == "" {
		return "", fmt.Errorf("objc method: empty selector")
	}
	if strings.ContainsRune(m.Selector, 0) {
		return "", fmt.Errorf("objc method: selector contains NUL byte")
	}
	if m.Args < 0 || m.Args > maxArgs {
		return "", fmt.Errorf("objc method %s: %d arguments, want 0 to %d", m.Selector, m.Args, maxArgs)
	}
	if n := strings.Count(m.Selector, ":"); n != m.Args {
		return "", fmt.Errorf("objc method %s: selector takes %d arguments, method declares %d", m.Selector, n, m.Args)
	}
	var b strings.Builder
	if m.Result {
		b.WriteString("q")
	} else {
		b.WriteString("v")
	}
	b.WriteString(strconv.Itoa(8 * (2 + m.Args)))
	b.WriteString("@0:8")
	for i := 0; i < m.Args; i++ {
		b.WriteString("q")
		b.WriteString(strconv.Itoa(16 + 8*i))
	}
	return b.String(), nil
}

// A DelegatePlan describes an Objective-C class realized from Go so that
// compiled Swift can call into it.
//
// Class is the name to register the new class under, Protocol the Objective-C
// name of the @objc protocol it declares conformance to, and Methods the
// requirements it answers.
//
// Protocol may be empty, and a plan that leaves it empty still works on the
// paths measured here: an `any P` existential of an @objc protocol is a bare
// object reference, and Swift consults no conformance at the boundary. It is
// declared anyway, because a class that answers a protocol's selectors without
// saying so is invisible to conformsToProtocol and to every framework that asks
// before it sends.
type DelegatePlan struct {
	Class    string
	Protocol string
	Methods  []Method
}
