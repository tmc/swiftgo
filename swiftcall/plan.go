package swiftcall

import (
	"encoding/json"
	"errors"
	"fmt"
)

// Ownership is the ownership convention a call applies to one value. The
// roadmap's ownership boundary names borrow, copy, take, destroy, retain,
// and release; the empty value means the value is trivial (an Int, a Bool or
// a Double) and no action applies. B1's accepted set is entirely trivial, so
// every B1 plan carries the empty ownership; later milestones fill these in.
type Ownership string

const (
	// OwnershipNone means no ownership action: the value is trivial.
	OwnershipNone Ownership = ""
	// OwnershipBorrow means the callee borrows the value for the call.
	OwnershipBorrow Ownership = "borrow"
	// OwnershipCopy means a copy is made for the call.
	OwnershipCopy Ownership = "copy"
	// OwnershipTake means ownership transfers to the callee.
	OwnershipTake Ownership = "take"
	// OwnershipDestroy means the value is destroyed after the call.
	OwnershipDestroy Ownership = "destroy"
	// OwnershipRetain means the value is retained before the call.
	OwnershipRetain Ownership = "retain"
	// OwnershipRelease means the value is released after the call.
	OwnershipRelease Ownership = "release"
)

// Cleanup is the action a call takes after the result is read. The empty
// value means no cleanup; B1's accepted set needs none.
type Cleanup string

const (
	// CleanupNone means no cleanup action.
	CleanupNone Cleanup = ""
	// CleanupRelease means the result is released after being read.
	CleanupRelease Cleanup = "release"
	// CleanupDestroy means the result is destroyed after being read.
	CleanupDestroy Cleanup = "destroy"
)

// ResultKind is the register file a call's result returns in.
type ResultKind uint8

const (
	// ResultNone means the call returns nothing (a Void result or a setter).
	ResultNone ResultKind = iota
	// ResultInt means the result returns in a general-purpose register.
	ResultInt
	// ResultFloat means the result returns in a floating-point register.
	ResultFloat
	// ResultVector means the result returns in a vector register.
	ResultVector
)

// ArgSpec is the ABI placement of one argument: its register class, its byte
// width and alignment, and its register or stack location. Exactly one of
// Reg and Stack is set; a placement that names neither is an incomplete plan.
type ArgSpec struct {
	// Kind is the register class: KindInt, KindFloat or KindVector.
	Kind Kind
	// Width is the byte width of the value: 16 for a 128-bit vector, 8 for
	// a word or Double, 4 for a Float or Int32/UInt32, 2 for an Int16/UInt16,
	// 1 for a Bool or Int8/UInt8. A register placement carries the full
	// register with the value in its low Width bits; a stack placement is
	// packed to Width bytes at natural alignment.
	Width int
	// Align is the byte alignment of the value.
	Align int
	// Reg is the first register index (0-7 in the argument register file),
	// or -1 when the value is on the stack. Count consecutive registers of
	// the same file hold a multi-word aggregate.
	Reg int
	// Stack is the stack slot index (0..numStackWords-1), or -1 when the
	// value is in a register. Slot s begins at byte s*8 of the stack area.
	Stack int
	// StackByte is the packed byte offset (0..7) within the Stack slot for
	// a value narrower than a word. The value occupies Width bytes beginning
	// at Stack*8+StackByte. It is 0 for word and vector values.
	StackByte int
	// Count is how many consecutive words of the register file or stack a
	// multi-word value occupies: 2 for a (Int, Int) tuple, 3 for a
	// (Int, Int, Int) tuple. 0 and 1 both mean one word.
	Count int
	// Ownership is the ownership convention for this value.
	Ownership Ownership
	// Cleanup is the cleanup action for this value after the call.
	Cleanup Cleanup
	// InOut marks an argument whose word is the address of the caller's
	// storage rather than the value. The callee reads and writes through
	// it, so the storage must be pinned for the call and read back after
	// it.
	//
	// It is a placement fact, not a decoration: without it a by-value plan
	// and an inout plan of the same pointee serialize identically, and the
	// difference between them is whether the callee dereferences the word.
	// [validateArg] holds it to the measured shape — one whole integer
	// word in an argument register — so a plan that would spill the address
	// to the stack, split it across registers, or put it in the float file
	// is refused rather than executed.
	InOut bool
}

