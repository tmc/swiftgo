//go:build darwin && arm64

package swiftcall

import (
	"errors"
	"fmt"
)

// Execute validates p and performs the call it describes. fn is the resolved
// symbol address; self is the x20 value (a receiver pointer for a method or
// property, type metadata for an initializer); resultPtr is the x8 value
// written through when the plan's result is indirect; args are the runtime
// argument values, one per p.Args, in source order.
//
// hidden are the values of p.Hidden, in the same order: one type-metadata
// pointer or protocol witness table per placement. They are resolved at run
// time — a metadata pointer comes back from an accessor call — so the plan
// carries their placements and the caller carries their values. Supplying a
// different number of them than the plan places is refused, because the
// alternative is a call made with those registers left at zero.
//
// The plan decides where every value goes: the executor reads the placement
// out of the plan rather than deriving it, so a plan that names a different
// register, a different stack slot, a dropped self or a changed indirect
// result produces a different call. That is exactly what the differential
// exists to catch.
func (p Plan) Execute(fn, self, resultPtr uintptr, args []Arg, hidden ...uintptr) (Result, error) {
	if err := p.Validate(); err != nil {
		return Result{}, err
	}
	if p.Coroutine {
		return Result{}, fmt.Errorf("plan %s: coroutine plan must be started with BeginCoroutine", p.Symbol)
	}
	tk := p.effectiveThrowKind()
	if tk == ThrowTypedIndirect {
		return Result{}, fmt.Errorf("plan %s: indirect typed throw requires ExecuteTypedError with a non-nil error buffer", p.Symbol)
	}
	c := callFrames.Get().(*callArgs)
	defer putCallFrame(c)
	stackBuf, err := populateCallArgs(c, p, fn, self, resultPtr, 0, args, hidden)
	if err != nil {
		return Result{}, err
	}
	do(c, stackBuf)
	res := Result{R1: c.r1, R2: c.r2, R3: c.r3, R4: c.r4, F: c.fr}
	if tk != ThrowNone {
		// The trampoline zeroes x21 before every call and reads it back
		// after every call, so the register is carried whatever the
		// plan says. What the plan decides is whether the value means
		// anything. A non-throwing callee is under no measured
		// obligation to leave x21 alone — preservation was observed for
		// the two callees probed and the general guarantee is
		// unresolved — so reporting the register for a plan that did
		// not declare a throw would hand the caller a number whose
		// provenance is unknown. It is reported only where the callee's
		// own convention says it is an error box or typed-error flag.
		res.Err = c.err
	}
	return res, nil
}

