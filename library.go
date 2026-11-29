package swiftgo

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/tmc/swiftgo/swiftarray"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

// Sentinel errors reported by the root facade handle and value lifecycle.
var (
	// ErrClosed reports that a [Library], [BoundPlan], or [Value] is nil, zero,
	// or has been closed (including when its owning [Library] has been closed).
	ErrClosed = swiftcall.ErrClosed

	// ErrForeignLibrary reports that a [Value] created by one [Library] was
	// passed to an operation on a [Library] outside its runtime domain.
	ErrForeignLibrary = swiftcall.ErrForeignHandle

	// ErrNotInitialized reports that an uninitialized
	// [*swiftruntime.ManagedValue] was passed to [Library.Adopt] or inspected
	// before initialization.
	ErrNotInitialized = errors.New("swiftgo: value not initialized")

	// ErrInitFailed reports that a failable Swift initializer (init?) returned nil.
	ErrInitFailed = errors.New("swiftgo: initializer returned nil")

	// ErrAmbiguousSymbol reports that an unmangled Swift symbol name matched
	// multiple exported symbols in a [Library]. Pass the full demangled
	// signature or mangled symbol name to disambiguate.
	ErrAmbiguousSymbol = errors.New("swiftgo: ambiguous symbol name")

	// ErrUnavailable reports that the running macOS host is older than the
	// minimum OS version required by an operation or [Library].
	ErrUnavailable = swiftcall.ErrUnavailable
)

// MacOSAtLeast reports whether the running macOS host version (cached via
// sync.Once from kern.osproductversion) is at least major.minor.0.
func MacOSAtLeast(major, minor int) bool {
	return swiftcall.MacOSAtLeast(major, minor)
}

var (
	nextGeneration atomic.Uint64

	sharedRTMu sync.Mutex
	sharedRT   *swiftruntime.Runtime
)

func getSharedRuntime() (*swiftruntime.Runtime, error) {
	sharedRTMu.Lock()
	defer sharedRTMu.Unlock()
	if sharedRT != nil {
		return sharedRT, nil
	}
	rt, err := swiftruntime.Open()
	if err != nil {
		return nil, fmt.Errorf("swiftgo: open runtime: %w", err)
	}
	sharedRT = rt
	return sharedRT, nil
}

type companionSpec struct {
	path    string
	name    string
	bytes   []byte
	isBytes bool
}

type openConfig struct {
	minMacOS    string
	hasMinMacOS bool
	rt          *swiftruntime.Runtime
	autoClose   bool
	isolated    bool
	companions  []companionSpec
}

type loadedImage struct {
	path string
	img  *swiftcall.Image
}

// Option configures [Open].
type Option func(*openConfig)

// WithMinimumMacOS requires the running host to be at least version (for
// example "15.0" or "26.0") before opening the library. The check runs via
// [swiftcall.RequireMacOS] before any dynamic library is loaded.
func WithMinimumMacOS(version string) Option {
	return func(c *openConfig) {
		c.minMacOS = version
		c.hasMinMacOS = true
	}
}

// WithRuntime configures [Open] to use rt instead of the process-wide shared
// [*swiftruntime.Runtime]. A nil rt selects the shared runtime. The Library
// does not close a caller-supplied runtime when [Library.Close] is called.
func WithRuntime(rt *swiftruntime.Runtime) Option {
	return func(c *openConfig) {
		c.rt = rt
	}
}

// WithIsolatedDomain prevents the opened library from exchanging values with
// other libraries, even when they use the same [swiftruntime.Runtime].
func WithIsolatedDomain() Option {
	return func(c *openConfig) {
		c.isolated = true
	}
}

// WithAutoClose enables an optional [runtime.AddCleanup] safety net on every
// [Value] created, adopted, or cloned from the opened [Library]. If a [Value]
// becomes unreachable without an explicit [Value.Close] or [Value.Discard], the
// Go garbage collector runs its Swift destroy witness and unpins its storage.
//
// Explicit [Value.Close] and [Value.Discard] cancel the registered cleanup
// immediately; deterministic [Value.Close] remains the recommended default.
func WithAutoClose() Option {
	return func(c *openConfig) {
		c.autoClose = true
	}
}

