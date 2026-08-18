package swiftgen

import (
	"fmt"

	"github.com/tmc/swiftgo/swiftinterface"
)

// The ownership modifier on a parameter, and why a binding may not ignore it.
//
// It carries two independent facts.
//
// It moves the SYMBOL. Measured against the compiler on a resilient module,
// one declaration per row, read with nm -gU:
//
//	ownPlain(_ v: OwnRes)                 $s5v1own8ownPlainySiAA6OwnResVF
//	ownBorrowing(_ v: borrowing OwnRes)   $s5v1own12ownBorrowingySiAA6OwnResVF
//	ownShared(_ v: __shared OwnRes)       $s5v1own9ownSharedySiAA6OwnResVhF
//	ownOwned(_ v: __owned OwnRes)         $s5v1own8ownOwnedySiAA6OwnResVnF
//	ownConsuming(_ v: consuming OwnRes)   $s5v1own12ownConsumingySiAA6OwnResVnF
//
// So the four spellings do not group the way the convention does: borrowing
// carries nothing, __shared carries h. swiftmangle.ownershipMarker is where
// that table lives, and TestV1OwnershipMarkerAgainstTheCompiler gates it.
//
// It moves the OWNERSHIP. Read out of SIL for the same declarations with
// swiftc -emit-sil -O -enable-library-evolution: a plain parameter, and a
// borrowing one, is $@convention(thin) (@in_guaranteed T) -> …; __owned and
// consuming are (@in T) -> …. For a loadable type the same split reads
// (@guaranteed String) against (@owned String) — ownSharedStr and ownPlainStr
// are both @guaranteed, so __shared on a String moves the SYMBOL and nothing
// else, which is exactly the shape of Foundation.URL's fileURLWithPath
// initializer. The two conventions differ in WHO DESTROYS: for
// @in_guaranteed the caller allocates, initializes and destroys and the callee
// only borrows, and for @in the CALLEE destroys. Measured by running a deinit
// that counts: with @in_guaranteed the count moves when the caller destroys
// and not at the call, and with @in it moves at the call and the caller must
// not destroy again.
//
// Storage ownership and value ownership are separate even so: for @in the
// caller still allocates and still frees the memory. consuming moves the
// value's destroy to the callee; it moves neither the allocation nor the free.
//
// This package models @in_guaranteed only. A resilient aggregate argument is
// storage its receiver wrapper owns and destroys on Close, which is exactly
// the caller-destroys half of @in_guaranteed and exactly wrong for @in: the
// callee would have destroyed the value already and the wrapper's own destroy
// would be a second one. A double destroy is measured to present as a crash
// and never as a count — the deinit counter never reaches 2, because the object
// is already gone — so no gate could see the mistake after the fact. It is
// refused before the fact instead, by name.

// paramOwnershipReason reports why a parameter's ownership modifier makes the
// declaration unbindable, or "" when it does not.
func paramOwnershipReason(i int, p swiftinterface.Param) string {
	switch p.Ownership {
	case "__owned", "consuming":
		return fmt.Sprintf("parameter %d is spelled %s, which is @in rather than @in_guaranteed: "+
			"the CALLEE destroys the value, and this package passes a resilient aggregate as storage its "+
			"wrapper destroys on Close, so binding it would destroy the value twice. A double destroy is "+
			"measured to present as a crash and never as a count, so it is refused here rather than gated later",
			i, p.Ownership)
	case "", "borrowing", "__shared":
		return ""
	default:
		return fmt.Sprintf("parameter %d is spelled %s, an ownership modifier whose convention and mangling were not measured", i, p.Ownership)
	}
}
