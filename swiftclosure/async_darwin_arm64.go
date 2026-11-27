//go:build darwin && arm64

package swiftclosure

import (
	"errors"
	"fmt"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftstring"
)

const (
	concurrencyPath = "/usr/lib/swift/libswift_Concurrency.dylib"

	// asyncClosureCtxSize is the 16-byte-aligned Swift task-stack context size
	// declared in asyncClosureAFP[1]: 16-byte header + 64-byte embedded
	// ContinuationAsyncContext + 152-byte Frame + 8-byte padding = 240 bytes.
	asyncClosureCtxSize = 240
)

var (
	asyncClosureOnce sync.Once
	asyncClosureErr  error

	asyncClosureCallback       uintptr
	asyncClosureTrampolineAddr uintptr
	asyncClosureResumeAddr     uintptr

	swiftContinuationInitFn   uintptr
	swiftContinuationAwaitFn  uintptr
	swiftContinuationResumeFn uintptr

	// asyncClosureAFP is this package's Swift AsyncFunctionPointer:
	// {int32 relativeOffsetToEntry, uint32 contextSize}. Stored as a package
	// global so its address is stable and within signed 32-bit reach of Go text.
	asyncClosureAFP [2]uint32
)

func asyncClosureTrampolinePC() uintptr
func asyncClosureResumeTrampolinePC() uintptr

func initAsyncClosure() error {
	if err := initEscaping(); err != nil {
		return err
	}
	if err := initErrorBridge(); err != nil {
		return err
	}
	asyncClosureOnce.Do(func() {
		conc, err := dl.Dlopen(concurrencyPath, dl.RTLD_NOW|dl.RTLD_GLOBAL)
		if err != nil {
			asyncClosureErr = fmt.Errorf("swiftclosure: open libswift_Concurrency: %w", err)
			return
		}
		for _, s := range []struct {
			name string
			dst  *uintptr
		}{
			{"swift_continuation_init", &swiftContinuationInitFn},
			{"swift_continuation_await", &swiftContinuationAwaitFn},
			{"swift_continuation_resume", &swiftContinuationResumeFn},
		} {
			p, err := dl.Dlsym(conc, s.name)
			if err != nil {
				asyncClosureErr = fmt.Errorf("swiftclosure: dlsym %s: %w", s.name, err)
				return
			}
			*s.dst = p
		}

		asyncClosureCallback = purego.NewCallback(invokeEscapingAsync)
		asyncClosureTrampolineAddr = asyncClosureTrampolinePC()
		asyncClosureResumeAddr = asyncClosureResumeTrampolinePC()

		afp := uintptr(unsafe.Pointer(&asyncClosureAFP[0]))
		delta := int64(asyncClosureTrampolineAddr) - int64(afp)
		if delta < -(1<<31) || delta > (1<<31)-1 {
			asyncClosureErr = fmt.Errorf("swiftclosure: async entry is %d bytes from its function pointer, past 32-bit self-relative reach", delta)
			return
		}
		asyncClosureAFP[0] = uint32(int32(delta))
		asyncClosureAFP[1] = asyncClosureCtxSize
	})
	return asyncClosureErr
}

func asyncClosureAFPAddr() uintptr {
	return uintptr(unsafe.Pointer(&asyncClosureAFP[0]))
}

func resumeSwiftContinuation(task uintptr) {
	if task == 0 || swiftContinuationResumeFn == 0 {
		return
	}
	swiftcall.Invoke(swiftContinuationResumeFn, 0, 0, []swiftcall.Arg{swiftcall.Int(task)})
}

