//go:build darwin && arm64

package swiftasync

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"sync"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

var asyncStreamSyms struct {
	once sync.Once
	err  error

	conformsToProtocol uintptr
	getAssociatedType  uintptr

	// AsyncIteratorProtocol (ScI)
	iterProto      uintptr
	iterBase       uintptr
	iterElement    uintptr
	iterNextFn     Function

	// AsyncSequence (Sci)
	seqProto       uintptr
	seqBase        uintptr
	seqAsyncIter   uintptr
	seqMakeIterFn  uintptr
}

func initAsyncStreamSyms() error {
	asyncStreamSyms.once.Do(func() {
		core, err := dl.Dlopen("/usr/lib/swift/libswiftCore.dylib", dl.RTLD_NOW|dl.RTLD_GLOBAL)
		if err != nil {
			asyncStreamSyms.err = fmt.Errorf("swiftasync: open libswiftCore: %w", err)
			return
		}
		conc, err := dl.Dlopen("/usr/lib/swift/libswift_Concurrency.dylib", dl.RTLD_NOW|dl.RTLD_GLOBAL)
		if err != nil {
			asyncStreamSyms.err = fmt.Errorf("swiftasync: open libswift_Concurrency: %w", err)
			return
		}
		conforms, _ := dl.Dlsym(core, "swift_conformsToProtocol2")
		if conforms == 0 {
			conforms, _ = dl.Dlsym(core, "swift_conformsToProtocol")
		}
		assoc, _ := dl.Dlsym(core, "swift_getAssociatedTypeWitness")
		if conforms == 0 || assoc == 0 {
			asyncStreamSyms.err = errors.New("swiftasync: libswiftCore missing swift_conformsToProtocol or swift_getAssociatedTypeWitness")
			return
		}
		asyncStreamSyms.conformsToProtocol = conforms
		asyncStreamSyms.getAssociatedType = assoc

		req := func(dst *uintptr, name string) bool {
			p, err := dl.Dlsym(conc, name)
			if err != nil || p == 0 {
				asyncStreamSyms.err = fmt.Errorf("swiftasync: libswift_Concurrency missing %s", name)
				return false
			}
			*dst = p
			return true
		}
		var iterNextAFP uintptr
		if !req(&asyncStreamSyms.iterProto, "$sScIMp") ||
			!req(&asyncStreamSyms.iterBase, "$sScITL") ||
			!req(&asyncStreamSyms.iterElement, "$s7ElementScITl") ||
			!req(&iterNextAFP, "$sScI4next7ElementQzSgyYaKFTjTu") ||
			!req(&asyncStreamSyms.seqProto, "$sSciMp") ||
			!req(&asyncStreamSyms.seqBase, "$sSciTL") ||
			!req(&asyncStreamSyms.seqAsyncIter, "$s13AsyncIteratorSciTl") ||
			!req(&asyncStreamSyms.seqMakeIterFn, "$sSci17makeAsyncIterator0bC0QzyFTj") {
			return
		}
		fn, err := ReadFunction(iterNextAFP)
		if err != nil {
			asyncStreamSyms.err = fmt.Errorf("swiftasync: decode AsyncIteratorProtocol.next AFP: %w", err)
			return
		}
		asyncStreamSyms.iterNextFn = fn
	})
	return asyncStreamSyms.err
}

func lookupConformance(typ swiftruntime.Type, proto uintptr) (uintptr, error) {
	args := [7]uintptr{typ.Pointer(), proto}
	w, _, _, _, err := swiftcall.Call(asyncStreamSyms.conformsToProtocol, 0, &args, 2)
	if err != nil {
		return 0, err
	}
	return w, nil
}