// ResultSpec is the result convention of a call.
type ResultSpec struct {
	// Kind is the register file the result returns in. ResultNone means the
	// call returns nothing.
	Kind ResultKind
	// Reg is the first result register index (0-3 in the result register
	// file), used when Kind is not ResultNone.
	Reg int
	// Count is how many consecutive result words a multi-word result
	// occupies: 2 for a (Int, Int) tuple, 3 for a (Int, Int, Int) tuple.
	// 0 and 1 both mean one word.
	Count int
	// Ownership is the ownership convention on the result.
	Ownership Ownership
	// Cleanup is the cleanup action on the result after it is read.
	Cleanup Cleanup
}

// Plan is a framework-neutral description of one complete Swift call: the
// target symbol, the x20 self assignment, the x8 indirect-result assignment,
// every explicit and hidden argument with its byte width, alignment and
// register or stack location, the result convention, and the ownership and
// cleanup actions. It names no module and no declaration: it is pure ABI.
//
// A plan is complete or it is refused. Every field below has a defined
// meaning; a field that is absent where the call needs it makes the plan
// incomplete, and the executor rejects an incomplete plan before any call.
type Plan struct {
	// Symbol is the mangled symbol the plan calls. It identifies the
	// target for serialization and provenance; the executor is given the
	// resolved address separately.
	Symbol string

	// Self is the x20 assignment: SelfNone means x20 is not written,
	// SelfPointer means x20 carries a receiver pointer, SelfMetatype means
	// it carries type metadata.
	Self SelfKind

	// IndirectResult is true when the result is written through the address
	// in x8 instead of returned in registers.
	IndirectResult bool

	// Args is one placement per explicit argument, in source order.
	Args []ArgSpec

	// Hidden is the metadata, witness and context arguments in ABI order.
	// They follow every explicit argument and continue the same register
	// counter, so their placements and Args' placements are drawn from one
	// register file and must not collide. Each is one integer word; a
	// hidden argument that would spill to the stack is refused rather than
	// guessed at. B1's accepted shapes have none.
	//
	// [Plan.Execute] takes one value per entry. A plan with a populated
	// Hidden and no values is refused: a metadata pointer is resolved at
	// run time, not baked into the plan, so the values cannot come from
	// here.
	Hidden []ArgSpec

	// Result is the result convention. ResultNone means the call returns
	// nothing.
	Result ResultSpec

	// Throws is true when the callee's convention carries an error indicator
	// in x21. When ThrowKind is ThrowNone, Throws: true selects ThrowUntyped
	// (an owned Swift error box pointer in x21). For Swift 6 typed throws,
	// set ThrowKind to ThrowTypedDirect or ThrowTypedIndirect.
	//
	// The trampoline zeroes x21 before every call and reads it back after
	// every call, so this does not switch the carrier on. It decides
	// whether [Plan.Execute] and [Plan.ExecuteTypedError] report the register
	// in [Result.Err]: for a plan that did not declare a throw the value is
	// not an error indicator and is not reported.
	//
	// The zeroing is the caller's job and is unconditional for that reason.
	// Measured: a throwing callee's success path does not write x21 at all
	// at -O and merely restores what it was handed at -Onone, so a caller
	// that skipped the zeroing and left 0xDEADBEEF there reads back
	// 0xDEADBEEF on a successful call and decides the callee threw.
	Throws bool

	// ThrowKind selects the error-return convention. ThrowNone with Throws
	// set behaves as ThrowUntyped for backwards compatibility.
	// ThrowTypedDirect returns the thrown concrete error in R1..R4 with
	// x21 == 1; ThrowTypedIndirect writes the thrown error into the buffer
	// placed at ErrorSlot with x21 == 1.
	ThrowKind ThrowKind

	// ErrorSlot is the placement of the trailing indirect typed-error buffer
	// pointer when ThrowKind is ThrowTypedIndirect. It must be an 8-byte
	// KindInt placement in either an integer register (x0..x7) or an
	// 8-byte-aligned stack slot, and must not collide with Args or Hidden.
	// It must be nil for all other ThrowKind values.
	ErrorSlot *ArgSpec

	// Coroutine is true when the symbol is a Swift yield_once coroutine
	// begin function (_read / _modify, mangled vr/vM/ir/iM).
	//
	// Coroutine plans are started with [Plan.BeginCoroutine] rather than
	// [Plan.Execute]. Register x0 is reserved for the pinned 32-byte
	// coroutine buffer on entry and carries the continuation funclet pointer
	// on return, so no Args or Hidden entry may occupy x0 and ResultInt may
	// not start at Reg 0.
	Coroutine bool
}

