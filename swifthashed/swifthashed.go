// Package swifthashed builds Swift's hashed collections, Dictionary and Set,
// from Go values.
//
// A Dictionary and a Set each travel as one integer word holding a bridge
// object, so a binding that passes one has nothing to lay out; what it needs
// is a way to produce the word in the first place. [NewDictionary] and
// [NewSet] call the standard library's literal initializers to do that, and
// [Value.Close] releases what they return.
//
// The element types are the ones the engine has measured: [Int], [Double] and
// [String]. A key or element must be Int or String, because Double is not the
// engine's measured Hashable key. [NewURLResourceKeySet] separately builds
// Foundation resource-key sets from their raw String names.
//
// Construction is darwin/arm64 only. Everything here reports an error on other
// platforms rather than returning a word Swift did not make.
package swifthashed

import (
	"errors"
	"fmt"
)

// An ElemType is one of the measured key, element and value types.
type ElemType int

const (
	Int ElemType = iota
	Double
	String
)

// mangled is the type's mangled-name fragment, the spelling the runtime's
// metadata lookup takes.
func (e ElemType) mangled() string {
	switch e {
	case Int:
		return "Si"
	case Double:
		return "Sd"
	case String:
		return "SS"
	}
	return ""
}

func (e ElemType) String() string {
	switch e {
	case Int:
		return "Swift.Int"
	case Double:
		return "Swift.Double"
	case String:
		return "Swift.String"
	}
	return fmt.Sprintf("ElemType(%d)", int(e))
}

// words is how many words the type occupies inside a tuple element or an array
// element. A String is two: the count-and-flags word and the object word.
func (e ElemType) words() int {
	if e == String {
		return 2
	}
	return 1
}

// hashable reports whether the type is one the engine has measured as a
// Dictionary key or a Set element.
func (e ElemType) hashable() bool { return e == Int || e == String }

// A Value is one owned Swift Dictionary, Set, or measured optional Set: the single word Swift passes
// in a register, together with the metadata that knows how to release it.
//
// The zero Value is not usable. A Value returned by [NewDictionary] or
// [NewSet] is at +1 and the caller must [Value.Close] it exactly once.
// [NewOptionalURLResourceKeySet] has the same ownership contract, including none.
type Value struct {
	word uintptr
	typ  releaser
	desc string
}

// releaser destroys one value of a Swift type. It exists so the portable part
// of this package does not name swiftruntime.Type, which only the darwin build
// resolves.
type releaser interface {
	destroy(word *uintptr) error
}

// Word returns the register word Swift passes for the collection. It is
// borrowed: the Value keeps ownership, and the word is only valid until Close.
func (v Value) Word() uintptr { return v.word }

// String returns the Swift type this value has, which is what a refusal or a
// test failure needs to name. It deliberately does not print the contents: a
// Dictionary's iteration order comes from a per-process hash seed, so any
// rendering of the elements would differ run to run.
func (v Value) String() string {
	if v.desc == "" {
		return "swifthashed.Value(zero)"
	}
	return v.desc
}

// Close releases the collection through its own destroy witness. The word is
// a tagged bridge object rather than a plain heap reference, so releasing it
// as an object would be wrong; the witness knows the difference.
func (v *Value) Close() error {
	if v.typ == nil {
		return errors.New("swifthashed: close of a zero Value")
	}
	word := v.word
	err := v.typ.destroy(&word)
	v.word, v.typ = 0, nil
	return err
}

// errDuplicateKey reports keys the Dictionary literal initializer would trap
// on. Measured: Dictionary.init(dictionaryLiteral:) calls fatalError with
// "Dictionary literal contains duplicate keys", which kills the process, so
// the duplicate is refused here instead.
func errDuplicateKey(i int) error {
	return fmt.Errorf("swifthashed: key %d repeats an earlier key; the Dictionary literal initializer traps on that", i)
}