// WithCompanionImage attaches an additional Swift dynamic library (such as a
// generated ABI companion shim) to the opened [Library]. Symbols resolved
// through the [Library] are searched across the primary image first and then
// each companion image in option order, while sharing one [Library] ownership
// domain so [Value] handles cross primary and companion calls without
// [ErrForeignLibrary].
//
// WithCompanionImage may be passed multiple times. An empty path is rejected
// by [Open].
func WithCompanionImage(path string) Option {
	return func(c *openConfig) {
		c.companions = append(c.companions, companionSpec{path: path})
	}
}

// A Library is an opened Swift dynamic library handle with per-handle symbol
// and type metadata caches and generation-checked lifecycle tracking.
//
// The zero value is closed and not usable; obtain one from [Open]. Its methods
// are safe for concurrent use.
type Library struct {
	path      string
	images    []loadedImage
	rt        *swiftruntime.Runtime
	autoClose bool
	isolated  bool

	// gen is a unique non-zero generation while the handle is open, and 0 once
	// Close has run. BoundPlans and Values snapshot gen at creation and check
	// it atomically before entering Swift.
	gen atomic.Uint64

	mu            sync.RWMutex
	syms          map[string]uintptr
	types         map[string]swiftruntime.Type
	accessors     map[string]swiftruntime.Type
	arrayBuilders map[string]*swiftarray.Builder
	enumCaseTags  map[string]uint32
	planCache     map[string]*BoundPlan

	exportMu    sync.Mutex
	exportIndex *symbolIndex
}

// Open loads the Swift dynamic library at path and returns an independent
// [Library] handle. By default, handles using the same runtime can use each
// other's values while both handles are open. Use [WithIsolatedDomain] to
// limit a handle to its own values.
//
// Open performs all loading explicitly; importing package swiftgo loads
// nothing. If [WithMinimumMacOS] is provided, the host version check runs
// before opening path or the Swift runtime.
func Open(path string, opts ...Option) (*Library, error) {
	if path == "" {
		return nil, errors.New("swiftgo: empty library path")
	}
	var cfg openConfig
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	for _, comp := range cfg.companions {
		if comp.isBytes {
			if len(comp.bytes) == 0 {
				return nil, errEmptyCompanionBytes
			}
		} else if comp.path == "" {
			return nil, errors.New("swiftgo: empty companion image path")
		}
	}
	if cfg.hasMinMacOS {
		if err := swiftcall.RequireMacOS(cfg.minMacOS); err != nil {
			return nil, fmt.Errorf("swiftgo: %w", err)
		}
	}
	img, err := swiftcall.Open(path)
	if err != nil {
		return nil, fmt.Errorf("swiftgo: %w", err)
	}
	images := make([]loadedImage, 0, 1+len(cfg.companions))
	images = append(images, loadedImage{path: path, img: img})
	for _, comp := range cfg.companions {
		cp := comp.path
		if comp.isBytes {
			cp, err = materializeCompanionBytes(comp.name, comp.bytes)
			if err != nil {
				return nil, err
			}
		}
		if hasLoadedImage(images, cp) {
			continue
		}
		cimg, err := swiftcall.Open(cp)
		if err != nil {
			return nil, fmt.Errorf("swiftgo: companion image %s: %w", cp, err)
		}
		images = append(images, loadedImage{path: cp, img: cimg})
	}
	rt := cfg.rt
	if rt == nil {
		rt, err = getSharedRuntime()
		if err != nil {
			return nil, err
		}
	}
	l := &Library{
		path:          path,
		images:        images,
		rt:            rt,
		autoClose:     cfg.autoClose,
		isolated:      cfg.isolated,
		syms:          make(map[string]uintptr),
		types:         make(map[string]swiftruntime.Type),
		accessors:     make(map[string]swiftruntime.Type),
		arrayBuilders: make(map[string]*swiftarray.Builder),
		enumCaseTags:  make(map[string]uint32),
	}
	l.gen.Store(nextGeneration.Add(1))
	return l, nil
}

func (l *Library) activeGen() uint64 {
	if l == nil {
		return 0
	}
	return l.gen.Load()
}

func (l *Library) sharesDomain(other *Library) bool {
	if l == nil || other == nil {
		return false
	}
	return l == other || (l.rt != nil && l.rt == other.rt && !l.isolated && !other.isolated)
}