// populateCallArgs fills a zeroed trampoline frame and returns the heap
// spill buffer, if needed, for a validated Plan.
func populateCallArgs(c *callArgs, p Plan, fn, self, resultPtr, errorPtr uintptr, args []Arg, hidden []uintptr) ([]byte, error) {
	if fn == 0 {
		return nil, errors.New("nil Swift target")
	}
	if len(args) != len(p.Args) {
		return nil, fmt.Errorf("plan %s: %d argument values for %d placements",
			p.Symbol, len(args), len(p.Args))
	}
	if len(hidden) != len(p.Hidden) {
		return nil, fmt.Errorf("plan %s: %d hidden values for %d hidden placements",
			p.Symbol, len(hidden), len(p.Hidden))
	}
	c.fn = fn
	if p.Self == SelfPointer || p.Self == SelfMetatype {
		c.self = self
	}
	if p.IndirectResult {
		c.resultPtr = resultPtr
	}
	maxStackEnd := 0
	for _, spec := range p.Args {
		if spec.Stack >= 0 {
			end := spec.Stack*8 + spec.StackByte + spec.stackBytes()
			if end > maxStackEnd {
				maxStackEnd = end
			}
		}
	}
	if p.ErrorSlot != nil && p.ErrorSlot.Stack >= 0 {
		end := p.ErrorSlot.Stack*8 + p.ErrorSlot.StackByte + p.ErrorSlot.stackBytes()
		if end > maxStackEnd {
			maxStackEnd = end
		}
	}
	allocBytes := alignUp(maxStackEnd, 16)
	var stackBuf []byte
	var stack []byte
	if allocBytes > 0 {
		if allocBytes <= len(c.inlineStack) {
			stack = c.inlineStack[:allocBytes]
		} else {
			stackBuf = make([]byte, allocBytes)
			stack = stackBuf
		}
		c.stackBytes = uintptr(allocBytes)
	}
	for i, spec := range p.Args {
		a := args[i]
		if a.Kind != spec.Kind {
			return nil, fmt.Errorf("plan %s argument %d: value kind %d, plan kind %d",
				p.Symbol, i, a.Kind, spec.Kind)
		}
		if a.Width != 0 && int(a.Width) != spec.Width {
			return nil, fmt.Errorf("plan %s argument %d: value width %d, plan width %d",
				p.Symbol, i, a.Width, spec.Width)
		}
		if a.Align != 0 && int(a.Align) != spec.Align {
			return nil, fmt.Errorf("plan %s argument %d: value align %d, plan align %d",
				p.Symbol, i, a.Align, spec.Align)
		}
		words := argWords(a)
		count := spec.Count
		if count == 0 {
			count = 1
		}
		if len(words) < count {
			return nil, fmt.Errorf("plan %s argument %d: value has %d words, plan needs %d",
				p.Symbol, i, len(words), count)
		}
		if spec.InOut && a.Lo == 0 {
			// The word is the address of the caller's storage and
			// the callee dereferences it. A zero there is not a
			// value the callee can interpret; it is a caller that
			// did not supply storage, and refusing is the difference
			// between an error and a fault inside Swift.
			return nil, fmt.Errorf("plan %s argument %d: inout address is nil", p.Symbol, i)
		}
		switch spec.Kind {
		case KindInt, KindFloat:
			if spec.Reg >= 0 {
				if spec.Kind == KindInt {
					for w := 0; w < count; w++ {
						c.a[spec.Reg+w] = words[w]
					}
				} else {
					for w := 0; w < count; w++ {
						c.f[spec.Reg+w][0] = words[w]
					}
				}
			} else {
				offset := spec.Stack*8 + spec.StackByte
				if spec.Width == 8 {
					for w := 0; w < count; w++ {
						putUint64(stack[offset+w*8:], words[w])
					}
				} else {
					// A packed sub-word value occupies only its Width
					// bytes at the planned offset; a multi-word packed
					// value is refused by Validate.
					putValue(stack[offset:], words[0], spec.Width)
				}
			}
		case KindVector:
			if spec.Reg >= 0 {
				c.f[spec.Reg][0], c.f[spec.Reg][1] = a.Lo, a.Hi
			} else {
				offset := spec.Stack*8 + spec.StackByte
				putUint64(stack[offset:], a.Lo)
				putUint64(stack[offset+8:], a.Hi)
			}
		}
	}
	// The hidden words go in last. Validate has already refused any that
	// would land on an explicit argument's register, so the order of these
	// two loops does not decide the outcome.
	for i, spec := range p.Hidden {
		c.a[spec.Reg] = hidden[i]
	}
	if p.ErrorSlot != nil {
		if p.ErrorSlot.Reg >= 0 {
			c.a[p.ErrorSlot.Reg] = errorPtr
		} else {
			offset := p.ErrorSlot.Stack*8 + p.ErrorSlot.StackByte
			putUint64(stack[offset:], errorPtr)
		}
	}
	return stackBuf, nil
}

// argWords returns the words of an aggregate argument in order. The first two
// are Lo and Hi, the third and fourth W3 and W4.
func argWords(a Arg) []uintptr {
	return []uintptr{a.Lo, a.Hi, a.W3, a.W4}
}