// invokeEscapingAsync is called from asyncClosureTrampoline immediately after
// swift_continuation_init(cont, 0) and before swift_continuation_await(cont).
//
// Live calls run on a Go goroutine so Swift's cooperative thread pool is never
// blocked while Go executes blocking or concurrent work; the goroutine writes
// results (and Frame.Err on throw) into the suspended task's Frame and calls
// swift_continuation_resume(task) exactly once on every exit path.
func invokeEscapingAsync(task, block uintptr) uintptr {
	f := (*Frame)(rawPointer(block))
	if f.Ctx == 0 {
		escapingRevoked.Add(1)
		f.X = [8]uintptr{}
		f.F = [8]uint64{}
		f.Err = 0
		resumeSwiftContinuation(task)
		return 0
	}
	token := *(*uintptr)(rawPointer(f.Ctx + boxPayload))
	idx, gen := uint32(token>>32), uint32(token)

	escapings.Lock()
	var fn func(*Frame) error
	var owner, ctxOwner *Escaping
	var zero, consume func(*Frame)
	var throws bool
	if int(idx) < len(escapings.slots) {
		s := escapings.slots[idx]
		if s.gen == gen && s.current != nil {
			fn = s.frameFn
			owner = s.current
		}
	}
	ctxOwner = escapings.ctx[token]
	if owner != nil {
		zero = owner.zero
		consume = owner.consume
		throws = owner.throws
	} else if ctxOwner != nil {
		zero = ctxOwner.zero
		consume = ctxOwner.consume
		throws = ctxOwner.throws
	}
	escapings.Unlock()

	inArgs := *f
	if owner == nil || fn == nil {
		escapingRevoked.Add(1)
		if ctxOwner != nil {
			ctxOwner.fail(ErrRevoked)
		}
		if consume != nil {
			runEscapingHook(ctxOwner, consume, &inArgs)
		}
		if throws {
			f.X = [8]uintptr{}
			f.F = [8]uint64{}
			f.Err = newSwiftError(ErrRevoked)
		} else {
			f.Err = 0
			clearAsyncResultAndZero(ctxOwner, zero, f, inArgs.X[0])
		}
		resumeSwiftContinuation(task)
		return 0
	}

	if prevErr := owner.Err(); prevErr != nil {
		if consume != nil {
			runEscapingHook(owner, consume, &inArgs)
		}
		if throws {
			f.X = [8]uintptr{}
			f.F = [8]uint64{}
			f.Err = newSwiftError(prevErr)
		} else {
			f.Err = 0
			clearAsyncResultAndZero(owner, zero, f, inArgs.X[0])
		}
		resumeSwiftContinuation(task)
		return 0
	}

	go func() {
		defer resumeSwiftContinuation(task)
		f.Err = 0
		if throws {
			var thrown error
			func() {
				defer func() {
					if v := recover(); v != nil {
						perr := wrapEscapingPanic(v)
						owner.fail(perr)
						thrown = perr
					}
					if consume != nil {
						runEscapingHook(owner, consume, &inArgs)
					}
				}()
				thrown = fn(f)
			}()
			if thrown != nil {
				f.X = [8]uintptr{}
				f.F = [8]uint64{}
				f.Err = newSwiftError(thrown)
			}
			return
		}

		failed := false
		func() {
			defer func() {
				if v := recover(); v != nil {
					failed = true
					owner.fail(wrapEscapingPanic(v))
				}
				if consume != nil {
					runEscapingHook(owner, consume, &inArgs)
				}
			}()
			if err := fn(f); err != nil {
				failed = true
				owner.fail(err)
			}
		}()
		if failed {
			clearAsyncResultAndZero(owner, zero, f, inArgs.X[0])
		}
	}()
	return 0
}

// clearAsyncResultAndZero resets result registers and runs zero (if non-nil)
// inside runEscapingHook's recover guard. On Swift's swifttailcc async ABI, an
// indirect result buffer pointer arrives in x0 (f.X[0]), so origX0 is restored
// before invoking zero; direct-result zero hooks overwrite f.X / f.F as needed.
func clearAsyncResultAndZero(owner *Escaping, zero func(*Frame), f *Frame, origX0 uintptr) {
	f.X = [8]uintptr{}
	f.F = [8]uint64{}
	if zero != nil {
		f.X[0] = origX0
		runEscapingHook(owner, zero, f)
	}
}

// LendEscapingAsyncFrameFunc lends call to Swift as an escaping (and @Sendable)
// async closure using the swifttailcc continuation trampoline.
//
// [Escaping.Function] returns the Swift AsyncFunctionPointer address and
// [Escaping.Context] returns the reference-counted Swift heap box context.
// When Swift awaits the closure, call runs on a Go goroutine while the Swift
// task suspends cleanly via swift_continuation_await, then resumes via
// swift_continuation_resume with direct results in Frame.X[0..3] / Frame.F[0..3]
// (or an indirect result written through Frame.X[0], per Swift's async ABI).
//
// When throws is true, a non-nil error returned by call is bridged to a +1
// Swift-owned NSError delivered in x20 without poisoning [Escaping.Err]; panics
// and revocations are recorded on [Escaping.Err] and thrown in x20. When throws
// is false, errors and panics poison [Escaping.Err] and run zero (if non-nil).
func LendEscapingAsyncFrameFunc(throws bool, call func(*Frame) error, zero func(*Frame)) (*Escaping, error) {
	if call == nil {
		return nil, errors.New("swiftclosure: nil async frame callback")
	}
	if err := initAsyncClosure(); err != nil {
		return nil, err
	}
	return registerEscaping(asyncClosureAFPAddr(), nil, call, zero, nil, throws)
}

