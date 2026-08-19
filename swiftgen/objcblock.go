package swiftgen

import (
	"bytes"
	"fmt"
	"sort"
	"strings"

	"github.com/tmc/swiftgo/swiftinterface"
)

// D2b-2: the Objective-C block route through the generator.
//
// A block parameter is not a Swift closure and is not lowered like one. A
// thick Swift closure travels in two registers, a function pointer and a
// context; a block travels in ONE, and the context it carries is inside the
// object, at offset 32, where the block's own invoke slot reads it. That is
// the whole reason this is a separate shape rather than a third kind of
// escaping closure: passing a block as two words would put a context word in
// the register the callee reads as the next argument.
//
// The object itself is fabricated by swiftobjc, which is where the lifetime
// contract lives. What this file decides is which declarations reach it.
//
// internal/objcblock is deliberately NOT promoted to carry this. That package
// measures the runtime's behaviour on a block Go does not own -- the PROMOTION
// shape, without BLOCK_NEEDS_FREE, whose copy helper the runtime enters and
// whose duplicate Go never sees. It is a record of what the runtime does, and
// exporting it would export measurement scaffolding as an API. The tier needs
// the other shape, the heap-resident one with an owner and a revocable
// registry, and it lives in swiftobjc beside the selector plan because both
// are the Objective-C adjunct the roadmap's section 4 names. The two agree on
// the layout, and swiftobjc re-derives it from a compiler-emitted block rather
// than importing internal/objcblock's constants, so a divergence is caught in
// both places rather than shared between them.

// objcBlockOwned reports whether a declaration takes the Objective-C block
// route rather than keeping the classifier's refusal.
//
// It is a SHAPE rule and not a name list, which is the precedent D2b-1 set:
// the route admits every declaration whose block parameter is the one this
// slice measured, and the count of identities that gains is whatever the rule
// admits rather than whatever a goal predicted. A declaration whose block is
// some other shape keeps the classifier's answer word for word, because
// nothing here has measured it and a more specific refusal would be a claim
// about a mechanism that was not built.
//
// The classifier's verdict is not overridden so much as answered. It says "a
// block must be fabricated with its descriptor", which was true of this
// generator until this slice and is now the description of what happens.
func objcBlockOwned(d *swiftinterface.Decl) bool {
	if d.Verdict != swiftinterface.VerdictCallbackBlock || d.Kind != swiftinterface.KindFunc {
		return false
	}
	for _, p := range d.Params {
		if _, ok := blockShape(p.Type); ok {
			return true
		}
	}
	return false
}

// blockShapes are the distinct block shapes a package uses, in a stable order:
// one generated Block type per Objective-C block type.
func blockShapes(res *Result) []shape {
	var out []shape
	seen := make(map[string]bool)
	for _, bind := range res.Bound {
		for _, s := range bind.ParamShapes {
			if s.kind == shapeBlock && !seen[s.goType] {
				seen[s.goType] = true
				out = append(out, s)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].goType < out[j].goType })
	return out
}

// packageUsesBlock reports whether any binding takes an Objective-C block, and
// so needs the swiftobjc import and the generated block type.
func packageUsesBlock(res *Result) bool { return len(blockShapes(res)) > 0 }

// packageUsesCallbackValue reports whether the package issues any value with a
// lifetime the handle has to revoke: an escaping closure, a block, or both.
// They share the handle's callback list and its Close, because the rule is the
// same for either -- a value the callee may hold past the call it was given in
// ends when the handle that issued it ends.
func packageUsesCallbackValue(res *Result) bool {
	return packageUsesEscaping(res) || packageUsesBlock(res) || packageUsesDelegate(res)
}

// blockTypeName is the generated type's name without the pointer.
func blockTypeName(s shape) string { return strings.TrimPrefix(s.goType, "*") }

