//go:build darwin || linux

package swiftopaque

import (
	"errors"
	"fmt"
	"strings"
	"unsafe"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

// descriptorSuffix turns a function's mangled symbol into the symbol of the
// opaque type descriptor that describes its result.
//
// Measured, not read: on four independently compiled declarations of
// swiftfixture — t2bxOpaqueDirect, t2bxOpaqueIndirect, t2bxOpaqueOwned and the
// generic t2bxOrderCode — nm reports the descriptor under the function's own
// symbol with these four bytes appended, in __TEXT,__constg_swiftt, exported.
// A tuple of two opaque results has one descriptor, not two.
const descriptorSuffix = "QOMQ"

// DescriptorSymbol returns the opaque type descriptor's symbol for the Swift
// function named by symbol.
func DescriptorSymbol(symbol string) string { return symbol + descriptorSuffix }

// A Resolver resolves a mangled Swift symbol to its address.
// Both *swiftcall.Image and *swiftruntime.Runtime satisfy it; an image is the
// one to use for a library opened privately, because a descriptor is found by
// dlsym and dlsym searches only what the process loaded globally.
type Resolver interface {
	Symbol(name string) (uintptr, error)
}

// Arguments is the generic argument list shared by a generic Swift call and
// its opaque type descriptor: every type metadata word, followed by every
// protocol witness table word.
//
// In the Swift ABI, all generic metadata arguments precede all witness table
// arguments (for example, in twoParams<A: Q, B: Q>(a, b, x, y), metadata for A
// and B precede the witness tables for A: Q and B: Q). Adding the two kinds
// through [Arguments.AddType] and [Arguments.AddWitness] prevents interleaving;
// [Arguments.Words] returns them in ABI order.
//
// The zero Arguments is an empty list and is ready to use.
type Arguments struct {
	metadata  []uintptr
	witnesses []uintptr
}

// AddType appends one type metadata argument.
func (a *Arguments) AddType(t swiftruntime.Type) error {
	if a == nil {
		return errors.New("swiftopaque: nil Arguments")
	}
	if !t.Valid() {
		return errors.New("swiftopaque: invalid type metadata argument")
	}
	a.metadata = append(a.metadata, t.Pointer())
	return nil
}

// AddWitness appends one witness table argument. The table must be one a
// conformance query returned; a zero address is refused rather than passed on
// to be dereferenced by the callee.
func (a *Arguments) AddWitness(table uintptr) error {
	if a == nil {
		return errors.New("swiftopaque: nil Arguments")
	}
	if table == 0 {
		return errors.New("swiftopaque: nil witness table argument")
	}
	a.witnesses = append(a.witnesses, table)
	return nil
}

// Words returns the arguments in ABI order: all metadata, then all witness
// tables.
func (a *Arguments) Words() []uintptr {
	if a == nil {
		return nil
	}
	words := make([]uintptr, 0, len(a.metadata)+len(a.witnesses))
	words = append(words, a.metadata...)
	words = append(words, a.witnesses...)
	return words
}

// callArguments is the integer argument list of one call: every formal
// argument in declaration order, then the hidden words.
//
// The hidden words trail. Measured on a protocol-extension method returning
// "some Q" with three Int formals: the formals land in x0, x1 and x2, Self's
// metadata in x3 and its witness table in x4, with the indirect result in x8
// and self in x20. Leading them instead shifts every formal by the number of
// hidden words, which for an all-integer signature is a wrong number rather
// than a fault.
func callArguments(formals []swiftcall.Arg, hidden []uintptr) []swiftcall.Arg {
	args := make([]swiftcall.Arg, 0, len(formals)+len(hidden))
	args = append(args, formals...)
	for _, w := range hidden {
		args = append(args, swiftcall.Int(w))
	}
	return args
}

// Call invokes a Swift function whose result is an ordinary value, placing the
// formal arguments followed by args's hidden generic words in ABI order, and
// returns the raw result registers.
//
// This allows calling a generic Swift function that accepts a value recovered
// from an opaque descriptor using the [Arguments] returned by
// [Value.Arguments].
func Call(fn uintptr, args *Arguments, formals ...swiftcall.Arg) (swiftcall.Result, error) {
	if fn == 0 {
		return swiftcall.Result{}, errors.New("swiftopaque: nil function")
	}
	return swiftcall.Invoke(fn, 0, 0, callArguments(formals, args.Words()))
}

// A Function is one Swift function with an opaque result, together with the
// descriptor that names the underlying type.
//
// The zero value is not usable; call [Open].
type Function struct {
	rt         *swiftruntime.Runtime
	symbol     string
	entry      uintptr
	descriptor uintptr
	results    int
}

// Open resolves the function symbol and the opaque type descriptor beside it.
// results is how many opaque results the signature declares: one for "some P",
// two for "(some P, some P)".
//
// The count is not decoration. The descriptor's argument list is the underlying
// types followed by the conformances, and swift_getOpaqueTypeMetadata neither
// bounds-checks the index nor type-checks what it returns: asking a
// single-result descriptor for index 1 hands back a witness table as though it
// were metadata, with no error. Stating the count here is what makes that index
// unreachable rather than merely discouraged.
func Open(rt *swiftruntime.Runtime, res Resolver, symbol string, results int) (*Function, error) {
	if rt == nil {
		return nil, errors.New("swiftopaque: nil runtime")
	}
	if res == nil {
		return nil, errors.New("swiftopaque: nil resolver")
	}
	if symbol == "" {
		return nil, errors.New("swiftopaque: empty symbol")
	}
	if strings.IndexByte(symbol, 0) >= 0 {
		return nil, fmt.Errorf("swiftopaque: symbol %q contains NUL byte", symbol)
	}
	if results < 1 {
		return nil, fmt.Errorf("swiftopaque: %s declares %d opaque results", symbol, results)
	}
	if strings.HasSuffix(symbol, descriptorSuffix) {
		return nil, fmt.Errorf("swiftopaque: %s is a descriptor symbol, not a function symbol", symbol)
	}
	entry, err := res.Symbol(symbol)
	if err != nil {
		return nil, fmt.Errorf("swiftopaque: resolve %s: %w", symbol, err)
	}
	if entry == 0 {
		return nil, fmt.Errorf("swiftopaque: resolve %s: zero symbol address", symbol)
	}
	descriptor, err := res.Symbol(DescriptorSymbol(symbol))
	if err != nil {
		return nil, fmt.Errorf("swiftopaque: resolve opaque type descriptor for %s: %w", symbol, err)
	}
	if descriptor == 0 {
		return nil, fmt.Errorf("swiftopaque: resolve opaque type descriptor for %s: zero descriptor address", symbol)
	}
	return &Function{rt: rt, symbol: symbol, entry: entry, descriptor: descriptor, results: results}, nil
}

// Underlying returns the concrete metadata of the index'th opaque result, read
// from the descriptor. args supplies the generic arguments of the enclosing
// function and may be nil or empty for a non-generic function.
//
// Functions with identical surface signatures (such as "(Swift.Int) -> some P")
// can have completely different underlying types — small trivial structs, large
// non-inline structs, or reference-holding types — so the descriptor is the
// sole authority for the return buffer's layout and value witnesses.
func (f *Function) Underlying(args *Arguments, index int) (swiftruntime.Type, error) {
	if f == nil {
		return swiftruntime.Type{}, errors.New("swiftopaque: nil Function")
	}
	if f.rt == nil || f.descriptor == 0 {
		return swiftruntime.Type{}, errors.New("swiftopaque: uninitialized Function")
	}
	if index < 0 || index >= f.results {
		return swiftruntime.Type{}, fmt.Errorf("swiftopaque: %s declares %d opaque results; index %d names a conformance entry rather than a type",
			f.symbol, f.results, index)
	}
	typ, err := f.rt.OpaqueType(f.descriptor, args.Words(), uintptr(index))
	if err != nil {
		return swiftruntime.Type{}, fmt.Errorf("swiftopaque: underlying type of %s: %w", f.symbol, err)
	}
	return typ, nil
}

// Call runs the function and returns the opaque value it produced, which the
// caller owns and must destroy with [Value.Destroy].
//
// The result is written through the indirect-result register into a buffer
// sized and aligned from the underlying type's value witness table, regardless
// of the underlying type's size or module resilience.
//
// Functions declaring more than one opaque result are rejected by Call.
func (f *Function) Call(args *Arguments, formals ...swiftcall.Arg) (*Value, error) {
	v, err := f.New(args)
	if err != nil {
		return nil, err
	}
	if f.entry == 0 {
		v.mv.Discard()
		v.mv = nil
		return nil, errors.New("swiftopaque: uninitialized Function")
	}
	if _, err := swiftcall.Invoke(f.entry, 0, uintptr(v.Pointer()), callArguments(formals, args.Words())); err != nil {
		v.mv.Discard()
		v.mv = nil
		return nil, fmt.Errorf("swiftopaque: call %s: %w", f.symbol, err)
	}
	v.SetInitialized()
	return v, nil
}

// New recovers the underlying type and allocates uninitialized storage of it,
// sized and aligned by that type's value witness table.
//
// Nothing has written a value into the storage yet, so it is not a value:
// destroying it would run the witness over zeroes. Whatever fills it — a call
// executed through a [swiftcall.Plan] with the storage as its indirect result,
// which is what a generated package does — calls [Value.SetInitialized]
// afterwards.
func (f *Function) New(args *Arguments) (*Value, error) {
	if f == nil {
		return nil, errors.New("swiftopaque: nil Function")
	}
	if f.rt == nil || f.descriptor == 0 {
		return nil, errors.New("swiftopaque: uninitialized Function")
	}
	if f.results != 1 {
		return nil, fmt.Errorf("swiftopaque: %s returns %d opaque results; only a single opaque result is measured",
			f.symbol, f.results)
	}
	typ, err := f.Underlying(args, 0)
	if err != nil {
		return nil, err
	}
	mv, err := swiftruntime.NewManagedValue(typ)
	if err != nil {
		return nil, fmt.Errorf("swiftopaque: allocate result of %s: %w", f.symbol, err)
	}
	return &Value{typ: typ, mv: mv}, nil
}

// A Value is one owned opaque result: the pinned buffer Swift wrote into,
// paired with the underlying concrete [swiftruntime.Type] recovered from the
// descriptor.
//
// An opaque result arrives at +1 and may hold retained references. Call
// [Value.Destroy] exactly once when finished so the underlying type's destroy
// witness runs and the pinned buffer is released.
type Value struct {
	typ swiftruntime.Type
	mv  *swiftruntime.ManagedValue
}

// Type is the underlying type's metadata, as recovered from the descriptor.
func (v *Value) Type() swiftruntime.Type {
	if v == nil {
		return swiftruntime.Type{}
	}
	return v.typ
}

// Pointer is the address of the value. It is what a parameter of generic or
// opaque type travels as, and it is valid until the value is destroyed.
func (v *Value) Pointer() unsafe.Pointer {
	if v == nil || v.mv == nil {
		return nil
	}
	return v.mv.Pointer()
}

// SetInitialized records that a value has been written into the storage, so
// that Destroy runs the underlying type's destroy witness over it.
func (v *Value) SetInitialized() {
	if v != nil && v.mv != nil {
		v.mv.SetInitialized()
	}
}

// Arguments returns the hidden words for a call that takes this value as its
// generic parameter: the underlying type's metadata and its witness table for
// p, in the order [Arguments] fixes.
func (v *Value) Arguments(p swiftruntime.Protocol) (*Arguments, error) {
	if v == nil || v.mv == nil || v.mv.Pointer() == nil {
		return nil, errors.New("swiftopaque: destroyed or zero value")
	}
	if !p.Valid() {
		return nil, errors.New("swiftopaque: invalid protocol")
	}
	table, ok := v.typ.Conformance(p)
	if !ok {
		return nil, fmt.Errorf("swiftopaque: %s does not conform to %s", v.typ.Name(), p.Symbol())
	}
	args := new(Arguments)
	if err := args.AddType(v.typ); err != nil {
		return nil, err
	}
	if err := args.AddWitness(table); err != nil {
		return nil, err
	}
	return args, nil
}

// Destroy runs the underlying type's destroy witness over the value and
// releases its buffer. It must be called exactly once, and is a no-op for a
// value already destroyed.
func (v *Value) Destroy() error {
	if v == nil || v.mv == nil {
		return nil
	}
	err := v.mv.Destroy()
	v.mv = nil
	if err != nil {
		return fmt.Errorf("swiftopaque: destroy: %w", err)
	}
	return nil
}