// LendEscapingAsyncVoidFunc lends fn to Swift as an escaping (@Sendable)
// () async -> Void closure.
func LendEscapingAsyncVoidFunc(fn func()) (*Escaping, error) {
	if fn == nil {
		return nil, errors.New("swiftclosure: nil async Void callback")
	}
	return LendEscapingAsyncFrameFunc(false, func(*Frame) error {
		fn()
		return nil
	}, nil)
}

// LendEscapingAsyncThrowingVoidFunc lends fn to Swift as an escaping
// (@Sendable) () async throws -> Void closure.
func LendEscapingAsyncThrowingVoidFunc(fn func() error) (*Escaping, error) {
	if fn == nil {
		return nil, errors.New("swiftclosure: nil async throwing Void callback")
	}
	return LendEscapingAsyncFrameFunc(true, func(*Frame) error {
		return fn()
	}, nil)
}

// LendEscapingAsyncIntFunc lends fn to Swift as an escaping (@Sendable)
// () async -> Int closure.
func LendEscapingAsyncIntFunc(fn func() int) (*Escaping, error) {
	if fn == nil {
		return nil, errors.New("swiftclosure: nil async Int callback")
	}
	return LendEscapingAsyncFrameFunc(false, func(f *Frame) error {
		f.X[0] = uintptr(int64(fn()))
		return nil
	}, nil)
}

// LendEscapingAsyncIntArgFunc lends fn to Swift as an escaping (@Sendable)
// (Int) async -> Int closure.
func LendEscapingAsyncIntArgFunc(fn func(int) int) (*Escaping, error) {
	if fn == nil {
		return nil, errors.New("swiftclosure: nil async Int callback")
	}
	return LendEscapingAsyncFrameFunc(false, func(f *Frame) error {
		f.X[0] = uintptr(int64(fn(int(int64(f.X[0])))))
		return nil
	}, nil)
}

// LendEscapingAsyncThrowingIntFunc lends fn to Swift as an escaping (@Sendable)
// () async throws -> Int closure.
func LendEscapingAsyncThrowingIntFunc(fn func() (int, error)) (*Escaping, error) {
	if fn == nil {
		return nil, errors.New("swiftclosure: nil async throwing Int callback")
	}
	return LendEscapingAsyncFrameFunc(true, func(f *Frame) error {
		v, err := fn()
		if err != nil {
			return err
		}
		f.X[0] = uintptr(int64(v))
		return nil
	}, nil)
}

// LendEscapingAsyncThrowingIntArgFunc lends fn to Swift as an escaping
// (@Sendable) (Int) async throws -> Int closure.
func LendEscapingAsyncThrowingIntArgFunc(fn func(int) (int, error)) (*Escaping, error) {
	if fn == nil {
		return nil, errors.New("swiftclosure: nil async throwing Int callback")
	}
	return LendEscapingAsyncFrameFunc(true, func(f *Frame) error {
		v, err := fn(int(int64(f.X[0])))
		if err != nil {
			return err
		}
		f.X[0] = uintptr(int64(v))
		return nil
	}, nil)
}

// LendEscapingAsyncStringFunc lends fn to Swift as an escaping (@Sendable)
// () async -> String closure.
func LendEscapingAsyncStringFunc(fn func() string) (*Escaping, error) {
	if fn == nil {
		return nil, errors.New("swiftclosure: nil async String callback")
	}
	return LendEscapingAsyncFrameFunc(false, func(f *Frame) error {
		out, err := swiftstring.FromUTF8(fn())
		if err != nil {
			return fmt.Errorf("build Swift String result: %w", err)
		}
		f.X[0] = uintptr(out.CountAndFlags)
		f.X[1] = out.Object
		return nil
	}, writeEmptyDirectString)
}

// LendEscapingAsyncThrowingStringFunc lends fn to Swift as an escaping
// (@Sendable) () async throws -> String closure.
func LendEscapingAsyncThrowingStringFunc(fn func() (string, error)) (*Escaping, error) {
	if fn == nil {
		return nil, errors.New("swiftclosure: nil async throwing String callback")
	}
	return LendEscapingAsyncFrameFunc(true, func(f *Frame) error {
		s, err := fn()
		if err != nil {
			return err
		}
		out, err := swiftstring.FromUTF8(s)
		if err != nil {
			return fmt.Errorf("build Swift String result: %w", err)
		}
		f.X[0] = uintptr(out.CountAndFlags)
		f.X[1] = out.Object
		return nil
	}, nil)
}