func lookupAssociatedType(rt *swiftruntime.Runtime, typ swiftruntime.Type, witnessTable, protoBase, assocDesc uintptr) (swiftruntime.Type, error) {
	args := []swiftcall.Arg{
		swiftcall.Int(0), // MetadataRequest::Complete
		swiftcall.Int(witnessTable),
		swiftcall.Int(typ.Pointer()),
		swiftcall.Int(protoBase),
		swiftcall.Int(assocDesc),
	}
	resp, err := swiftcall.Invoke(asyncStreamSyms.getAssociatedType, 0, 0, args)
	if err != nil {
		return swiftruntime.Type{}, err
	}
	if resp.R1 == 0 || resp.R2 != 0 {
		return swiftruntime.Type{}, fmt.Errorf("associated type metadata response = (%#x, %d)", resp.R1, resp.R2)
	}
	return rt.TypeFromPointer(resp.R1)
}

// OpenAsyncIterator wraps an initialized Swift value conforming to
// AsyncIteratorProtocol (such as AsyncStream<T>.Iterator,
// AsyncThrowingStream<T, Error>.Iterator, or any custom AsyncSequence iterator)
// in a pull-based [Stream] yielding owned [*swiftruntime.ManagedValue] elements
// of its associated Element type.
//
// On success, the returned Stream takes ownership of iter and destroys it when
// [Stream.Close] is called. On error, iter is left intact and still owned by
// the caller. Each element yielded by Next/All/Chan is an initialized
// ManagedValue owned by the caller, who must call Destroy on it (undelivered
// elements aborted by [Stream.Chan] on ctx.Done() are destroyed automatically).
func (r *Runtime) OpenAsyncIterator(iter *swiftruntime.ManagedValue) (*Stream[*swiftruntime.ManagedValue], swiftruntime.Type, error) {
	if r == nil || r.rt == nil {
		return nil, swiftruntime.Type{}, fmt.Errorf("swiftasync: nil Runtime: %w", ErrClosed)
	}
	if iter == nil || !iter.Initialized() || iter.Pointer() == nil {
		return nil, swiftruntime.Type{}, errors.New("swiftasync: uninitialized AsyncIterator value")
	}
	if err := initAsyncStreamSyms(); err != nil {
		return nil, swiftruntime.Type{}, err
	}
	iterType := iter.Type()
	witnessTable, err := lookupConformance(iterType, asyncStreamSyms.iterProto)
	if err != nil {
		return nil, swiftruntime.Type{}, fmt.Errorf("swiftasync: lookup AsyncIteratorProtocol conformance for %s: %w", iterType.Name(), err)
	}
	if witnessTable == 0 {
		return nil, swiftruntime.Type{}, fmt.Errorf("swiftasync: %s does not conform to AsyncIteratorProtocol", iterType.Name())
	}
	elemType, err := lookupAssociatedType(r.rt, iterType, witnessTable, asyncStreamSyms.iterBase, asyncStreamSyms.iterElement)
	if err != nil {
		return nil, swiftruntime.Type{}, fmt.Errorf("swiftasync: resolve AsyncIteratorProtocol.Element for %s: %w", iterType.Name(), err)
	}
	optType, err := r.rt.OptionalType(elemType)
	if err != nil {
		return nil, swiftruntime.Type{}, fmt.Errorf("swiftasync: Optional<%s>: %w", elemType.Name(), err)
	}

	plan := Plan{
		Symbol:    iterType.Name() + ".next",
		Args:      2,
		Result:    ResultIndirect,
		Throws:    true,
		ValueSelf: true,
	}
	iterMeta := iterType.Pointer()

	stream := NewStream(
		func(ctx context.Context) (*swiftruntime.ManagedValue, bool, error) {
			optMV, err := r.CallIndirect(ctx, plan, asyncStreamSyms.iterNextFn, uintptr(iter.Pointer()), optType, iterMeta, witnessTable)
			runtime.KeepAlive(iter)
			if err != nil {
				return nil, false, err
			}
			elemMV, ok, err := optMV.OptionalTake(elemType)
			if err != nil {
				_ = optMV.Destroy()
				return nil, false, fmt.Errorf("swiftasync: %s: unwrap Optional<%s>: %w", plan.Symbol, elemType.Name(), err)
			}
			return elemMV, ok, nil
		},
		func() error {
			return iter.Destroy()
		},
		func(mv *swiftruntime.ManagedValue) {
			if mv != nil {
				_ = mv.Destroy()
			}
		},
	)
	return stream, elemType, nil
}

