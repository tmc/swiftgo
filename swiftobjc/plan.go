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

// SwiftClassName returns the Objective-C runtime class name Swift assigns to
// a class declared in module without an explicit @objc(...) name
// (_TtC<len><module><len><class>). This is the name passed to [Class] and
// objc_getClass, not the mangled Swift symbol.
func SwiftClassName(module, class string) string {
	var b strings.Builder
	b.WriteString("_TtC")
	b.WriteString(strconv.Itoa(len(module)))
	b.WriteString(module)
	b.WriteString(strconv.Itoa(len(class)))
	b.WriteString(class)
	return b.String()
}

// ObjCProtocolName returns the Objective-C runtime name Swift assigns to an
// @objc protocol declared in module without an explicit @objc(...) name
// (_TtP<len><module><len><proto>_). The trailing underscore terminates the
// mangled protocol list and distinguishes protocol names from class names.
// This is the name passed to [Protocol] and objc_getProtocol.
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

// SelectorName returns the Objective-C selector Swift infers for an @objc
// method with the given base name and parameter labels.
//
// When labels is empty, SelectorName returns base unchanged. Otherwise Swift
// capitalizes the first non-empty label, appends it to base followed by ':',
// and appends each subsequent label followed by ':':
//
//	func ping(_ x: Int)            -> "ping:"
//	func add(to x: Int, by y: Int) -> "addTo:by:"
//
// SelectorName returns an error if base is empty, if base or any label
// contains ':' or NUL, or if a parameter after the first is unlabeled.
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

// Plan describes an Objective-C message send by class name, selector name,
// argument count, and return convention.
//
// Because Plan carries names rather than runtime addresses, it is pure data
// that can be constructed, compared, and serialized on any platform.
// [Plan.Resolve] validates that Args (0 to 6) matches the selector's colon
// count before looking up the class and selector.
type Plan struct {
	// Class is the Objective-C class name passed to [Class].
	Class string
	// Selector is the Objective-C selector name passed to [Selector].
	Selector string
	// Args is the number of explicit integer-class arguments (0 to 6),
	// excluding the receiver and selector.
	Args int
	// Result reports whether the message returns an integer-class value.
	// When false, [Plan.Send] discards x0 and returns 0.
	Result bool
}

// Method describes one Objective-C method implemented by a Go-realized class
// in a [DelegatePlan].
type Method struct {
	// Selector is the Objective-C selector name. Its colon count must equal Args.
	Selector string
	// Args is the number of explicit integer-class arguments, excluding the
	// receiver and selector. [DelegatePlan.Realize] supports 0 to 3 arguments;
	// [Method.Encoding] supports 0 to 6.
	Args int
	// Result reports whether the method returns an integer-class value ('q')
	// rather than void ('v').
	Result bool
}

// Encoding returns the Objective-C method type encoding for m, including
// notional argument frame size and per-parameter byte offsets (8 bytes per
// word for receiver at 0, selector at 8, and explicit arguments starting at 16):
//
//	ping(_ x: Int) -> Int            "q24@0:8q16"
//	add(to x: Int, by y: Int) -> Int "q32@0:8q16q24"
//
// Encoding returns an error if Selector is empty or contains NUL, if Args is
// outside [0, 6], or if the selector's colon count disagrees with Args.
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

// DelegatePlan describes an Objective-C NSObject subclass realized from Go so
// that Swift or Objective-C code can invoke Go implementations.
//
// Class is the Objective-C class name to register, Protocol is the optional
// Objective-C name of an @objc protocol the class conforms to (registered with
// class_addProtocol so conformsToProtocol succeeds), and Methods lists the
// selectors the class implements.
type DelegatePlan struct {
	Class    string
	Protocol string
	Methods  []Method
}
