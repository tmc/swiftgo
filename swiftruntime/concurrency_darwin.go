//go:build darwin

package swiftruntime

import (
	"fmt"
	"io"
	"strings"
	"sync"

	"github.com/tmc/swiftgo/internal/dl"
)

var _ io.Closer = (*Concurrency)(nil)

// concurrencyPath is the Swift concurrency runtime's install name. Like
// libswiftCore it exists only in the dyld shared cache on current macOS; dyld
// resolves the path.
const concurrencyPath = "/usr/lib/swift/libswift_Concurrency.dylib"

// A Concurrency is the Swift concurrency runtime: the entry points an async
// call needs that libswiftCore does not export.
//
// The zero value is not usable; call [OpenConcurrency].
type Concurrency struct {
	mu    sync.Mutex
	close sync.Once
	lib   uintptr

	taskCreate        uintptr
	taskEnqueueGlobal uintptr
	taskAlloc         uintptr
	taskDealloc       uintptr
	taskCancel        uintptr
	taskGetCurrent    uintptr
}

// OpenConcurrency loads the operating system's Swift concurrency runtime.
func OpenConcurrency() (*Concurrency, error) { return OpenConcurrencyPath(concurrencyPath) }

// OpenConcurrencyPath loads libswift_Concurrency from an explicit dylib path.
func OpenConcurrencyPath(path string) (*Concurrency, error) {
	lib, err := dl.Dlopen(path, dl.RTLD_NOW|dl.RTLD_GLOBAL)
	if err != nil {
		return nil, fmt.Errorf("swiftruntime: open %s: %w", path, err)
	}
	c := &Concurrency{lib: lib}
	var missing []string
	reg := func(fptr *uintptr, name string) {
		ptr, _ := dl.Dlsym(lib, name)
		if ptr == 0 {
			missing = append(missing, name)
			return
		}
		*fptr = ptr
	}
	// Every one of these is required. A missing entry point is not a
	// feature to degrade around: it is a route that is closed, and an
	// async call assembled out of the ones that did resolve would be a
	// call with a hole in it.
	reg(&c.taskCreate, "swift_task_create")
	reg(&c.taskEnqueueGlobal, "swift_task_enqueueGlobal")
	reg(&c.taskAlloc, "swift_task_alloc")
	reg(&c.taskDealloc, "swift_task_dealloc")
	reg(&c.taskCancel, "swift_task_cancel")
	reg(&c.taskGetCurrent, "swift_task_getCurrent")
	if len(missing) > 0 {
		dl.Dlclose(lib)
		return nil, fmt.Errorf("swiftruntime: bind libswift_Concurrency: missing required symbols: %s", strings.Join(missing, ", "))
	}
	return c, nil
}

// Close releases the concurrency runtime's dylib handle. It is safe to call
// more than once and implements [io.Closer].
func (c *Concurrency) Close() error {
	if c == nil {
		return nil
	}
	var closeErr error
	c.close.Do(func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.lib != 0 {
			if err := dl.Dlclose(c.lib); err != nil {
				closeErr = fmt.Errorf("swiftruntime: close libswift_Concurrency: %w", err)
			}
			c.lib = 0
		}
		c.taskCreate = 0
		c.taskEnqueueGlobal = 0
		c.taskAlloc = 0
		c.taskDealloc = 0
		c.taskCancel = 0
		c.taskGetCurrent = 0
	})
	return closeErr
}

// TaskCreate is swift_task_create.
func (c *Concurrency) TaskCreate() uintptr {
	if c == nil {
		return 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.taskCreate
}

// TaskEnqueueGlobal is swift_task_enqueueGlobal.
func (c *Concurrency) TaskEnqueueGlobal() uintptr {
	if c == nil {
		return 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.taskEnqueueGlobal
}

// TaskAlloc is swift_task_alloc, the task-local stack allocator.
func (c *Concurrency) TaskAlloc() uintptr {
	if c == nil {
		return 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.taskAlloc
}

// TaskDealloc is swift_task_dealloc. The allocator is a strict stack: it
// aborts with "freed pointer was not the last allocation" when handed anything
// but the most recent allocation.
func (c *Concurrency) TaskDealloc() uintptr {
	if c == nil {
		return 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.taskDealloc
}

// TaskCancel is swift_task_cancel.
func (c *Concurrency) TaskCancel() uintptr {
	if c == nil {
		return 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.taskCancel
}

// TaskGetCurrent is swift_task_getCurrent, which reads the current task out of
// pthread key 103. It is zero on a thread that has never run Swift
// concurrency, which is what makes "this thread has no task" observable rather
// than assumed.
func (c *Concurrency) TaskGetCurrent() uintptr {
	if c == nil {
		return 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.taskGetCurrent
}
