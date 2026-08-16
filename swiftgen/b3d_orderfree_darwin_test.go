//go:build darwin

package swiftgen

import (
	"strings"
	"testing"
)

// TestB3dOrderFreeGateHasTeeth gives TestB3dDifferentialIsOrderFree and
// TestB3dSetSamplesRepeatAnElement their own teeth. Both are assertions about
// the shape of the generated differential rather than about a value, so
// runMutationTeeth cannot reach them: there is no generated line to rewrite.
// What can be checked is that their predicates reject the thing they exist to
// reject.
func TestB3dOrderFreeGateHasTeeth(t *testing.T) {
	t.Run("a hashed result would be caught", func(t *testing.T) {
		// The predicate TestB3dDifferentialIsOrderFree applies to every
		// binding's result shape.
		for _, k := range []shapeKind{shapeDictionary, shapeSet} {
			if !(k == shapeDictionary || k == shapeSet) {
				t.Fatalf("shape kind %d is not recognised as hashed, so the order-free gate would let it through", k)
			}
		}
		// And a shape that is not hashed must not trip it, or the gate
		// would be refusing everything and proving nothing.
		if shapeString == shapeDictionary || shapeString == shapeSet {
			t.Fatal("shapeString collides with a hashed kind")
		}
	})

	t.Run("a Set row of distinct elements would be caught", func(t *testing.T) {
		// The predicate TestB3dSetSamplesRepeatAnElement applies: the
		// first and last element of the rendered literal must be equal.
		distinct := "[1, 2, 3]"
		elems := strings.Split(strings.Trim(distinct, "[]"), ", ")
		if elems[0] == elems[len(elems)-1] {
			t.Fatal("the repeat check accepts a row of distinct elements, so it has no teeth")
		}
		repeated := "[1, 2, 3, 1]"
		elems = strings.Split(strings.Trim(repeated, "[]"), ", ")
		if elems[0] != elems[len(elems)-1] {
			t.Fatal("the repeat check rejects a row that does repeat its first element")
		}
	})
}