// Close marks l closed and clears its per-handle caches.
//
// Close is idempotent and safe to call on a nil or zero Library. Once closed,
// every subsequent operation on l, on any [BoundPlan] bound to l, and on any
// [Value] owned by l fails with [ErrClosed] before entering Swift. Close does
// not unload the underlying Mach-O image or close the shared
// [*swiftruntime.Runtime], so calling [Value.Close] on existing values after
// l.Close still safely runs their destroy witnesses and unpins their storage.
func (l *Library) Close() error {
	if l == nil {
		return nil
	}
	if l.gen.Swap(0) == 0 {
		return nil
	}
	l.mu.Lock()
	l.syms = nil
	l.types = nil
	l.accessors = nil
	l.arrayBuilders = nil
	l.enumCaseTags = nil
	l.planCache = nil
	l.mu.Unlock()

	l.exportMu.Lock()
	l.exportIndex = nil
	l.exportMu.Unlock()
	return nil
}

// Closed reports whether l is nil, zero, or has been closed.
func (l *Library) Closed() bool {
	return l.activeGen() == 0
}

// Path returns the library path passed to [Open], or "" for a nil or zero
// Library.
func (l *Library) Path() string {
	if l == nil {
		return ""
	}
	return l.path
}

// Runtime returns the [*swiftruntime.Runtime] used by l, or [ErrClosed] if l
// is closed.
func (l *Library) Runtime() (*swiftruntime.Runtime, error) {
	if l.activeGen() == 0 {
		return nil, ErrClosed
	}
	return l.rt, nil
}

// Resolve looks up name in l's own image and caches the resolved address per
// handle. It returns [ErrClosed] if l is closed.
//
// Name may be a mangled Swift symbol (without the leading underscore, such as
// "$s8MyModule3addyS2i_SitF"), an unmangled C/@_cdecl symbol, or an unmangled
// Swift function name — either its full demangled signature
// ("MyModule.add(Swift.Int, Swift.Int) -> Swift.Int") or its labeled name
// ("MyModule.add(_:_:)" or "add(_:_:)"). Mangled and C symbols resolve directly
// via dlsym with zero export-table overhead; unmangled Swift names lazily index
// l's Mach-O exports and fail closed with [ErrAmbiguousSymbol] if overloaded.
func (l *Library) Resolve(name string) (uintptr, error) {
	gen := l.activeGen()
	if gen == 0 {
		return 0, ErrClosed
	}
	if name == "" {
		return 0, errors.New("swiftgo: empty symbol name")
	}

	l.mu.RLock()
	if l.gen.Load() != gen {
		l.mu.RUnlock()
		return 0, ErrClosed
	}
	if addr, ok := l.syms[name]; ok {
		l.mu.RUnlock()
		return addr, nil
	}
	l.mu.RUnlock()

	addr, err := l.resolveSymbolInImages(name)
	if err != nil {
		if !looksUnmangledSwiftName(name) {
			return 0, fmt.Errorf("swiftgo: %w", err)
		}
		var uerr error
		addr, uerr = l.resolveUnmangled(gen, name)
		if uerr != nil {
			if errors.Is(uerr, ErrClosed) || errors.Is(uerr, ErrAmbiguousSymbol) {
				return 0, uerr
			}
			return 0, fmt.Errorf("swiftgo: %w", err)
		}
	}

	l.mu.Lock()
	if l.gen.Load() != gen {
		l.mu.Unlock()
		return 0, ErrClosed
	}
	if l.syms == nil {
		l.syms = make(map[string]uintptr)
	}
	l.syms[name] = addr
	l.mu.Unlock()
	return addr, nil
}

func hasLoadedImage(images []loadedImage, path string) bool {
	for _, li := range images {
		if li.path == path {
			return true
		}
	}
	return false
}

func (l *Library) snapshotImages() []loadedImage {
	l.mu.RLock()
	images := l.images
	l.mu.RUnlock()
	return images
}

