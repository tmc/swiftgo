#!/bin/bash
# test-downstream-consumer.sh — validates SwiftGo bindings from an isolated external module.
# Exercises scalar/class ownership, callbacks, constrained generic results, and IteratorProtocol.
# Local replace candidate development setup; verifies downstream consumer generation
# against the local repository without claiming external registry publication.
set -euo pipefail

export GOWORK=off
export CGO_ENABLED=0

REPO_ROOT=$(cd "$(dirname "$0")/.." && pwd)
STAGE_DIR="${1:-$HOME/tmp/swiftgo-downstream-test-$(date +%Y%m%d%H%M%S)}"
mkdir -p "$STAGE_DIR"
cd "$STAGE_DIR"

echo "=== Staging downstream consumer in $STAGE_DIR ==="

cat << 'EOF' > DownstreamService.swift
public final class DownstreamStore {
    public static var deinitCount: Swift.Int = 0
    public var value: Swift.Int

    public init(initial: Swift.Int) {
        self.value = initial
    }

    public func add(_ delta: Swift.Int) -> Swift.Int {
        self.value += delta
        return self.value
    }

    deinit {
        DownstreamStore.deinitCount += 1
    }
}

public func downstreamStoreDeinitCount() -> Swift.Int {
    DownstreamStore.deinitCount
}

public func invokeCallback(_ msg: Swift.String, _ fn: @escaping (Swift.String) -> Void) {
    fn("hello:" + msg)
}

public protocol DownstreamComparable {
    static func minVal(_ a: Self, _ b: Self) -> Self
}

extension Int: DownstreamComparable {
    public static func minVal(_ a: Int, _ b: Int) -> Int {
        a < b ? a : b
    }
}

public func selectMin<T>(_ a: T, _ b: T) -> T where T: DownstreamComparable {
    T.minVal(a, b)
}

public struct StepIterator: IteratorProtocol {
    private var current: Swift.Int
    private var limit: Swift.Int

    public init(limit: Swift.Int) {
        self.current = 1
        self.limit = limit
    }

    public mutating func next() -> Swift.Int? {
        guard current <= limit else { return nil }
        defer { current += 1 }
        return current
    }
}

public func extractInt<T>(_ a: T) -> Swift.Int {
    (a as? Swift.Int) ?? -1
}
EOF

cat << 'EOF' > substitutions.json
[
  {"name": "selectMin", "types": ["Swift.Int"], "values": true},
  {"name": "extractInt", "types": ["Swift.Int"], "values": true}
]
EOF

cat << 'EOF' > main.go
package main

import (
	"encoding/json"
	"fmt"
	"os"

	"downstreamtest/generated"
)

type ConsumerReceipt struct {
	StoreResult      int    `json:"store_result"`
	StoreDeinited    bool   `json:"store_deinited"`
	CallbackReceived string `json:"callback_received"`
	GenericMinResult int    `json:"generic_min_result"`
	IteratorItems    []int  `json:"iterator_items"`
	Status           string `json:"status"`
}

