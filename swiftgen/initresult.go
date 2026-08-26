package swiftgen

import (
	"fmt"

	"github.com/tmc/swiftgo/swiftcall"
)

// initResultRegisterLimit is the number of consecutive result registers a
// directly-returned aggregate may occupy. Measured, not assumed: a frozen
// four-Int struct's initializer is declared
//
//	declare swiftcc { i64, i64, i64, i64 } @"$s2m410FrozenFourV1a1b1c1dACSi_S3itcfC"(i64, i64, i64, i64)
//
// and a frozen five-Int struct's is declared
//
//	declare swiftcc void @"$s1m10FrozenFiveV1a1b1c1d1eACSi_S4itcfC"(ptr noalias sret(...), i64, i64, i64, i64, i64)
//
// so the boundary is at four. Both declarations are in
// testdata/initresult/caller-decls.ll and the gate re-reads them.
const initResultRegisterLimit = 4

// initResult answers the result convention of one nominal type's initializer:
// whether the value comes back through the indirect-result register x8, and
// if not, which result registers hold it. A convention this function cannot
// name from measured facts is refused by name rather than guessed.
//
// The discriminator is FROZENNESS, not size. Size cannot decide it, and the
// caller-side declarations in testdata/initresult/caller-decls.ll say so
// directly: a resilient one-Int struct and a frozen one-Int struct are the
// same eight bytes, and
//
//	declare swiftcc i64 @"$s1m9FrozenOneV1aACSi_tcfC"(i64)
//	declare swiftcc void @"$s1m12ResilientOneV1aACSi_tcfC"(ptr noalias sret(%swift.opaque), i64)
//
// are different conventions. A resilient type's layout is not exported, so
// the caller cannot hold the value in registers it cannot size; the callee
// writes it through a caller-owned buffer, at every size — %swift.opaque in
// the declaration is the layout the caller is not allowed to know. A frozen
// type's layout IS exported, so the documented swiftcc aggregate rules apply
// and the value returns directly while it fits initResultRegisterLimit words.
//
// This replaces an earlier categorical rule that read "is it a class": class
// in x0, every non-class indirect. That rule is right for every RESILIENT
// struct and wrong for every frozen one; it was harmless only because the
// sole generated consumer binds resilient types exclusively.
//
// initParams are the Go type spellings of the initializer's parameters, as
// receiverParams produced them.
func initResult(isClass, frozen bool, initParams []string) (plan swiftcall.ResultSpec, indirect bool, refuse string) {
	if isClass {
		// A class initializer returns the object reference in x0. The
		// instance is on the heap and its layout is never returned by
		// value, so frozenness does not enter.
		return swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0}, false, ""
	}
	if !frozen {
		// Resilient: the layout is opaque to the caller at every size,
		// so the callee writes the value through x8.
		return swiftcall.ResultSpec{Kind: swiftcall.ResultNone}, true, ""
	}
	// Frozen. The lowering of the whole struct decides the convention,
	// and this function is not given the struct's stored-field layout —
	// only the initializer's parameters. It therefore admits exactly the
	// population where the two coincide and are measured: an initializer
	// whose every parameter is a plain Int word, which is the shape of
	// the memberwise initializer of an all-Int frozen struct (AccF1..AccF4
	// in the fixture, FrozenOne/FrozenPair/FrozenFour in the IR corpus).
	// Anything else is refused BY NAME. Guessing the word count of a
	// frozen struct from a signature that does not determine it is the
	// same error the categorical rule made, in the other direction.
	if len(initParams) == 0 {
		return swiftcall.ResultSpec{}, false, "frozen struct initializer with no parameters: result lowering unmeasured"
	}
	for _, p := range initParams {
		if p != "int" {
			return swiftcall.ResultSpec{}, false, fmt.Sprintf("frozen struct initializer parameter %s: result lowering is decided by the stored layout, which this signature does not determine", p)
		}
	}
	if len(initParams) > initResultRegisterLimit {
		return swiftcall.ResultSpec{}, false, fmt.Sprintf("frozen struct of %d words exceeds the %d-word direct-return limit", len(initParams), initResultRegisterLimit)
	}
	return swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0, Count: len(initParams)}, false, ""
}