// AttachCompanionImage dynamically attaches an additional Swift dynamic library
// to an already-open [Library]. Symbols resolved through l are searched across
// the primary image first and then each companion image in attachment order,
// while sharing one [Library] ownership domain so [Value] handles cross
// primary and companion calls without [ErrForeignLibrary].
//
// AttachCompanionImage is idempotent when path is already attached to l and
// safe for concurrent use. It returns [ErrClosed] if l is nil, zero, or closed.
func (l *Library) AttachCompanionImage(path string) error {
	gen := l.activeGen()
	if gen == 0 {
		return ErrClosed
	}
	if path == "" {
		return errors.New("swiftgo: empty companion image path")
	}

	l.mu.RLock()
	if l.gen.Load() != gen {
		l.mu.RUnlock()
		return ErrClosed
	}
	if hasLoadedImage(l.images, path) {
		l.mu.RUnlock()
		return nil
	}
	l.mu.RUnlock()

	cimg, err := swiftcall.Open(path)
	if err != nil {
		return fmt.Errorf("swiftgo: companion image %s: %w", path, err)
	}

	l.mu.Lock()
	if l.gen.Load() != gen {
		l.mu.Unlock()
		return ErrClosed
	}
	if hasLoadedImage(l.images, path) {
		l.mu.Unlock()
		return nil
	}
	next := make([]loadedImage, len(l.images)+1)
	copy(next, l.images)
	next[len(l.images)] = loadedImage{path: path, img: cimg}
	l.images = next
	l.mu.Unlock()

	l.exportMu.Lock()
	l.exportIndex = nil
	l.exportMu.Unlock()
	return nil
}

func (l *Library) resolveSymbolInImages(name string) (uintptr, error) {
	var firstErr error
	for _, li := range l.snapshotImages() {
		addr, err := li.img.Symbol(name)
		if err == nil {
			return addr, nil
		}
		if firstErr == nil {
			firstErr = err
		}
	}
	return 0, firstErr
}

// Bind validates plan, resolves plan.Symbol in l's image, and returns a
// [BoundPlan] tied to l's lifetime. It returns [ErrClosed] if l is closed.
func (l *Library) Bind(plan swiftcall.Plan) (*BoundPlan, error) {
	gen := l.activeGen()
	if gen == 0 {
		return nil, ErrClosed
	}
	if err := plan.Validate(); err != nil {
		return nil, fmt.Errorf("swiftgo: invalid plan: %w", err)
	}
	fn, err := l.Resolve(plan.Symbol)
	if err != nil {
		return nil, err
	}
	if l.gen.Load() != gen {
		return nil, ErrClosed
	}
	return &BoundPlan{
		lib:  l,
		gen:  gen,
		plan: clonePlan(plan),
		fn:   fn,
	}, nil
}

// TypeByMangledName returns Swift type metadata for name (for example "Si",
// "SaySSG", or "$s10Foundation3URLVN") and caches the result on l. It returns
// [ErrClosed] if l is closed.
func (l *Library) TypeByMangledName(name string) (swiftruntime.Type, error) {
	gen := l.activeGen()
	if gen == 0 {
		return swiftruntime.Type{}, ErrClosed
	}

	l.mu.RLock()
	if l.gen.Load() != gen {
		l.mu.RUnlock()
		return swiftruntime.Type{}, ErrClosed
	}
	if typ, ok := l.types[name]; ok {
		l.mu.RUnlock()
		return typ, nil
	}
	l.mu.RUnlock()

	typ, err := l.rt.TypeByMangledName(name)
	if err != nil {
		return swiftruntime.Type{}, fmt.Errorf("swiftgo: %w", err)
	}

	l.mu.Lock()
	if l.gen.Load() != gen {
		l.mu.Unlock()
		return swiftruntime.Type{}, ErrClosed
	}
	if l.types == nil {
		l.types = make(map[string]swiftruntime.Type)
	}
	l.types[name] = typ
	l.mu.Unlock()
	return typ, nil
}