// effectiveThrowKind returns the throw convention in effect for p.
func (p Plan) effectiveThrowKind() ThrowKind {
	if p.ThrowKind != ThrowNone {
		return p.ThrowKind
	}
	if p.Throws {
		return ThrowUntyped
	}
	return ThrowNone
}

// Validate rejects an incomplete or inconsistent plan. Every required field
// must be present and every placement must name exactly one register or
// stack slot within the carrier's capacity; a plan that fails here must not
// be executed, because the missing fact would otherwise be guessed.
func (p Plan) Validate() error {
	if p.Symbol == "" {
		return errors.New("plan: no symbol")
	}
	switch p.Self {
	case SelfNone, SelfPointer, SelfMetatype:
	default:
		return fmt.Errorf("plan %s: invalid self kind %d", p.Symbol, p.Self)
	}
	switch p.ThrowKind {
	case ThrowNone, ThrowUntyped, ThrowTypedDirect, ThrowTypedIndirect:
	default:
		return fmt.Errorf("plan %s: invalid throw kind %d", p.Symbol, p.ThrowKind)
	}
	if p.Coroutine {
		if p.IndirectResult {
			return fmt.Errorf("plan %s: coroutine plan cannot have an indirect result", p.Symbol)
		}
		if p.Throws || p.ThrowKind != ThrowNone || p.ErrorSlot != nil {
			return fmt.Errorf("plan %s: coroutine plan cannot throw", p.Symbol)
		}
	}
	extraSlots := 0
	if p.ThrowKind == ThrowTypedIndirect {
		if p.ErrorSlot == nil {
			return fmt.Errorf("plan %s: indirect typed throw requires an ErrorSlot placement", p.Symbol)
		}
		if err := validateArg(p.Symbol, "error slot", 0, *p.ErrorSlot); err != nil {
			return err
		}
		if err := validateErrorSlot(p.Symbol, *p.ErrorSlot); err != nil {
			return err
		}
		extraSlots = 1
	} else if p.ErrorSlot != nil {
		return fmt.Errorf("plan %s: ErrorSlot is only valid for ThrowTypedIndirect", p.Symbol)
	}
	if p.Coroutine {
		extraSlots++
	}
	// The hidden arguments and any implicit coroutine buffer or indirect
	// error slot occupy the same registers and stack area as explicit args,
	// so the bound applies to all of them together.
	if len(p.Args)+len(p.Hidden)+extraSlots > MaxArguments {
		return fmt.Errorf("plan %s: %d arguments and %d hidden arguments exceed the carrier's %d",
			p.Symbol, len(p.Args), len(p.Hidden), MaxArguments)
	}
	for i, a := range p.Args {
		if err := validateArg(p.Symbol, "argument", i, a); err != nil {
			return err
		}
	}
	for i, h := range p.Hidden {
		if err := validateArg(p.Symbol, "hidden argument", i, h); err != nil {
			return err
		}
		if err := validateHidden(p.Symbol, i, h); err != nil {
			return err
		}
	}
	if err := validatePlacements(p); err != nil {
		return err
	}
	switch p.Result.Kind {
	case ResultNone:
		if p.Result.Reg != 0 || p.Result.Count < 0 || p.Result.Count > 1 {
			return fmt.Errorf("plan %s: ResultNone with a register or multi-word result", p.Symbol)
		}
	case ResultInt, ResultFloat, ResultVector:
		if p.IndirectResult {
			return fmt.Errorf("plan %s: indirect result with a register result", p.Symbol)
		}
		if p.Coroutine && p.Result.Kind == ResultInt && p.Result.Reg == 0 {
			return fmt.Errorf("plan %s: coroutine integer result cannot use x0, which holds the resume function", p.Symbol)
		}
		if p.Result.Reg < 0 || p.Result.Reg > 3 {
			return fmt.Errorf("plan %s: result register %d out of range [0, 4)", p.Symbol, p.Result.Reg)
		}
		count := p.Result.Count
		if count == 0 {
			count = 1
		}
		if count < 1 || count > 4 {
			return fmt.Errorf("plan %s: result count %d out of range [1, 4]", p.Symbol, p.Result.Count)
		}
		if p.Result.Kind == ResultVector && count != 1 {
			return fmt.Errorf("plan %s: a vector result occupies one register, not %d", p.Symbol, p.Result.Count)
		}
		if p.Result.Reg+count > 4 {
			return fmt.Errorf("plan %s: result registers %d..%d out of range [0, 4)",
				p.Symbol, p.Result.Reg, p.Result.Reg+count-1)
		}
	default:
		return fmt.Errorf("plan %s: invalid result kind %d", p.Symbol, p.Result.Kind)
	}
	return nil
}

