//go:build darwin && arm64

package swiftruntime

import (
	"errors"
	"fmt"
	"runtime"
	"sync"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/swiftcall"
)

var autorelease struct {
	once      sync.Once
	err       error
	push, pop uintptr
}

// WithAutoreleasePool calls f on one OS thread inside an Objective-C
// autorelease pool. It drains the pool before unlocking the thread, including
// when f panics. Values that escape f must have their own ownership; borrowed
// autoreleased objects do not survive the call. A nil function is an error.
func WithAutoreleasePool(f func() error) (err error) {
	if f == nil {
		return errors.New("swiftruntime: nil autorelease callback")
	}
	autorelease.once.Do(func() {
		h, err := dl.Dlopen("/usr/lib/libobjc.A.dylib", dl.RTLD_NOW|dl.RTLD_GLOBAL)
		if err != nil {
			autorelease.err = err
			return
		}
		autorelease.push, err = dl.Dlsym(h, "objc_autoreleasePoolPush")
		if err == nil {
			autorelease.pop, err = dl.Dlsym(h, "objc_autoreleasePoolPop")
		}
		autorelease.err = err
	})
	if autorelease.err != nil {
		return fmt.Errorf("swiftruntime: load autorelease pool: %w", autorelease.err)
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var args [7]uintptr
	pool, _, _, _, err := swiftcall.Call(autorelease.push, 0, &args, 0)
	if err != nil {
		return fmt.Errorf("swiftruntime: push autorelease pool: %w", err)
	}
	defer func() {
		args[0] = pool
		if _, _, _, _, popErr := swiftcall.Call(autorelease.pop, 0, &args, 1); popErr != nil {
			err = errors.Join(err, fmt.Errorf("swiftruntime: drain autorelease pool: %w", popErr))
		}
	}()
	return f()
}