// TypeByAccessor resolves a 0-generic-parameter type metadata accessor symbol
// (such as "$s10Foundation3URLVMa") in l's image, invokes it with a complete
// metadata request, and caches the resulting [swiftruntime.Type] on l. It
// returns [ErrClosed] if l is closed.
func (l *Library) TypeByAccessor(symbol string) (swiftruntime.Type, error) {
	gen := l.activeGen()
	if gen == 0 {
		return swiftruntime.Type{}, ErrClosed
	}
	if symbol == "" {
		return swiftruntime.Type{}, errors.New("swiftgo: empty metadata accessor symbol")
	}

	l.mu.RLock()
	if l.gen.Load() != gen {
		l.mu.RUnlock()
		return swiftruntime.Type{}, ErrClosed
	}
	if typ, ok := l.accessors[symbol]; ok {
		l.mu.RUnlock()
		return typ, nil
	}
	l.mu.RUnlock()

	fn, err := l.Resolve(symbol)
	if err != nil {
		return swiftruntime.Type{}, err
	}
	if l.gen.Load() != gen {
		return swiftruntime.Type{}, ErrClosed
	}

	plan := swiftcall.Plan{
		Symbol: symbol,
		Args: []swiftcall.ArgSpec{{
			Kind:  swiftcall.KindInt,
			Width: 8,
			Align: 8,
			Reg:   0,
			Stack: -1,
		}},
		Result: swiftcall.ResultSpec{
			Kind:  swiftcall.ResultInt,
			Reg:   0,
			Count: 2,
		},
	}
	res, err := plan.Execute(fn, 0, 0, []swiftcall.Arg{swiftcall.Int(0)})
	if err != nil {
		return swiftruntime.Type{}, fmt.Errorf("swiftgo: metadata accessor %s: %w", symbol, err)
	}
	if res.R2 != 0 {
		return swiftruntime.Type{}, fmt.Errorf("swiftgo: metadata accessor %s: incomplete metadata state %#x", symbol, res.R2)
	}
	typ, err := l.rt.TypeFromPointer(res.R1)
	if err != nil {
		return swiftruntime.Type{}, fmt.Errorf("swiftgo: metadata accessor %s: %w", symbol, err)
	}

	l.mu.Lock()
	if l.gen.Load() != gen {
		l.mu.Unlock()
		return swiftruntime.Type{}, ErrClosed
	}
	if l.accessors == nil {
		l.accessors = make(map[string]swiftruntime.Type)
	}
	l.accessors[symbol] = typ
	l.mu.Unlock()
	return typ, nil
}

// NewValue allocates pinned storage for a Swift value of type t, invokes init
// to initialize the storage in place (for example via an indirect x8 result),
// and returns an owned [Value] tied to l.
//
// If init returns an error or panics, the uninitialized storage is released
// without running the destroy witness. If l is closed before NewValue returns,
// any initialized value is destroyed and [ErrClosed] is returned.
func (l *Library) NewValue(t swiftruntime.Type, init func(dst unsafe.Pointer) error) (*Value, error) {
	gen := l.activeGen()
	if gen == 0 {
		return nil, ErrClosed
	}
	if init == nil {
		return nil, errors.New("swiftgo: nil value initializer")
	}
	mv, err := swiftruntime.NewManagedValue(t)
	if err != nil {
		return nil, fmt.Errorf("swiftgo: allocate value: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = mv.Destroy()
		}
	}()

	err = init(mv.Pointer())
	runtime.KeepAlive(mv)
	if err != nil {
		return nil, err
	}
	mv.SetInitialized()
	if l.gen.Load() != gen {
		return nil, ErrClosed
	}
	committed = true
	return l.newOwnedValue(gen, mv), nil
}

// Adopt wraps an already-initialized [*swiftruntime.ManagedValue] as a [Value]
// tied to l's lifetime. On success, the returned [Value] owns mv and callers
// must release it via [Value.Close] rather than calling
// [swiftruntime.ManagedValue.Destroy] directly.
//
// Adopt returns [ErrClosed] if l is closed or mv is nil or destroyed, and
// [ErrNotInitialized] if mv has not been marked initialized.
func (l *Library) Adopt(mv *swiftruntime.ManagedValue) (*Value, error) {
	gen := l.activeGen()
	if gen == 0 {
		return nil, ErrClosed
	}
	if mv == nil || mv.Pointer() == nil {
		return nil, ErrClosed
	}
	if !mv.Initialized() {
		return nil, ErrNotInitialized
	}
	return l.newOwnedValue(gen, mv), nil
}

func (l *Library) newOwnedValue(gen uint64, mv *swiftruntime.ManagedValue) *Value {
	v := &Value{
		lib: l,
		gen: gen,
		mv:  mv,
	}
	if l.autoClose {
		v.cleanup = runtime.AddCleanup(v, destroyManagedValue, mv)
		v.hasCleanup = true
	}
	return v
}

func destroyManagedValue(mv *swiftruntime.ManagedValue) {
	if mv != nil {
		_ = mv.Destroy()
	}
}