// validateErrorSlot rejects an indirect typed-error slot placement that is not
// a single 8-byte pointer in an integer register or an 8-byte-aligned stack slot.
func validateErrorSlot(symbol string, e ArgSpec) error {
	if e.Kind != KindInt {
		return fmt.Errorf("plan %s error slot: kind %d; an indirect error address travels as an integer pointer",
			symbol, e.Kind)
	}
	if e.Width != 8 || e.Align != 8 {
		return fmt.Errorf("plan %s error slot: width %d align %d; an indirect error address is a whole word",
			symbol, e.Width, e.Align)
	}
	if e.Count > 1 {
		return fmt.Errorf("plan %s error slot: count %d; an indirect error address is one word",
			symbol, e.Count)
	}
	if e.InOut {
		return fmt.Errorf("plan %s error slot: InOut must not be set on ErrorSlot", symbol)
	}
	return nil
}

// validateHidden rejects a hidden-argument shape the carrier cannot deliver. A
// type-metadata pointer and a protocol witness table are each one whole
// integer register: neither the float nor the vector file carries one, no
// hidden argument spans two words, and a hidden word that spilled to the stack
// is a placement nothing here has measured.
func validateHidden(symbol string, i int, h ArgSpec) error {
	if h.InOut {
		return fmt.Errorf("plan %s hidden argument %d: metadata and witness words cannot be inout", symbol, i)
	}
	if h.Kind != KindInt {
		return fmt.Errorf("plan %s hidden argument %d: kind %d; a metadata or witness word travels in an integer register",
			symbol, i, h.Kind)
	}
	if h.Reg < 0 {
		return fmt.Errorf("plan %s hidden argument %d: stack slot %d; a hidden word spilled to the stack is unmeasured",
			symbol, i, h.Stack)
	}
	if h.Count > 1 {
		return fmt.Errorf("plan %s hidden argument %d: %d words; a metadata or witness word is one",
			symbol, i, h.Count)
	}
	if h.Width != 8 {
		return fmt.Errorf("plan %s hidden argument %d: %d-byte width; a metadata or witness word is a whole register",
			symbol, i, h.Width)
	}
	return nil
}

// stackBytes returns the total number of bytes a stacked argument occupies.
func (a ArgSpec) stackBytes() int {
	count := a.Count
	if count == 0 {
		count = 1
	}
	if count > 1 {
		return count * 8
	}
	return a.Width
}

// A placement owner is zero for a free register, positive for an explicit
// argument, and negative for a hidden argument or the coroutine buffer.
type placementOwner int

const coroutineOwner placementOwner = -1

func (owner placementOwner) String() string {
	if owner == coroutineOwner {
		return "the coroutine buffer"
	}
	if owner < 0 {
		return fmt.Sprintf("hidden argument %d", -owner-2)
	}
	return fmt.Sprintf("argument %d", owner-1)
}

