package swifthashed

import (
	"fmt"
)

// An ElemType is one of the built-in convenience key, element, and value types
// accepted by [NewDictionary] and [NewSet].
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

// String returns the Swift standard library name of e (for example "Swift.Int").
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

// hashable reports whether the type is one the convenience API admits as a
// Dictionary key or a Set element.
func (e ElemType) hashable() bool { return e == Int || e == String }

// A Value is one owned Swift Dictionary or Set: the single word Swift passes
// in a register, together with the metadata that knows how to release it.
//
// The zero Value is not usable. A Value returned by [NewDictionary], [NewSet],
// [DictionaryBuilder.Build], or [SetBuilder.Build] is at +1 and the caller must
// call [Value.Close] on it exactly once.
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

// Word returns the register word Swift passes for the collection, or 0 if v is
// nil or closed. It is borrowed: the Value keeps ownership, and the word is
// only valid until [Value.Close].
func (v *Value) Word() uintptr {
	if v == nil {
		return 0
	}
	return v.word
}

// String returns the Swift type this value has, which is what a refusal or a
// test failure needs to name. It deliberately does not print the contents: a
// Dictionary's iteration order comes from a per-process hash seed, so any
// rendering of the elements would differ run to run.
func (v *Value) String() string {
	if v == nil || v.desc == "" {
		return "swifthashed.Value(zero)"
	}
	return v.desc
}

// Close releases the collection through its own destroy witness. The word is
// a tagged bridge object rather than a plain heap reference, so releasing it
// as an object would be wrong; the witness knows the difference.
//
// Close is idempotent: calling it on a nil, zero, or already-closed Value is a
// no-op and returns nil.
func (v *Value) Close() error {
	if v == nil || v.typ == nil || v.word == 0 {
		return nil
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