// OpenAsyncSequence calls AsyncSequence.makeAsyncIterator() on seq via its
// protocol witness table and opens the resulting iterator with
// [Runtime.OpenAsyncIterator].
//
// seq is borrowed for the makeAsyncIterator call and remains owned by the
// caller. The returned Stream owns the freshly created AsyncIterator and
// destroys it on [Stream.Close].
func (r *Runtime) OpenAsyncSequence(seq *swiftruntime.ManagedValue) (*Stream[*swiftruntime.ManagedValue], swiftruntime.Type, error) {
	if r == nil || r.rt == nil {
		return nil, swiftruntime.Type{}, fmt.Errorf("swiftasync: nil Runtime: %w", ErrClosed)
	}
	if seq == nil || !seq.Initialized() || seq.Pointer() == nil {
		return nil, swiftruntime.Type{}, errors.New("swiftasync: uninitialized AsyncSequence value")
	}
	if err := initAsyncStreamSyms(); err != nil {
		return nil, swiftruntime.Type{}, err
	}
	seqType := seq.Type()
	seqTable, err := lookupConformance(seqType, asyncStreamSyms.seqProto)
	if err != nil {
		return nil, swiftruntime.Type{}, fmt.Errorf("swiftasync: lookup AsyncSequence conformance for %s: %w", seqType.Name(), err)
	}
	if seqTable == 0 {
		return nil, swiftruntime.Type{}, fmt.Errorf("swiftasync: %s does not conform to AsyncSequence", seqType.Name())
	}
	iterType, err := lookupAssociatedType(r.rt, seqType, seqTable, asyncStreamSyms.seqBase, asyncStreamSyms.seqAsyncIter)
	if err != nil {
		return nil, swiftruntime.Type{}, fmt.Errorf("swiftasync: resolve AsyncSequence.AsyncIterator for %s: %w", seqType.Name(), err)
	}
	iterMV, err := swiftruntime.NewManagedValue(iterType)
	if err != nil {
		return nil, swiftruntime.Type{}, fmt.Errorf("swiftasync: allocate AsyncIterator %s: %w", iterType.Name(), err)
	}
	// AsyncSequence.makeAsyncIterator() is __consuming on swiftself in the
	// Swift concurrency ABI. Copy seq into a temporary ManagedValue so Swift
	// consumes the copy while seq stays valid and owned by the caller.
	seqCopy, err := swiftruntime.NewManagedValue(seqType)
	if err != nil {
		iterMV.Discard()
		return nil, swiftruntime.Type{}, fmt.Errorf("swiftasync: copy AsyncSequence %s: %w", seqType.Name(), err)
	}
	if err := seqCopy.InitializeCopy(seq.Pointer()); err != nil {
		runtime.KeepAlive(seq)
		seqCopy.Discard()
		iterMV.Discard()
		return nil, swiftruntime.Type{}, fmt.Errorf("swiftasync: copy AsyncSequence %s: %w", seqType.Name(), err)
	}
	runtime.KeepAlive(seq)
	args := []swiftcall.Arg{swiftcall.Int(seqType.Pointer()), swiftcall.Int(seqTable)}
	if _, err := swiftcall.Invoke(asyncStreamSyms.seqMakeIterFn, uintptr(seqCopy.Pointer()), uintptr(iterMV.Pointer()), args); err != nil {
		_ = seqCopy.Destroy()
		iterMV.Discard()
		return nil, swiftruntime.Type{}, fmt.Errorf("swiftasync: %s.makeAsyncIterator: %w", seqType.Name(), err)
	}
	// Swift consumed seqCopy; discard its pinned buffer without running VWT destroy.
	seqCopy.Discard()
	iterMV.SetInitialized()

	stream, elemType, err := r.OpenAsyncIterator(iterMV)
	if err != nil {
		_ = iterMV.Destroy()
		return nil, swiftruntime.Type{}, err
	}
	return stream, elemType, nil
}