// validatePlacements rejects collisions in register assignments (across
// explicit, hidden, coroutine buffer, and indirect error arguments in the
// integer file and across explicit arguments in the float/vector file) and
// overlapping byte ranges in the stack argument area.
func validatePlacements(p Plan) error {
	var intTaken [numIntRegisters]placementOwner
	var floatTaken [numFloatRegisters]placementOwner
	type stackSpan struct {
		start, end int
		who        placementOwner
	}
	var spans []stackSpan

	if p.Coroutine {
		intTaken[0] = coroutineOwner
	}

	for i, a := range p.Args {
		who := placementOwner(i + 1)
		if a.Reg >= 0 {
			count := a.Count
			if count == 0 {
				count = 1
			}
			if a.Kind == KindInt {
				for w := 0; w < count; w++ {
					if prev := intTaken[a.Reg+w]; prev != 0 {
						return fmt.Errorf("plan %s %s: register x%d is already %s's",
							p.Symbol, who, a.Reg+w, prev)
					}
					intTaken[a.Reg+w] = who
				}
			} else {
				for w := 0; w < count; w++ {
					if prev := floatTaken[a.Reg+w]; prev != 0 {
						return fmt.Errorf("plan %s %s: register v%d is already %s's",
							p.Symbol, who, a.Reg+w, prev)
					}
					floatTaken[a.Reg+w] = who
				}
			}
			continue
		}
		start := a.Stack*8 + a.StackByte
		end := start + a.stackBytes()
		for _, prev := range spans {
			if start < prev.end && prev.start < end {
				return fmt.Errorf("plan %s %s: stack bytes %d..%d overlap %s's %d..%d",
					p.Symbol, who, start, end, prev.who, prev.start, prev.end)
			}
		}
		spans = append(spans, stackSpan{start: start, end: end, who: who})
	}
	for i, h := range p.Hidden {
		if prev := intTaken[h.Reg]; prev != 0 {
			return fmt.Errorf("plan %s hidden argument %d: register x%d is already %s's",
				p.Symbol, i, h.Reg, prev)
		}
		intTaken[h.Reg] = -placementOwner(i + 2)
	}
	if p.ErrorSlot != nil {
		e := *p.ErrorSlot
		if e.Reg >= 0 {
			if prev := intTaken[e.Reg]; prev != 0 {
				return fmt.Errorf("plan %s error slot: register x%d is already %s's",
					p.Symbol, e.Reg, prev)
			}
		} else {
			start := e.Stack*8 + e.StackByte
			end := start + e.stackBytes()
			for _, prev := range spans {
				if start < prev.end && prev.start < end {
					return fmt.Errorf("plan %s error slot: stack bytes %d..%d overlap %s's %d..%d",
						p.Symbol, start, end, prev.who, prev.start, prev.end)
				}
			}
		}
	}
	return nil
}