// emitBlockTypes writes the generated Objective-C block types: one per block
// type the package's bindings take.
//
// The type is a value with a lifetime, for the reason an escaping callback is
// one: the object is reference-counted by the Objective-C runtime and a callee
// that copies it holds it past the call. What differs from the closure tier is
// who does the counting. A Swift closure context is a heap object this project
// allocates and whose destroy hook it installs; a block is an object the
// Objective-C runtime retains with _Block_copy, releases with _Block_release,
// and frees itself, and the only notice Go gets is the dispose helper in the
// descriptor.
func (g *Generator) emitBlockTypes(b *bytes.Buffer, pkg string, res *Result) {
	shapes := blockShapes(res)
	if len(shapes) == 0 {
		return
	}
	b.WriteString("// ErrBlockRevoked is what an Objective-C block reports after it was\n")
	b.WriteString("// revoked: by its own Close, or by the Close of the handle that issued\n")
	b.WriteString("// it. A revoked block is refused, not undefined -- an invocation that\n")
	b.WriteString("// arrives afterwards runs no Go func and answers zero -- and the block\n")
	b.WriteString("// OBJECT may still exist, because a callee that copied it holds a\n")
	b.WriteString("// reference the handle cannot take back.\n")
	fmt.Fprintf(b, "var ErrBlockRevoked = fmt.Errorf(%q, swiftobjc.ErrBlockRevoked)\n\n",
		pkg+": block invoked after it was revoked: %w")

	for _, s := range shapes {
		name := blockTypeName(s)
		fmt.Fprintf(b, "// A %s is a Go %s lent to Objective-C as a capturing\n", name, s.callbackFunc)
		fmt.Fprintf(b, "// %s block. The block object is fabricated by swiftobjc: it carries\n", s.swift)
		b.WriteString("// _NSConcreteMallocBlock as its isa, declares BLOCK_NEEDS_FREE so that\n")
		b.WriteString("// _Block_copy is a retain in place rather than a promotion, and holds a\n")
		b.WriteString("// registry token in the capture word its own invoke slot reads.\n")
		b.WriteString("//\n")
		b.WriteString("// It belongs to the handle that created it, no other handle may pass\n")
		b.WriteString("// it, and it ends at Close. Close gives up this package's one\n")
		b.WriteString("// reference; a callee that retained the block keeps the object alive\n")
		b.WriteString("// past that, and an invocation in that window is revoked rather than a\n")
		b.WriteString("// use after free.\n")
		b.WriteString("//\n")
		b.WriteString("// The zero value is not usable; call [Handle.New" + name + "].\n")
		fmt.Fprintf(b, "type %s struct {\n", name)
		b.WriteString("\tblk    *swiftobjc.IntBlock\n\tlib    *Handle\n\tgen    uint64\n\tclosed bool\n}\n\n")

		fmt.Fprintf(b, "// New%s lends fn to Objective-C as a capturing %s block. The\n", name, s.swift)
		b.WriteString("// caller owns the result and owes it a Close; until then a callee may\n")
		b.WriteString("// copy the block, store it, and invoke it long after the call that was\n")
		b.WriteString("// handed it returned, including from a thread this program did not\n")
		b.WriteString("// create.\n")
		fmt.Fprintf(b, "func (lib *Handle) New%s(fn %s) (*%s, error) {\n", name, s.callbackFunc, name)
		b.WriteString("\tif err := lib.check(); err != nil {\n\t\treturn nil, err\n\t}\n")
		b.WriteString("\tif fn == nil {\n")
		fmt.Fprintf(b, "\t\treturn nil, fmt.Errorf(%q)\n", pkg+": New"+name+": nil func")
		b.WriteString("\t}\n")
		b.WriteString("\tgen := lib.gen\n")
		// The lent func checks the generation itself: the runtime may
		// invoke the block at any time, including after the handle closed.
		b.WriteString("\tblk, err := swiftobjc.LendIntBlock(func(v int) int {\n")
		b.WriteString("\t\tif lib.gen == 0 || lib.gen != gen {\n\t\t\treturn 0\n\t\t}\n")
		b.WriteString("\t\treturn fn(v)\n\t})\n")
		b.WriteString("\tif err != nil {\n")
		fmt.Fprintf(b, "\t\treturn nil, fmt.Errorf(%q, err)\n", pkg+": New"+name+": %w")
		b.WriteString("\t}\n")
		fmt.Fprintf(b, "\tc := &%s{blk: blk, lib: lib, gen: gen}\n", name)
		b.WriteString("\tlib.callbacks = append(lib.callbacks, c)\n\treturn c, nil\n}\n\n")

		b.WriteString("// Close revokes the block and gives up this package's one reference to\n")
		b.WriteString("// the block object. A callee may still hold one, in which case the\n")
		b.WriteString("// object outlives Close. Close is idempotent.\n")
		fmt.Fprintf(b, "func (c *%s) Close() error {\n", name)
		b.WriteString("\tif c == nil || c.closed {\n\t\treturn nil\n\t}\n")
		b.WriteString("\tc.closed = true\n\tc.blk.Close()\n\treturn nil\n}\n\n")

		b.WriteString("// Err reports the first failure this block contained: a panic in the\n")
		b.WriteString("// lent func, [ErrBlockRevoked] from an invocation that arrived after it\n")
		b.WriteString("// was revoked, or the promotion a block whose literal lost\n")
		b.WriteString("// BLOCK_NEEDS_FREE suffers. Objective-C is told none of them -- an\n")
		b.WriteString("// invocation answers zero -- so this is where the caller finds out.\n")
		fmt.Fprintf(b, "func (c *%s) Err() error {\n", name)
		b.WriteString("\tif c == nil {\n\t\treturn nil\n\t}\n")
		b.WriteString("\terr := c.blk.Err()\n\tif err == nil {\n\t\treturn nil\n\t}\n")
		b.WriteString("\tif errors.Is(err, swiftobjc.ErrBlockRevoked) {\n\t\treturn ErrBlockRevoked\n\t}\n")
		fmt.Fprintf(b, "\treturn fmt.Errorf(%q, err)\n}\n\n", pkg+": block: %w")

		b.WriteString("// Disposed reports whether the Objective-C runtime has freed the block\n")
		b.WriteString("// object: whether every reference to it, this package's and every one a\n")
		b.WriteString("// callee made, is gone. It is false between a Close and a callee's last\n")
		b.WriteString("// release.\n")
		fmt.Fprintf(b, "func (c *%s) Disposed() bool {\n", name)
		b.WriteString("\tif c == nil || c.blk == nil {\n\t\treturn false\n\t}\n\treturn c.blk.Disposed()\n}\n\n")

		b.WriteString("// use is the one rule, applied to a block about to be passed to a call:\n")
		b.WriteString("// it must be this handle's, of this generation, and not closed.\n")
		fmt.Fprintf(b, "func (c *%s) use(lib *Handle) error {\n", name)
		b.WriteString("\tif c == nil || c.blk == nil {\n")
		fmt.Fprintf(b, "\t\treturn fmt.Errorf(%q, swiftcall.ErrClosed)\n", "nil block: %w")
		b.WriteString("\t}\n")
		b.WriteString("\tif c.lib != lib {\n\t\treturn swiftcall.ErrForeignHandle\n\t}\n")
		b.WriteString("\tif c.closed || lib.gen == 0 || lib.gen != c.gen {\n\t\treturn ErrBlockRevoked\n\t}\n")
		// A block object a callee over-released is gone while this value
		// still looks open. Passing it on would hand Swift a null block
		// pointer, and Swift's first act is to read the invoke slot
		// through it.
		b.WriteString("\tif c.blk.Disposed() {\n\t\treturn ErrBlockRevoked\n\t}\n")
		b.WriteString("\treturn nil\n}\n\n")
	}
}
