package swiftbind

import (
	"cmp"
	"errors"
	"fmt"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/tmc/swiftgo"
	"github.com/tmc/swiftgo/internal/machoexport"
	"github.com/tmc/swiftgo/swiftasync"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

// builtinTypeMangled maps standard-library Swift scalar, String, Void, and raw
// pointer type names to their canonical Swift mangled type names for direct
// resolution via Library.TypeByMangledName.
var builtinTypeMangled = map[string]string{
	"Swift.Int":                     "Si",
	"Swift.UInt":                    "Su",
	"Swift.Int8":                    "s4Int8V",
	"Swift.UInt8":                   "s5UInt8V",
	"Swift.Int16":                   "s5Int16V",
	"Swift.UInt16":                  "s6UInt16V",
	"Swift.Int32":                   "s5Int32V",
	"Swift.UInt32":                  "s6UInt32V",
	"Swift.Int64":                   "s5Int64V",
	"Swift.UInt64":                  "s6UInt64V",
	"Swift.Bool":                    "Sb",
	"Swift.Float":                   "Sf",
	"Swift.Double":                  "Sd",
	"Swift.String":                  "SS",
	"Swift.Void":                    "yt",
	"()":                            "yt",
	"Swift.UnsafeRawPointer":        "SV",
	"Swift.UnsafeMutableRawPointer": "Sv",
	"Swift.OpaquePointer":           "s13OpaquePointerV",
}

// Binder inspects exported Swift symbols in a [*swiftgo.Library] and binds
// ABI-unambiguous Swift functions to Go callables.
//
// The zero value of Binder is not usable; construct one with [New].
// All methods on Binder are safe for concurrent use.
type Binder struct {
	lib  *swiftgo.Library
	path string
	img  machoexport.Image

	mu          sync.Mutex
	indexed     bool
	all         []parsedSymbol
	byQual      map[string][]parsedSymbol
	byUnqual    map[string][]parsedSymbol
	byMangled   map[string]uintptr
	prefixCache map[string][]parsedSymbol
}

// New returns a [Binder] backed by lib.
//
// New validates that lib is open, has a non-empty image path and runtime, and
// locates the loaded Mach-O image in dyld while the current working directory
// still matches any relative library path. Export-trie scanning and demangling
// are performed lazily on the first lookup and cached for the lifetime of the
// Binder. If lib is subsequently closed, operations on the Binder and any bound
// functions fail with [swiftgo.ErrClosed].
func New(lib *swiftgo.Library) (*Binder, error) {
	if lib == nil || lib.Closed() {
		return nil, swiftgo.ErrClosed
	}
	rt, err := lib.Runtime()
	if err != nil {
		return nil, err
	}
	if rt == nil {
		return nil, swiftgo.ErrClosed
	}
	path := lib.Path()
	if path == "" {
		return nil, errors.New("swiftbind: library has empty image path")
	}
	img, err := machoexport.FindImage(path)
	if err != nil {
		return nil, fmt.Errorf("swiftbind: locate loaded image %q: %w", path, err)
	}
	return &Binder{
		lib:  lib,
		path: path,
		img:  img,
	}, nil
}

func (b *Binder) checkOpen() error {
	if b == nil || b.lib == nil || b.lib.Closed() {
		return swiftgo.ErrClosed
	}
	return nil
}

func (b *Binder) ensureIndexed() error {
	if err := b.checkOpen(); err != nil {
		return err
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	if err := b.checkOpen(); err != nil {
		return err
	}
	if b.indexed {
		return nil
	}

	rt, err := b.lib.Runtime()
	if err != nil {
		return err
	}
	exports, err := b.img.ReadExports("_$s")
	if err != nil {
		return fmt.Errorf("swiftbind: read exports for %q: %w", b.path, err)
	}

	all := make([]parsedSymbol, 0, len(exports))
	byMangled := make(map[string]uintptr, len(exports))
	for _, exp := range exports {
		demangled, err := rt.Demangle(exp.Name)
		if err != nil {
			demangled = ""
		}
		ps := parseDemangledSymbol(exp.Name, demangled)
		addr := exp.Address
		if addr == 0 && (exp.Reexport || exp.StubAndResolver) {
			if resolved, rerr := b.lib.Resolve(exp.Name); rerr == nil {
				addr = resolved
			}
		}
		ps.Symbol.Address = addr
		if addr != 0 {
			byMangled[exp.Name] = addr
		}
		all = append(all, ps)
	}

	slices.SortFunc(all, func(a, b parsedSymbol) int {
		return cmp.Compare(a.Symbol.Mangled, b.Symbol.Mangled)
	})

	byQual := make(map[string][]parsedSymbol, len(all))
	byUnqual := make(map[string][]parsedSymbol, len(all))
	for _, ps := range all {
		name := ps.Symbol.Name
		if name == "" {
			continue
		}
		byQual[name] = append(byQual[name], ps)
		if ps.Symbol.Module != "" {
			if unqual, ok := strings.CutPrefix(name, ps.Symbol.Module+"."); ok && unqual != "" {
				byUnqual[unqual] = append(byUnqual[unqual], ps)
			}
		}
	}

	if err := b.checkOpen(); err != nil {
		return err
	}
	b.all = all
	b.byQual = byQual
	b.byUnqual = byUnqual
	b.byMangled = byMangled
	b.indexed = true
	return nil
}

func (b *Binder) parseExportsLocked(exports []machoexport.Export) ([]parsedSymbol, error) {
	rt, err := b.lib.Runtime()
	if err != nil {
		return nil, err
	}
	if b.byMangled == nil {
		b.byMangled = make(map[string]uintptr, len(exports))
	}
	all := make([]parsedSymbol, 0, len(exports))
	for _, exp := range exports {
		demangled, err := rt.Demangle(exp.Name)
		if err != nil {
			demangled = ""
		}
		ps := parseDemangledSymbol(exp.Name, demangled)
		addr := exp.Address
		if addr == 0 && (exp.Reexport || exp.StubAndResolver) {
			if resolved, rerr := b.lib.Resolve(exp.Name); rerr == nil {
				addr = resolved
			}
		}
		ps.Symbol.Address = addr
		if addr != 0 {
			b.byMangled[exp.Name] = addr
		}
		all = append(all, ps)
	}
	slices.SortFunc(all, func(a, b parsedSymbol) int {
		return cmp.Compare(a.Symbol.Mangled, b.Symbol.Mangled)
	})
	return all, nil
}

func (b *Binder) lookupPrefix(name, prefix string) ([]parsedSymbol, error) {
	if err := b.checkOpen(); err != nil {
		return nil, err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.checkOpen(); err != nil {
		return nil, err
	}
	if b.indexed {
		return nil, nil
	}
	entries, ok := b.prefixCache[prefix]
	if !ok {
		exports, err := b.img.ReadExports(prefix)
		if err != nil {
			return nil, fmt.Errorf("swiftbind: read exports(%q) for %q: %w", prefix, b.path, err)
		}
		entries, err = b.parseExportsLocked(exports)
		if err != nil {
			return nil, err
		}
		if err := b.checkOpen(); err != nil {
			return nil, err
		}
		if b.prefixCache == nil {
			b.prefixCache = make(map[string][]parsedSymbol)
		}
		b.prefixCache[prefix] = entries
	}
	var matches []parsedSymbol
	for _, ps := range entries {
		if ps.Symbol.Name == name {
			matches = append(matches, ps)
		}
	}
	return matches, nil
}

func (b *Binder) lookupParsed(name string) ([]parsedSymbol, error) {
	if err := b.checkOpen(); err != nil {
		return nil, err
	}
	if name == "" {
		return nil, fmt.Errorf("%w: empty symbol name", ErrNotFound)
	}
	// Fast prefix-scoped trie lookup for module-qualified names before
	// scanning the full "_$s" export table.
	if prefix, ok := machoexport.SwiftSymbolPrefix(name); ok {
		matches, err := b.lookupPrefix(name, prefix)
		if err != nil {
			return nil, err
		}
		if len(matches) > 0 {
			return matches, nil
		}
	}
	if err := b.ensureIndexed(); err != nil {
		return nil, err
	}
	if cands := b.byQual[name]; len(cands) > 0 {
		return cands, nil
	}
	if cands := b.byUnqual[name]; len(cands) > 0 {
		return cands, nil
	}
	return nil, fmt.Errorf("%w: %q", ErrNotFound, name)
}

// Symbols returns exported Swift symbols in the image whose qualified [Symbol.Name]
// starts with prefix, or all exported Swift symbols when prefix is empty.
// The returned slice is a fresh copy sorted by [Symbol.Mangled].
func (b *Binder) Symbols(prefix string) ([]Symbol, error) {
	if err := b.ensureIndexed(); err != nil {
		return nil, err
	}
	if err := b.checkOpen(); err != nil {
		return nil, err
	}

	var out []Symbol
	if prefix == "" {
		out = make([]Symbol, len(b.all))
		for i, ps := range b.all {
			out[i] = ps.Symbol
		}
		return out, nil
	}
	for _, ps := range b.all {
		if strings.HasPrefix(ps.Symbol.Name, prefix) {
			out = append(out, ps.Symbol)
		}
	}
	return out, nil
}

// Lookup returns all exported Swift symbols matching name.
//
// Name may be module-qualified (such as "MyModule.add(_:_:)") or unqualified
// (such as "add(_:_:)"). If no symbols match, Lookup returns an error wrapping
// [ErrNotFound].
func (b *Binder) Lookup(name string) ([]Symbol, error) {
	cands, err := b.lookupParsed(name)
	if err != nil {
		return nil, err
	}
	if err := b.checkOpen(); err != nil {
		return nil, err
	}
	out := make([]Symbol, len(cands))
	for i, ps := range cands {
		out[i] = ps.Symbol
	}
	return out, nil
}

// Type resolves the runtime metadata for an exported concrete Swift type by
// human name (for example "MyModule.Point" or "Swift.Int").
//
// Builtin standard-library scalar, String, Void, and raw pointer types resolve
// directly through the library's runtime; user and framework nominal types
// resolve via their exported metadata accessor (...Ma). If multiple metadata
// accessors match an unqualified name, Type returns an error wrapping
// [ErrAmbiguous]. If none match, Type returns an error wrapping [ErrNotFound].
func (b *Binder) Type(name string) (swiftruntime.Type, error) {
	if err := b.checkOpen(); err != nil {
		return swiftruntime.Type{}, err
	}
	if name == "" {
		return swiftruntime.Type{}, fmt.Errorf("swiftbind: type %q: %w", name, ErrNotFound)
	}
	if mangled, ok := builtinTypeMangled[name]; ok {
		return b.lib.TypeByMangledName(mangled)
	}

	cands, err := b.lookupParsed(name)
	if err != nil {
		return swiftruntime.Type{}, fmt.Errorf("swiftbind: type %q: %w", name, err)
	}
	var accessors []parsedSymbol
	for _, ps := range cands {
		if ps.Symbol.Kind == SymbolTypeMetadataAccessor {
			accessors = append(accessors, ps)
		}
	}
	if len(accessors) == 0 {
		return swiftruntime.Type{}, fmt.Errorf("swiftbind: type %q: %w", name, ErrNotFound)
	}
	if len(accessors) > 1 {
		return swiftruntime.Type{}, fmt.Errorf("swiftbind: type %q matches multiple metadata accessors (%s): %w", name, joinMangled(accessors), ErrAmbiguous)
	}
	accMangled := accessors[0].Symbol.Mangled
	if err := b.verifyNonGenericNominal(name, accMangled); err != nil {
		return swiftruntime.Type{}, err
	}
	return b.lib.TypeByAccessor(accMangled)
}

const (
	// contextDescriptorFlagIsGeneric is Swift ABI ContextDescriptorFlags::isGeneric (bit 7).
	contextDescriptorFlagIsGeneric uint32 = 0x80
	// maxContextDescriptorDepth caps Parent descriptor chain traversal.
	maxContextDescriptorDepth = 64
)

// verifyNonGenericNominal resolves the nominal type descriptor (...Mn) paired
// with a metadata accessor (...Ma) and refuses generic types or types nested
// inside a generic context before TypeByAccessor calls the accessor with zero
// generic arguments.
func (b *Binder) verifyNonGenericNominal(name, accessorMangled string) error {
	mnSym, ok := strings.CutSuffix(accessorMangled, "Ma")
	if !ok {
		return fmt.Errorf("%w: type %q metadata accessor %q has unexpected suffix", ErrUnsupportedSignature, name, accessorMangled)
	}
	mnSym += "Mn"

	b.mu.Lock()
	mnAddr := b.byMangled[mnSym]
	b.mu.Unlock()
	if mnAddr == 0 {
		if resolved, err := b.lib.Resolve(mnSym); err == nil {
			mnAddr = resolved
		}
	}
	if mnAddr == 0 {
		return fmt.Errorf("%w: type %q has no exported nominal descriptor %s to prove it is non-generic (%s)", ErrUnsupportedSignature, name, mnSym, unsupportedGuidance)
	}
	if err := b.checkOpen(); err != nil {
		return err
	}
	isGeneric, err := contextDescriptorIsGeneric(mnAddr)
	if err != nil {
		return fmt.Errorf("%w: type %q nominal descriptor %s: %v", ErrUnsupportedSignature, name, mnSym, err)
	}
	if isGeneric {
		return fmt.Errorf("%w: type %q is generic or nested in a generic context; instantiate it with swiftruntime.Runtime.InstantiateGeneric or github.com/tmc/swiftgen", ErrUnsupportedSignature, name)
	}
	return nil
}

// contextDescriptorIsGeneric walks a Swift TargetContextDescriptor and its
// Parent chain (RelativeIndirectablePointer at offset +4), reporting true if
// any context along the chain has ContextDescriptorFlags::isGeneric (0x80) set.
func contextDescriptorIsGeneric(descAddr uintptr) (bool, error) {
	cur := descAddr
	for depth := 0; depth < maxContextDescriptorDepth; depth++ {
		if cur == 0 {
			return false, nil
		}
		flags := *(*uint32)(uintptrToUnsafePointer(cur))
		if flags&contextDescriptorFlagIsGeneric != 0 {
			return true, nil
		}
		fieldAddr := cur + 4
		rel := *(*int32)(uintptrToUnsafePointer(fieldAddr))
		if rel == 0 {
			return false, nil
		}
		indirect := (rel & 1) != 0
		offset := int64(rel &^ 1)
		target := uintptr(int64(fieldAddr) + offset)
		if indirect {
			if target == 0 {
				return false, errors.New("nil indirect parent context descriptor")
			}
			cur = *(*uintptr)(uintptrToUnsafePointer(target))
		} else {
			cur = target
		}
	}
	return false, errors.New("context descriptor parent chain exceeded depth limit")
}

// Protocol resolves an exported Swift protocol descriptor (...Mp) by human
// name (for example "MyModule.Drawable").
//
// If multiple protocol descriptors match an unqualified name, Protocol returns
// an error wrapping [ErrAmbiguous]. If none match, Protocol returns an error
// wrapping [ErrNotFound].
func (b *Binder) Protocol(name string) (swiftruntime.Protocol, error) {
	if err := b.checkOpen(); err != nil {
		return swiftruntime.Protocol{}, err
	}
	if name == "" {
		return swiftruntime.Protocol{}, fmt.Errorf("swiftbind: protocol %q: %w", name, ErrNotFound)
	}

	cands, err := b.lookupParsed(name)
	if err != nil {
		return swiftruntime.Protocol{}, fmt.Errorf("swiftbind: protocol %q: %w", name, err)
	}
	var protos []parsedSymbol
	for _, ps := range cands {
		if ps.Symbol.Kind == SymbolProtocolDescriptor {
			protos = append(protos, ps)
		}
	}
	if len(protos) == 0 {
		return swiftruntime.Protocol{}, fmt.Errorf("swiftbind: protocol %q: %w", name, ErrNotFound)
	}
	if len(protos) > 1 {
		return swiftruntime.Protocol{}, fmt.Errorf("swiftbind: protocol %q matches multiple protocol descriptors (%s): %w", name, joinMangled(protos), ErrAmbiguous)
	}

	addr := protos[0].Symbol.Address
	if addr == 0 {
		resolved, err := b.lib.Resolve(protos[0].Symbol.Mangled)
		if err != nil {
			return swiftruntime.Protocol{}, fmt.Errorf("swiftbind: resolve protocol %q (%s): %w", name, protos[0].Symbol.Mangled, err)
		}
		addr = resolved
	}
	if err := b.checkOpen(); err != nil {
		return swiftruntime.Protocol{}, err
	}
	return swiftruntime.ProtocolFromPointer(addr), nil
}

// Plan resolves name and derives a validated synchronous [swiftcall.Plan]
// matching fnType (a Go func [reflect.Type]).
//
// Overloaded Swift functions with the same name are disambiguated
// automatically by fnType. Callers needing zero-allocation dispatch can pass
// the returned plan to [swiftgo.Library.Bind] and invoke
// [swiftgo.BoundPlan.Execute] directly.
func (b *Binder) Plan(name string, fnType reflect.Type) (swiftcall.Plan, error) {
	plan, _, _, err := b.planSync(name, fnType)
	return plan, err
}

func (b *Binder) planSync(name string, fnType reflect.Type) (swiftcall.Plan, *funcSignature, loweredMeta, error) {
	if err := b.checkOpen(); err != nil {
		return swiftcall.Plan{}, nil, loweredMeta{}, err
	}
	goShape, err := validateGoFuncType(fnType)
	if err != nil {
		return swiftcall.Plan{}, nil, loweredMeta{}, err
	}
	if goShape.Async {
		return swiftcall.Plan{}, nil, loweredMeta{}, fmt.Errorf("%w: %s", ErrUnsupportedSignature, asyncUnsupportedGuidance)
	}

	cands, err := b.lookupParsed(name)
	if err != nil {
		return swiftcall.Plan{}, nil, loweredMeta{}, err
	}
	if err := b.checkOpen(); err != nil {
		return swiftcall.Plan{}, nil, loweredMeta{}, err
	}

	type syncMatch struct {
		plan    swiftcall.Plan
		sig     *funcSignature
		meta    loweredMeta
		mangled string
	}
	var (
		matched     []syncMatch
		unsupported []error
		available   []string
		hasAsync    bool
	)
	for _, ps := range cands {
		if ps.Symbol.Kind == SymbolAsyncFunc {
			hasAsync = true
		}
		plan, sig, meta, lerr := matchAndLowerSyncWithResolver(ps, fnType, runtime.GOARCH, b.resolveDynamicNominal)
		if lerr == nil {
			matched = append(matched, syncMatch{plan: plan, sig: sig, meta: meta, mangled: ps.Symbol.Mangled})
			continue
		}
		if errors.Is(lerr, ErrUnsupportedSignature) {
			unsupported = append(unsupported, lerr)
			continue
		}
		if errors.Is(lerr, errSignatureMismatch) && ps.Symbol.Kind == SymbolFunc && ps.Symbol.Demangled != "" {
			available = append(available, ps.Symbol.Demangled)
		}
	}

	switch len(matched) {
	case 1:
		return matched[0].plan, matched[0].sig, matched[0].meta, nil
	case 0:
		if len(available) > 0 {
			return swiftcall.Plan{}, nil, loweredMeta{}, fmt.Errorf("%w: %q has no overload matching %v (available: %s)", ErrNotFound, name, fnType, strings.Join(available, "; "))
		}
		if len(unsupported) > 0 {
			return swiftcall.Plan{}, nil, loweredMeta{}, unsupported[0]
		}
		if hasAsync {
			return swiftcall.Plan{}, nil, loweredMeta{}, fmt.Errorf("%w: %q: %s", ErrUnsupportedSignature, name, asyncUnsupportedGuidance)
		}
		return swiftcall.Plan{}, nil, loweredMeta{}, fmt.Errorf("%w: %q has no synchronous function matching %v", ErrNotFound, name, fnType)
	default:
		mangled := make([]string, len(matched))
		for i, m := range matched {
			mangled[i] = m.mangled
		}
		return swiftcall.Plan{}, nil, loweredMeta{}, fmt.Errorf("%w: %q matches multiple synchronous functions for %v (%s)", ErrAmbiguous, name, fnType, strings.Join(mangled, ", "))
	}
}

// AsyncPlan always fails closed with [ErrUnsupportedSignature] for open
// binders and valid function types.
//
// Swift 6.2+ SE-0461 (nonisolated(nonsending)) prepends a hidden two-word
// isolated (any Actor)? parameter in x0, x1 while emitting identical ...YaFTu
// mangling, AsyncFunctionPointer layout, and swift_demangle text to @concurrent
// async functions. Because the calling convention is not provable from binary
// exports alone, swiftbind refuses async binding; use [Binder.Symbols] or
// [Binder.Lookup] to discover [SymbolAsyncFunc] entries and construct an
// explicit [swiftasync.Plan] or generate bindings with
// https://github.com/tmc/swiftgen.
func (b *Binder) AsyncPlan(name string, fnType reflect.Type) (swiftasync.Plan, error) {
	if err := b.checkOpen(); err != nil {
		return swiftasync.Plan{}, err
	}
	if _, err := validateGoFuncType(fnType); err != nil {
		return swiftasync.Plan{}, err
	}
	return swiftasync.Plan{}, fmt.Errorf("%w: %q: %s", ErrUnsupportedSignature, name, asyncUnsupportedGuidance)
}

// Bind resolves name, derives and validates the calling plan matching the Go
// function type at fnPtr, and assigns a callable wrapper into *fnPtr.
//
// fnPtr must be a non-nil pointer to a Go func variable (such as &add);
// otherwise Bind returns an error wrapping [ErrInvalidTarget].
//
// If the underlying [*swiftgo.Library] is later closed, calling a bound
// function with a trailing error return returns [swiftgo.ErrClosed], while
// calling a bound function without a trailing error return panics with
// [swiftgo.ErrClosed]. Passing nil for a non-optional Swift pointer parameter
// fails with [ErrNilPointer] under the same return-or-panic convention.
func (b *Binder) Bind(name string, fnPtr any) error {
	if err := b.checkOpen(); err != nil {
		return err
	}
	if fnPtr == nil {
		return fmt.Errorf("%w: got nil", ErrInvalidTarget)
	}
	rv := reflect.ValueOf(fnPtr)
	if rv.Kind() != reflect.Pointer || rv.IsNil() || rv.Elem().Kind() != reflect.Func {
		return fmt.Errorf("%w: got %T", ErrInvalidTarget, fnPtr)
	}
	fnType := rv.Elem().Type()

	goShape, err := validateGoFuncType(fnType)
	if err != nil {
		return err
	}

	if goShape.Async {
		return fmt.Errorf("%w: %q: %s", ErrUnsupportedSignature, name, asyncUnsupportedGuidance)
	}

	plan, sig, meta, err := b.planSync(name, fnType)
	if err != nil {
		return err
	}
	bp, err := b.lib.Bind(plan)
	if err != nil {
		return err
	}
	if meta.paramNominals == nil && meta.resNominal.kind == nominalNone && bindSyncFastPath(bp, fnPtr) {
		return nil
	}
	rv.Elem().Set(makeSyncFuncWithNominals(b.lib, bp, goShape, fnType, sig, false, resolvedNominal{}, meta))
	return nil
}

// Bind is a convenience shorthand for [New] followed by [Binder.Bind].
// Callers binding multiple functions from the same library should construct
// one [Binder] with [New] to reuse its cached export index.
func Bind(lib *swiftgo.Library, name string, fnPtr any) error {
	b, err := New(lib)
	if err != nil {
		return err
	}
	return b.Bind(name, fnPtr)
}

func joinMangled(syms []parsedSymbol) string {
	names := make([]string, len(syms))
	for i, ps := range syms {
		names[i] = ps.Symbol.Mangled
	}
	return strings.Join(names, ", ")
}