func validateArg(symbol, label string, i int, a ArgSpec) error {
	switch a.Kind {
	case KindInt, KindFloat, KindVector:
	default:
		return fmt.Errorf("plan %s %s %d: invalid kind %d", symbol, label, i, a.Kind)
	}
	if a.Width <= 0 {
		return fmt.Errorf("plan %s %s %d: no byte width", symbol, label, i)
	}
	if a.Align <= 0 {
		return fmt.Errorf("plan %s %s %d: no byte alignment", symbol, label, i)
	}
	if err := validateArgLayout(a.Kind, a.Width, a.Align); err != nil {
		return fmt.Errorf("plan %s %s %d: %w", symbol, label, i, err)
	}
	if (a.Reg >= 0) == (a.Stack >= 0) {
		return fmt.Errorf("plan %s %s %d: must name exactly one of a register or a stack slot", symbol, label, i)
	}
	count := a.Count
	if count == 0 {
		count = 1
	}
	if count < 1 || count > 4 {
		return fmt.Errorf("plan %s %s %d: count %d out of range [1, 4]", symbol, label, i, a.Count)
	}
	if a.Kind == KindVector && count != 1 {
		return fmt.Errorf("plan %s %s %d: a vector occupies one register, not %d", symbol, label, i, a.Count)
	}
	if a.Reg >= 0 {
		if a.Reg > numIntRegisters-count {
			return fmt.Errorf("plan %s %s %d: %d registers starting at %d out of range [0, 8)",
				symbol, label, i, count, a.Reg)
		}
		if a.Kind == KindFloat && a.Reg > numFloatRegisters-count {
			return fmt.Errorf("plan %s %s %d: %d float registers starting at %d out of range [0, 8)",
				symbol, label, i, count, a.Reg)
		}
		if a.StackByte != 0 {
			return fmt.Errorf("plan %s %s %d: a register placement carries no stack byte offset", symbol, label, i)
		}
	}
	if a.Stack >= 0 {
		if a.Stack >= numStackWords {
			return fmt.Errorf("plan %s %s %d: stack slot %d out of range [0, %d)",
				symbol, label, i, a.Stack, numStackWords)
		}
		if a.StackByte < 0 || a.StackByte >= 8 {
			return fmt.Errorf("plan %s %s %d: stack byte offset %d out of range [0, 8)",
				symbol, label, i, a.StackByte)
		}
		if count > 1 && a.Width != 8 {
			return fmt.Errorf("plan %s %s %d: a stacked multi-word value must be word sized", symbol, label, i)
		}
		offset := a.Stack*8 + a.StackByte
		total := a.stackBytes()
		// Every stacked value is packed at its natural alignment within
		// the stack argument area (up to MaxStackBytes), matching
		// Apple's darwin/arm64 ABI for sub-word scalars and 16-byte vectors.
		if offset < 0 || offset+total > MaxStackBytes {
			return fmt.Errorf("plan %s %s %d: stack bytes %d..%d out of range [0, %d)",
				symbol, label, i, offset, offset+total, MaxStackBytes)
		}
		if offset%a.Align != 0 {
			return fmt.Errorf("plan %s %s %d: stack byte offset %d is not %d-aligned",
				symbol, label, i, offset, a.Align)
		}
	}
	switch a.Ownership {
	case OwnershipNone, OwnershipBorrow, OwnershipCopy, OwnershipTake,
		OwnershipDestroy, OwnershipRetain, OwnershipRelease:
	default:
		return fmt.Errorf("plan %s %s %d: invalid ownership %q", symbol, label, i, a.Ownership)
	}
	switch a.Cleanup {
	case CleanupNone, CleanupRelease, CleanupDestroy:
	default:
		return fmt.Errorf("plan %s %s %d: invalid cleanup %q", symbol, label, i, a.Cleanup)
	}
	if a.InOut {
		// The measured shape is one whole pointer in one argument
		// register. Everything outside it is a question no fixture has
		// answered: whether an inout address past x7 spills to the
		// stack as a pointer was not established, an address is not a
		// float, and no inout takes two registers however wide the
		// pointee is.
		if a.Kind != KindInt {
			return fmt.Errorf("plan %s %s %d: inout kind %d; the caller's address travels in an integer register",
				symbol, label, i, a.Kind)
		}
		if a.Width != 8 || a.Align != 8 {
			return fmt.Errorf("plan %s %s %d: inout width %d align %d; the address is a whole word",
				symbol, label, i, a.Width, a.Align)
		}
		if count != 1 {
			return fmt.Errorf("plan %s %s %d: inout count %d; the address is one word",
				symbol, label, i, a.Count)
		}
		if a.Reg < 0 {
			return fmt.Errorf("plan %s %s %d: inout in stack slot %d; an inout address spilled to the stack is unmeasured",
				symbol, label, i, a.Stack)
		}
	}
	return nil
}

// MarshalJSON renders the plan deterministically: struct fields in
// declaration order, slices in order, no map iteration. Two plans built from
// the same declaration serialize to identical bytes, which is the
// regeneration-stability gate's plan half.
func (p Plan) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Symbol         string     `json:"symbol"`
		Self           SelfKind   `json:"self"`
		IndirectResult bool       `json:"indirectResult"`
		Args           []ArgSpec  `json:"args"`
		Hidden         []ArgSpec  `json:"hidden"`
		Result         ResultSpec `json:"result"`
		Throws         bool       `json:"throws"`
		ThrowKind      ThrowKind  `json:"throwKind,omitempty"`
		ErrorSlot      *ArgSpec   `json:"errorSlot,omitempty"`
		Coroutine      bool       `json:"coroutine,omitempty"`
	}{
		Symbol:         p.Symbol,
		Self:           p.Self,
		IndirectResult: p.IndirectResult,
		Args:           p.Args,
		Hidden:         p.Hidden,
		Result:         p.Result,
		Throws:         p.Throws,
		ThrowKind:      p.ThrowKind,
		ErrorSlot:      p.ErrorSlot,
		Coroutine:      p.Coroutine,
	})
}
