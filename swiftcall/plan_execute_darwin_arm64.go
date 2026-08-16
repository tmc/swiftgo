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
	if fn == 0 {
		return Result{}, errors.New("nil Swift target")
	}
	if len(args) != len(p.Args) {
		return Result{}, fmt.Errorf("plan %s: %d argument values for %d placements",
			p.Symbol, len(args), len(p.Args))
	}
	if len(hidden) != len(p.Hidden) {
		return Result{}, fmt.Errorf("plan %s: %d hidden values for %d hidden placements",
			p.Symbol, len(hidden), len(p.Hidden))
	}
	c := &callArgs{fn: fn}
	if p.Self == SelfPointer || p.Self == SelfMetatype {
		c.self = self
	}
	if p.IndirectResult {
		c.resultPtr = resultPtr
	}
	for i, spec := range p.Args {
		a := args[i]
		if a.Kind != spec.Kind {
			return Result{}, fmt.Errorf("plan %s argument %d: value kind %d, plan kind %d",
				p.Symbol, i, a.Kind, spec.Kind)
		}
		words := argWords(a)
		count := spec.Count
		if count == 0 {
			count = 1
		}
		if len(words) < count {
			return Result{}, fmt.Errorf("plan %s argument %d: value has %d words, plan needs %d",
				p.Symbol, i, len(words), count)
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
						putUint64(c.stack[offset+w*8:], words[w])
					}
				} else {
					// A packed sub-word value occupies only its Width
					// bytes at the planned offset; a multi-word packed
					// value is refused by Validate.
					putValue(c.stack[offset:], words[0], spec.Width)
				}
			}
		case KindVector:
			if spec.Reg < 0 {
				return Result{}, fmt.Errorf("plan %s argument %d: a vector cannot be stacked", p.Symbol, i)
			}
			c.f[spec.Reg][0], c.f[spec.Reg][1] = a.Lo, a.Hi
		}
	}
	// The hidden words go in last. Validate has already refused any that
	// would land on an explicit argument's register, so the order of these
	// two loops does not decide the outcome.
	for i, spec := range p.Hidden {
		c.a[spec.Reg] = hidden[i]
	}
	do(c)
	return Result{R1: c.r1, R2: c.r2, R3: c.r3, R4: c.r4, F: c.fr, Err: c.err}, nil
}

// argWords returns the words of an aggregate argument in order. The first two
// are Lo and Hi, the third and fourth W3 and W4.
func argWords(a Arg) []uintptr {
	return []uintptr{a.Lo, a.Hi, a.W3, a.W4}
}
