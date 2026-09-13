//go:build darwin && arm64

package swiftruntime_test

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

func ExampleWithAutoreleasePool() {
	err := swiftruntime.WithAutoreleasePool(func() error {
		fmt.Println("Foundation work runs inside this pool")
		return nil
	})
	if err != nil {
		fmt.Println(err)
	}
	// Output: Foundation work runs inside this pool
}

func TestAutoreleasePoolControlFlow(t *testing.T) {
	sentinel := errors.New("callback error")
	if err := swiftruntime.WithAutoreleasePool(func() error { return sentinel }); !errors.Is(err, sentinel) {
		t.Fatalf("callback error=%v", err)
	}
	if err := swiftruntime.WithAutoreleasePool(nil); err == nil {
		t.Fatal("nil callback accepted")
	}
	func() {
		defer func() {
			if got := recover(); got != sentinel {
				t.Fatalf("panic=%v", got)
			}
		}()
		_ = swiftruntime.WithAutoreleasePool(func() error { panic(sentinel) })
	}()
	if err := swiftruntime.WithAutoreleasePool(func() error { return swiftruntime.WithAutoreleasePool(func() error { return nil }) }); err != nil {
		t.Fatalf("nested pool after panic: %v", err)
	}
}

// TestAutoreleasePoolPanicCleanup observes a native autoreleased object's
// deallocation after panic, then checks that completed goroutines leave no
// thread pin behind. A deliberate extra pin calibrates the thread counter.
func TestAutoreleasePoolPanicCleanup(t *testing.T) {
	dir, err := os.MkdirTemp(os.Getenv("TMPDIR"), "autorelease-panic-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	source := filepath.Join(dir, "sentinel.m")
	const code = `#import <Foundation/Foundation.h>
#include <pthread.h>
#include <stdint.h>
static int deaths;
@interface SwiftgoPoolSentinel : NSObject @end
@implementation SwiftgoPoolSentinel
- (void)dealloc { deaths++; [super dealloc]; }
@end
void swiftgoMakeAutoreleased(void) { [[[SwiftgoPoolSentinel alloc] init] autorelease]; }
int swiftgoPoolDeaths(void) { return deaths; }
uint64_t swiftgoThreadID(void) { uint64_t id; pthread_threadid_np(NULL, &id); return id; }
`
	if err := os.WriteFile(source, []byte(strings.ReplaceAll(code, "SwiftgoPoolSentinel", "SwiftgoPoolSentinel"+strings.ReplaceAll(filepath.Base(dir), "-", ""))), 0600); err != nil {
		t.Fatal(err)
	}
	dylib := filepath.Join(dir, "libsentinel.dylib")
	cmd := exec.Command("clang", "-dynamiclib", "-fno-objc-arc", "-framework", "Foundation", source, "-o", dylib)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("compile sentinel: %v\n%s", err, out)
	}
	h, err := dl.Dlopen(dylib, dl.RTLD_NOW|dl.RTLD_GLOBAL)
	if err != nil {
		t.Fatal(err)
	}
	// Objective-C classes remain registered after the image is loaded.
	makeObject, err := dl.Dlsym(h, "swiftgoMakeAutoreleased")
	if err != nil {
		t.Fatal(err)
	}
	deaths, err := dl.Dlsym(h, "swiftgoPoolDeaths")
	if err != nil {
		t.Fatal(err)
	}
	threadID, err := dl.Dlsym(h, "swiftgoThreadID")
	if err != nil {
		t.Fatal(err)
	}
	call := func(fn uintptr) uintptr {
		var args [7]uintptr
		r, _, _, _, err := swiftcall.Call(fn, 0, &args, 0)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	before := call(deaths)
	token := errors.New("panic after allocation")
	func() {
		defer func() {
			if got := recover(); got != token {
				t.Fatalf("panic=%v", got)
			}
		}()
		_ = swiftruntime.WithAutoreleasePool(func() error { call(makeObject); panic(token) })
	}()
	if got := call(deaths); got != before+1 {
		t.Fatalf("panic left autoreleased object alive: deaths=%d, want %d", got, before+1)
	}
	run := func(extraPin bool) uintptr {
		done := make(chan uintptr, 1)
		go func() {
			var id uintptr
			// An exiting goroutine with an extra pin retires its OS thread.
			// Kernel thread IDs distinguish new threads even when the Go
			// runtime reuses an M record for a replacement thread.
			if extraPin {
				runtime.LockOSThread()
			}
			defer func() {
				if got := recover(); got != token {
					t.Errorf("goroutine panic=%v", got)
				}
				done <- id
			}()
			_ = swiftruntime.WithAutoreleasePool(func() error { id = call(threadID); panic(token) })
		}()
		return <-done
	}
	for i := 0; i < 8; i++ {
		run(false)
	}
	balanced, pinned := map[uintptr]bool{}, map[uintptr]bool{}
	for i := 0; i < 64; i++ {
		balanced[run(false)] = true
	}
	for i := 0; i < 64; i++ {
		pinned[run(true)] = true
	}
	t.Logf("64 panic calls used %d kernel threads; 64 deliberate extra pins used %d", len(balanced), len(pinned))
	if len(balanced) > 8 {
		t.Fatalf("pool callback left thread pins: %d kernel threads", len(balanced))
	}
	if len(pinned) < 48 {
		t.Fatalf("thread-unpin control insensitive: %d kernel threads", len(pinned))
	}
}