func main() {
	lib, err := downstreamservice.Open("libDownstreamService.dylib")
	if err != nil {
		fmt.Fprintf(os.Stderr, "open error: %v\n", err)
		os.Exit(1)
	}
	defer func() {
		if err := lib.Close(); err != nil {
			fmt.Fprintf(os.Stderr, "lib close error: %v\n", err)
			os.Exit(1)
		}
	}()

	// 1. Scalar & struct ownership
	deinitsBefore, err := lib.DownstreamStoreDeinitCount()
	if err != nil {
		fmt.Fprintf(os.Stderr, "deinit count before: %v\n", err)
		os.Exit(1)
	}

	store, err := lib.NewDownstreamStore(100)
	if err != nil {
		fmt.Fprintf(os.Stderr, "new store: %v\n", err)
		os.Exit(1)
	}
	added, err := store.Add(42)
	if err != nil {
		fmt.Fprintf(os.Stderr, "store add: %v\n", err)
		os.Exit(1)
	}
	if os.Getenv("PLANT_WRONG_SCALAR") == "1" {
		added = 999
	}
	if added != 142 {
		fmt.Fprintf(os.Stderr, "assertion failed: store.Add(42) = %d, want 142\n", added)
		os.Exit(1)
	}
	if err := store.Close(); err != nil {
		fmt.Fprintf(os.Stderr, "store close: %v\n", err)
		os.Exit(1)
	}
	deinitsAfter, err := lib.DownstreamStoreDeinitCount()
	if err != nil {
		fmt.Fprintf(os.Stderr, "deinit count after: %v\n", err)
		os.Exit(1)
	}
	if deinitsAfter != deinitsBefore+1 {
		fmt.Fprintf(os.Stderr, "assertion failed: deinit count delta = %d, want 1 (before=%d, after=%d)\n",
			deinitsAfter-deinitsBefore, deinitsBefore, deinitsAfter)
		os.Exit(1)
	}

	// 2. Callback
	var cbMsg string
	cb, err := lib.NewCallbackStringVoid(func(s string) {
		cbMsg = s
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "new callback: %v\n", err)
		os.Exit(1)
	}
	if err := lib.InvokeCallback("world", cb); err != nil {
		fmt.Fprintf(os.Stderr, "invoke callback: %v\n", err)
		os.Exit(1)
	}
	if os.Getenv("PLANT_WRONG_CALLBACK") == "1" {
		cbMsg = "corrupted:callback"
	}
	if cbMsg != "hello:world" {
		fmt.Fprintf(os.Stderr, "assertion failed: callback message = %q, want %q\n", cbMsg, "hello:world")
		os.Exit(1)
	}
	if err := cb.Close(); err != nil {
		fmt.Fprintf(os.Stderr, "callback close: %v\n", err)
		os.Exit(1)
	}

	// 3. Constrained Generic Result
	valA, err := lib.NewGenericValueOfInt(55)
	if err != nil {
		fmt.Fprintf(os.Stderr, "generic val a: %v\n", err)
		os.Exit(1)
	}
	valB, err := lib.NewGenericValueOfInt(18)
	if err != nil {
		fmt.Fprintf(os.Stderr, "generic val b: %v\n", err)
		os.Exit(1)
	}
	minVal, err := lib.SelectMinOfInt(valA, valB)
	if err != nil {
		fmt.Fprintf(os.Stderr, "select min: %v\n", err)
		os.Exit(1)
	}
	if err := valA.Close(); err != nil {
		fmt.Fprintf(os.Stderr, "val a close: %v\n", err)
		os.Exit(1)
	}
	if err := valB.Close(); err != nil {
		fmt.Fprintf(os.Stderr, "val b close: %v\n", err)
		os.Exit(1)
	}
	minInt, err := lib.ExtractIntOfInt(minVal)
	if err != nil {
		fmt.Fprintf(os.Stderr, "extract int: %v\n", err)
		os.Exit(1)
	}
	if err := minVal.Close(); err != nil {
		fmt.Fprintf(os.Stderr, "min val close: %v\n", err)
		os.Exit(1)
	}

	// 4. Configured IteratorProtocol
	iter, err := lib.NewStepIterator(3)
	if err != nil {
		fmt.Fprintf(os.Stderr, "new iterator: %v\n", err)
		os.Exit(1)
	}
	cursor, err := iter.Iterator()
	if err != nil {
		fmt.Fprintf(os.Stderr, "cursor: %v\n", err)
		os.Exit(1)
	}
	var items []int
	for {
		res, err := cursor.Next()
		if err != nil {
			fmt.Fprintf(os.Stderr, "next: %v\n", err)
			os.Exit(1)
		}
		present, err := res.Present()
		if err != nil {
			fmt.Fprintf(os.Stderr, "present: %v\n", err)
			os.Exit(1)
		}
		if !present {
			if err := res.Close(); err != nil {
				fmt.Fprintf(os.Stderr, "empty res close: %v\n", err)
				os.Exit(1)
			}
			break
		}
		val, err := res.Int()
		if err != nil {
			fmt.Fprintf(os.Stderr, "int: %v\n", err)
			os.Exit(1)
		}
		items = append(items, val)
		if err := res.Close(); err != nil {
			fmt.Fprintf(os.Stderr, "item res close: %v\n", err)
			os.Exit(1)
		}
	}
	if err := iter.Close(); err != nil {
		fmt.Fprintf(os.Stderr, "iter close: %v\n", err)
		os.Exit(1)
	}

	receipt := ConsumerReceipt{
		StoreResult:      added,
		StoreDeinited:    deinitsAfter == deinitsBefore+1,
		CallbackReceived: cbMsg,
		GenericMinResult: minInt,
		IteratorItems:    items,
		Status:           "PASS",
	}

	b, _ := json.Marshal(receipt)
	fmt.Printf("DOWNSTREAM_RECEIPT %s\n", b)
}
EOF

echo "=== Compiling Swift library & interface ==="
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

echo "=== Building and running downstream Go consumer ==="
cat << EOF > go.mod
module downstreamtest

go 1.24.0

replace github.com/tmc/swiftgo => $REPO_ROOT

require github.com/tmc/swiftgo v0.0.0
EOF

echo "=== Running swiftgo gen ==="
(cd "$REPO_ROOT" && go run ./cmd/swiftgo gen \
    -macos 26.0 \
    -voidfuncs invokeCallback \
    -iterators StepIterator \
    -substitutions "$STAGE_DIR/substitutions.json" \
    "$STAGE_DIR/DownstreamService.swiftinterface" DownstreamService "$STAGE_DIR/libDownstreamService.dylib" \
    -o "$STAGE_DIR/generated")

go mod tidy
RECEIPT=$(go run .)
echo "$RECEIPT"

if ! echo "$RECEIPT" | grep -q '"status":"PASS"'; then
    echo "ERROR: downstream receipt does not contain PASS"
    exit 1
fi
if ! echo "$RECEIPT" | grep -q '"store_result":142'; then
    echo "ERROR: downstream receipt does not assert store_result 142"
    exit 1
fi
if ! echo "$RECEIPT" | grep -q '"callback_received":"hello:world"'; then
    echo "ERROR: downstream receipt does not assert callback_received hello:world"
    exit 1
fi
if ! echo "$RECEIPT" | grep -q '"store_deinited":true'; then
    echo "ERROR: downstream store was not properly deinited"
    exit 1
fi
if ! echo "$RECEIPT" | grep -q '"generic_min_result":18'; then
    echo "ERROR: downstream constrained generic result was not 18"
    exit 1
fi
if ! echo "$RECEIPT" | grep -q '"iterator_items":\[1,2,3\]'; then
    echo "ERROR: downstream iterator items were not [1,2,3]"
    exit 1
fi

echo "=== Running negative control: planted wrong scalar ==="
if PLANT_WRONG_SCALAR=1 go run . > /dev/null 2>&1; then
    echo "ERROR: planted wrong scalar unexpectedly passed"
    exit 1
fi
echo "Planted wrong scalar correctly failed."

echo "=== Running negative control: planted wrong callback ==="
if PLANT_WRONG_CALLBACK=1 go run . > /dev/null 2>&1; then
    echo "ERROR: planted wrong callback unexpectedly passed"
    exit 1
fi
echo "Planted wrong callback correctly failed."

echo "=== Downstream consumer verification complete: PASS ==="

