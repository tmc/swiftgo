# Downstream Installation and Usage Guide

This document describes how an external Go module consumes Swift libraries using generated SwiftGo bindings.

> [!NOTE]
> **Release Candidate Development Setup**: Prior to official package publication or external registry tagging, downstream consumers configure a local Go module `replace` directive pointing to the SwiftGo repository root (e.g. `replace github.com/tmc/swiftgo => ../swiftgo`). This verifies end-to-end binding generation and consumer integration locally without assuming or asserting external package publication.

## Generation Workflow

Given a Swift module compiled with `-enable-library-evolution` that emits a `.swiftinterface` and dynamic library:

```bash
swiftc \
    -emit-library \
    -emit-module \
    -enable-library-evolution \
    -language-mode 5 \
    -target arm64-apple-macosx26.0 \
    -module-name DownstreamService \
    -emit-module-path "DownstreamService.swiftmodule" \
    -emit-module-interface \
    -emit-module-interface-path "DownstreamService.swiftinterface" \
    -o "libDownstreamService.dylib" \
    DownstreamService.swift
```

Run `swiftgo gen` to emit the Go package and manifest:

```bash
swiftgo gen \
    -macos 26.0 \
    -voidfuncs invokeCallback \
    -iterators StepIterator \
    -async asyncAdd \
    -substitutions substitutions.json \
    DownstreamService.swiftinterface DownstreamService libDownstreamService.dylib \
    -o ./generated
```

### Generator Flags

- `-macos <version>`: Minimum targeted macOS deployment version (required).
- `-voidfuncs <list>`: Comma-separated top-level Void functions to bind with explicit lifecycle witnesses.
- `-iterators <list>`: Comma-separated concrete types conforming to `IteratorProtocol` to bind with sequence cursor adapters.
- `-async <list>`: Comma-separated top-level async functions qualified for generation.
- `-substitutions <path>`: JSON file specifying concrete type substitutions for generic functions:
  ```json
  [
    {"name": "selectMin", "types": ["Swift.Int"], "values": true}
  ]
  ```

## Working Consumer Example

The external Go consumer imports the generated package and interacts through standard Go constructs without `cgo`:

```go
package main

import (
	"context"
	"fmt"
	"os"

	"downstreamtest/generated"
)

func main() {
	// 1. Open the library handle
	lib, err := downstreamservice.Open("libDownstreamService.dylib")
	if err != nil {
		fmt.Fprintf(os.Stderr, "open: %v\n", err)
		os.Exit(1)
	}
	defer lib.Close()

	// 2. Class instance & scalar method
	store, err := lib.NewDownstreamStore(100)
	if err != nil {
		panic(err)
	}
	added, err := store.Add(42) // returns 142
	if err != nil {
		panic(err)
	}
	fmt.Printf("Added: %d\n", added)
	_ = store.Close() // Releases Swift strong reference

	// 3. Escaping callback
	cb, err := lib.NewCallbackStringVoid(func(s string) {
		fmt.Printf("Received: %s\n", s)
	})
	if err != nil {
		panic(err)
	}
	defer cb.Close()
	if err := lib.InvokeCallback("world", cb); err != nil {
		panic(err)
	}

	// 4. Constrained generic call
	valA, err := lib.NewGenericValueOfInt(55)
	if err != nil { panic(err) }
	defer valA.Close()

	valB, err := lib.NewGenericValueOfInt(18)
	if err != nil { panic(err) }
	defer valB.Close()

	minVal, err := lib.SelectMinOfInt(valA, valB)
	if err != nil { panic(err) }
	defer minVal.Close()

	// 5. IteratorProtocol sequence
	iter, err := lib.NewStepIterator(3)
	if err != nil { panic(err) }
	defer iter.Close()

	cursor, err := iter.Iterator()
	if err != nil { panic(err) }
	for {
		item, err := cursor.Next()
		if err != nil { panic(err) }
		present, err := item.Present()
		if err != nil { panic(err) }
		if !present {
			_ = item.Close()
			break
		}
		val, err := item.Int()
		if err != nil { panic(err) }
		fmt.Printf("Item: %d\n", val)
		_ = item.Close()
	}

	// 6. Asynchronous completion
	ctx := context.Background()
	asyncVal, err := lib.AsyncAdd(ctx, 40, 2)
	if err != nil { panic(err) }
	fmt.Printf("Async result: %d\n", asyncVal)
}
```

## Lifetime and Memory Rules

- **Handles**: `lib.Close()` invalidates all symbols and revokes any active callbacks.
- **Callbacks & Fallback Behavior**: Lent Go closures for supported signatures (in this example, escaping `(Swift.String) -> Void` via `NewCallbackStringVoid`) are tracked in an internal runtime callback table. When `cb.Close()` or `lib.Close()` is called, the registered closure reference is revoked. Subsequent invocations from Swift safely no-op without invoking the revoked Go closure or faulting.
- **Generic Values**: `*GenericValueOf<T>` allocates a buffer sized to the substituted type's value witness table and must be released with `Close()`.
- **Iterators**: `Iterator.Next()` yields an item container that owns temporary result storage; each item must be closed before or after advancing.
- **Asynchronous Calls**: Asynchronous functions accept a `context.Context` and park the calling goroutine (without blocking an OS thread) until Swift task execution completes. Cancelling the context cooperatively notifies the underlying Swift task before enqueue.
