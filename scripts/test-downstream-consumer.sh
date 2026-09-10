#!/bin/bash
# test-downstream-consumer.sh — validates SwiftGo bindings from an isolated external module.
# Exercises scalar/class ownership, callbacks, constrained generic results, and IteratorProtocol.
# Local replace candidate development setup; verifies downstream consumer generation
# against the local repository without claiming external registry publication.
set -euo pipefail

export GOWORK=off
export CGO_ENABLED=0

REPO_ROOT=$(cd "$(dirname "$0")/.." && pwd)

if [ -z "${1:-}" ]; then
    STAGE_DIR="$HOME/tmp/swiftgo-downstream-test-$(date +%Y%m%d%H%M%S)"
    mkdir -p "$STAGE_DIR"
    STAGE_DIR=$(cd "$STAGE_DIR" && pwd)
else
    mkdir -p "$1"
    STAGE_DIR=$(cd "$1" && pwd)
    if [ "$(ls -A "$STAGE_DIR" 2>/dev/null)" ] && [ -z "${SWIFTGO_ALLOW_EXISTING_DIR:-}" ]; then
        echo "ERROR: target stage directory $STAGE_DIR is not empty. Set SWIFTGO_ALLOW_EXISTING_DIR=1 to reuse." >&2
        exit 1
    fi
fi

cd "$STAGE_DIR"
mkdir -p "$STAGE_DIR/logs"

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

public func asyncAdd(_ a: Swift.Int, _ b: Swift.Int) async -> Swift.Int {
    a + b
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
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"downstreamtest/generated"
)

type ConsumerReceipt struct {
	StoreResult      int    `json:"store_result"`
	StoreDeinited    bool   `json:"store_deinited"`
	CallbackReceived string `json:"callback_received"`
	GenericMinResult int    `json:"generic_min_result"`
	IteratorItems    []int  `json:"iterator_items"`
	AsyncResult      int    `json:"async_result"`
	Status           string `json:"status"`
}

type CleanupReceipt struct {
	StoreClosed   bool `json:"store_closed"`
	CbClosed      bool `json:"cb_closed"`
	GenericClosed bool `json:"generic_closed"`
	IterClosed    bool `json:"iter_closed"`
	LibClosed     bool `json:"lib_closed"`
}

func main() {
	if os.Getenv("PLANT_CRASH") == "1" {
		panic("planted uncontrolled crash for classifier negative control")
	}

	lib, err := downstreamservice.Open("libDownstreamService.dylib")
	if err != nil {
		fmt.Fprintf(os.Stderr, "open error: %v\n", err)
		os.Exit(2)
	}

	var mismatches []string
	var cleanup CleanupReceipt

	// 1. Scalar & struct ownership
	deinitsBefore, err := lib.DownstreamStoreDeinitCount()
	if err != nil {
		fmt.Fprintf(os.Stderr, "deinit count before: %v\n", err)
		os.Exit(2)
	}

	store, err := lib.NewDownstreamStore(100)
	if err != nil {
		fmt.Fprintf(os.Stderr, "new store: %v\n", err)
		os.Exit(2)
	}
	added, err := store.Add(42)
	if err != nil {
		fmt.Fprintf(os.Stderr, "store add: %v\n", err)
		os.Exit(2)
	}
	scalarVal := added
	if os.Getenv("PLANT_WRONG_SCALAR") == "1" {
		scalarVal = 999
	}
	if scalarVal != 142 {
		mismatches = append(mismatches, fmt.Sprintf("store.Add(42) = %d, want 142", scalarVal))
	}
	if err := store.Close(); err != nil {
		fmt.Fprintf(os.Stderr, "store close: %v\n", err)
		os.Exit(2)
	}
	cleanup.StoreClosed = true

	deinitsAfter, err := lib.DownstreamStoreDeinitCount()
	if err != nil {
		fmt.Fprintf(os.Stderr, "deinit count after: %v\n", err)
		os.Exit(2)
	}
	if deinitsAfter != deinitsBefore+1 {
		mismatches = append(mismatches, fmt.Sprintf("deinit count delta = %d, want 1 (before=%d, after=%d)",
			deinitsAfter-deinitsBefore, deinitsBefore, deinitsAfter))
	}

	// 2. Callback
	var cbMsg string
	cb, err := lib.NewCallbackStringVoid(func(s string) {
		cbMsg = s
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "new callback: %v\n", err)
		os.Exit(2)
	}
	if err := lib.InvokeCallback("world", cb); err != nil {
		fmt.Fprintf(os.Stderr, "invoke callback: %v\n", err)
		os.Exit(2)
	}
	cbReceived := cbMsg
	if os.Getenv("PLANT_WRONG_CALLBACK") == "1" {
		cbReceived = "corrupted:callback"
	}
	if cbReceived != "hello:world" {
		mismatches = append(mismatches, fmt.Sprintf("callback message = %q, want %q", cbReceived, "hello:world"))
	}
	if err := cb.Close(); err != nil {
		fmt.Fprintf(os.Stderr, "callback close: %v\n", err)
		os.Exit(2)
	}
	cleanup.CbClosed = true

	// 3. Constrained Generic Result
	valA, err := lib.NewGenericValueOfInt(55)
	if err != nil {
		fmt.Fprintf(os.Stderr, "generic val a: %v\n", err)
		os.Exit(2)
	}
	valB, err := lib.NewGenericValueOfInt(18)
	if err != nil {
		fmt.Fprintf(os.Stderr, "generic val b: %v\n", err)
		os.Exit(2)
	}
	minVal, err := lib.SelectMinOfInt(valA, valB)
	if err != nil {
		fmt.Fprintf(os.Stderr, "select min: %v\n", err)
		os.Exit(2)
	}
	if err := valA.Close(); err != nil {
		fmt.Fprintf(os.Stderr, "val a close: %v\n", err)
		os.Exit(2)
	}
	if err := valB.Close(); err != nil {
		fmt.Fprintf(os.Stderr, "val b close: %v\n", err)
		os.Exit(2)
	}
	minInt, err := lib.ExtractIntOfInt(minVal)
	if err != nil {
		fmt.Fprintf(os.Stderr, "extract int: %v\n", err)
		os.Exit(2)
	}
	if err := minVal.Close(); err != nil {
		fmt.Fprintf(os.Stderr, "min val close: %v\n", err)
		os.Exit(2)
	}
	cleanup.GenericClosed = true

	// 4. Configured IteratorProtocol
	iter, err := lib.NewStepIterator(3)
	if err != nil {
		fmt.Fprintf(os.Stderr, "new iterator: %v\n", err)
		os.Exit(2)
	}
	cursor, err := iter.Iterator()
	if err != nil {
		fmt.Fprintf(os.Stderr, "cursor: %v\n", err)
		os.Exit(2)
	}
	var items []int
	for {
		res, err := cursor.Next()
		if err != nil {
			fmt.Fprintf(os.Stderr, "next: %v\n", err)
			os.Exit(2)
		}
		present, err := res.Present()
		if err != nil {
			fmt.Fprintf(os.Stderr, "present: %v\n", err)
			os.Exit(2)
		}
		if !present {
			if err := res.Close(); err != nil {
				fmt.Fprintf(os.Stderr, "empty res close: %v\n", err)
				os.Exit(2)
			}
			break
		}
		val, err := res.Int()
		if err != nil {
			fmt.Fprintf(os.Stderr, "int: %v\n", err)
			os.Exit(2)
		}
		items = append(items, val)
		if err := res.Close(); err != nil {
			fmt.Fprintf(os.Stderr, "item res close: %v\n", err)
			os.Exit(2)
		}
	}
	if err := iter.Close(); err != nil {
		fmt.Fprintf(os.Stderr, "iter close: %v\n", err)
		os.Exit(2)
	}
	cleanup.IterClosed = true

	// 5. Asynchronous completion
	ctx := context.Background()
	asyncVal, err := lib.AsyncAdd(ctx, 40, 2)
	if err != nil {
		fmt.Fprintf(os.Stderr, "async add: %v\n", err)
		os.Exit(2)
	}
	if os.Getenv("PLANT_WRONG_ASYNC") == "1" {
		asyncVal = 999
	}
	if asyncVal != 42 {
		mismatches = append(mismatches, fmt.Sprintf("asyncAdd(40, 2) = %d, want 42", asyncVal))
	}

	// Explicitly close library Handle before emitting receipts
	if err := lib.Close(); err != nil {
		fmt.Fprintf(os.Stderr, "lib close: %v\n", err)
		os.Exit(2)
	}
	cleanup.LibClosed = true

	cBytes, _ := json.Marshal(cleanup)
	fmt.Printf("CLEANUP_RECEIPT %s\n", cBytes)

	if len(mismatches) > 0 {
		fmt.Fprintf(os.Stderr, "SEMANTIC_MISMATCH: %s\n", strings.Join(mismatches, "; "))
		os.Exit(1)
	}

	receipt := ConsumerReceipt{
		StoreResult:      added,
		StoreDeinited:    deinitsAfter == deinitsBefore+1,
		CallbackReceived: cbMsg,
		GenericMinResult: minInt,
		IteratorItems:    items,
		AsyncResult:      asyncVal,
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

echo "=== Building downstream Go consumer module ==="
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
    -async asyncAdd \
    -substitutions "$STAGE_DIR/substitutions.json" \
    "$STAGE_DIR/DownstreamService.swiftinterface" DownstreamService "$STAGE_DIR/libDownstreamService.dylib" \
    -o "$STAGE_DIR/generated")

go mod tidy

echo "=== Building single consumer binary ==="
go build -o "$STAGE_DIR/downstream_consumer" .

echo "=== Running production consumer ==="
set +e
"$STAGE_DIR/downstream_consumer" > "$STAGE_DIR/logs/normal.log" 2>&1
NORMAL_EXIT=$?
set -e

if [ "$NORMAL_EXIT" -ne 0 ]; then
    echo "ERROR: normal consumer run failed (exit $NORMAL_EXIT). Log:"
    cat "$STAGE_DIR/logs/normal.log"
    exit 1
fi

# Cardinality and identity assertions
RECEIPT_COUNT=$(grep -c '^DOWNSTREAM_RECEIPT ' "$STAGE_DIR/logs/normal.log" || true)
if [ "$RECEIPT_COUNT" -ne 1 ]; then
    echo "ERROR: expected exactly 1 DOWNSTREAM_RECEIPT line, got $RECEIPT_COUNT"
    exit 1
fi
CLEANUP_COUNT=$(grep -c '^CLEANUP_RECEIPT ' "$STAGE_DIR/logs/normal.log" || true)
if [ "$CLEANUP_COUNT" -ne 1 ]; then
    echo "ERROR: expected exactly 1 CLEANUP_RECEIPT line, got $CLEANUP_COUNT"
    exit 1
fi

WANT_RECEIPT='DOWNSTREAM_RECEIPT {"store_result":142,"store_deinited":true,"callback_received":"hello:world","generic_min_result":18,"iterator_items":[1,2,3],"async_result":42,"status":"PASS"}'
GOT_RECEIPT=$(grep '^DOWNSTREAM_RECEIPT ' "$STAGE_DIR/logs/normal.log")
if [ "$GOT_RECEIPT" != "$WANT_RECEIPT" ]; then
    echo "ERROR: receipt mismatch: got $GOT_RECEIPT, want $WANT_RECEIPT"
    exit 1
fi

WANT_CLEANUP='CLEANUP_RECEIPT {"store_closed":true,"cb_closed":true,"generic_closed":true,"iter_closed":true,"lib_closed":true}'
GOT_CLEANUP=$(grep '^CLEANUP_RECEIPT ' "$STAGE_DIR/logs/normal.log")
if [ "$GOT_CLEANUP" != "$WANT_CLEANUP" ]; then
    echo "ERROR: cleanup receipt mismatch: got $GOT_CLEANUP, want $WANT_CLEANUP"
    exit 1
fi

echo "Normal consumer passed with verified exact receipt and full cleanup."

# Classification function for failure controls:
# Enforces exact identity, exact cardinality, all-true cleanup receipt,
# and exact single-line semantic mismatch (fixed string matching).
classify_mutant_failure() {
    local logfile="$1"
    local expected_mismatch="$2"
    local exit_code="$3"

    if [ "$exit_code" -ne 1 ]; then
        return 1
    fi

    # Exactly one cleanup receipt, exactly matching WANT_CLEANUP
    local cleanup_count
    cleanup_count=$(grep -c '^CLEANUP_RECEIPT ' "$logfile" || true)
    if [ "$cleanup_count" -ne 1 ]; then
        return 1
    fi
    local got_cleanup
    got_cleanup=$(grep '^CLEANUP_RECEIPT ' "$logfile")
    if [ "$got_cleanup" != "$WANT_CLEANUP" ]; then
        return 1
    fi

    # Exactly one semantic mismatch line, exactly matching expected mismatch
    local mismatch_count
    mismatch_count=$(grep -c '^SEMANTIC_MISMATCH: ' "$logfile" || true)
    if [ "$mismatch_count" -ne 1 ]; then
        return 1
    fi
    local got_mismatch
    got_mismatch=$(grep '^SEMANTIC_MISMATCH: ' "$logfile")
    local want_mismatch="SEMANTIC_MISMATCH: $expected_mismatch"
    if [ "$got_mismatch" != "$want_mismatch" ]; then
        return 1
    fi

    # DOWNSTREAM_RECEIPT must be absent
    if grep -q '^DOWNSTREAM_RECEIPT ' "$logfile"; then
        return 1
    fi

    # Uncontrolled crashes, panics, or signals must be absent
    if grep -i -E '(panic:|fatal error:|runtime error:|SIGSEGV|SIGABRT)' "$logfile" > /dev/null 2>&1; then
        return 1
    fi

    return 0
}

echo "=== Running negative control: planted wrong scalar ==="
set +e
PLANT_WRONG_SCALAR=1 "$STAGE_DIR/downstream_consumer" > "$STAGE_DIR/logs/mutant_scalar.log" 2>&1
SCALAR_EXIT=$?
set -e

if ! classify_mutant_failure "$STAGE_DIR/logs/mutant_scalar.log" "store.Add(42) = 999, want 142" "$SCALAR_EXIT"; then
    echo "ERROR: planted wrong scalar was not correctly classified (exit $SCALAR_EXIT). Log:"
    cat "$STAGE_DIR/logs/mutant_scalar.log"
    exit 1
fi
echo "Planted wrong scalar correctly classified with full workload cleanup."

echo "=== Running negative control: planted wrong callback ==="
set +e
PLANT_WRONG_CALLBACK=1 "$STAGE_DIR/downstream_consumer" > "$STAGE_DIR/logs/mutant_callback.log" 2>&1
CB_EXIT=$?
set -e

if ! classify_mutant_failure "$STAGE_DIR/logs/mutant_callback.log" 'callback message = "corrupted:callback", want "hello:world"' "$CB_EXIT"; then
    echo "ERROR: planted wrong callback was not correctly classified (exit $CB_EXIT). Log:"
    cat "$STAGE_DIR/logs/mutant_callback.log"
    exit 1
fi
echo "Planted wrong callback correctly classified with full workload cleanup."

echo "=== Running negative control: planted wrong async ==="
set +e
PLANT_WRONG_ASYNC=1 "$STAGE_DIR/downstream_consumer" > "$STAGE_DIR/logs/mutant_async.log" 2>&1
ASYNC_EXIT=$?
set -e

if ! classify_mutant_failure "$STAGE_DIR/logs/mutant_async.log" "asyncAdd(40, 2) = 999, want 42" "$ASYNC_EXIT"; then
    echo "ERROR: planted wrong async was not correctly classified (exit $ASYNC_EXIT). Log:"
    cat "$STAGE_DIR/logs/mutant_async.log"
    exit 1
fi
echo "Planted wrong async correctly classified with full workload cleanup."

echo "=== Running classifier rejection check: incomplete/partial cleanup ==="
cat << 'EOF' > "$STAGE_DIR/logs/control_incomplete_cleanup.log"
CLEANUP_RECEIPT {"store_closed":false,"cb_closed":false,"generic_closed":false,"iter_closed":false,"lib_closed":true}
SEMANTIC_MISMATCH: store.Add(42) = 999, want 142
EOF
if classify_mutant_failure "$STAGE_DIR/logs/control_incomplete_cleanup.log" "store.Add(42) = 999, want 142" 1; then
    echo "ERROR: classifier accepted incomplete cleanup receipt!" >&2
    exit 1
fi
echo "Classifier correctly rejected incomplete cleanup receipt."

echo "=== Running classifier rejection check: duplicate cleanup receipt ==="
cat << 'EOF' > "$STAGE_DIR/logs/control_duplicate_cleanup.log"
CLEANUP_RECEIPT {"store_closed":true,"cb_closed":true,"generic_closed":true,"iter_closed":true,"lib_closed":true}
CLEANUP_RECEIPT {"store_closed":true,"cb_closed":true,"generic_closed":true,"iter_closed":true,"lib_closed":true}
SEMANTIC_MISMATCH: store.Add(42) = 999, want 142
EOF
if classify_mutant_failure "$STAGE_DIR/logs/control_duplicate_cleanup.log" "store.Add(42) = 999, want 142" 1; then
    echo "ERROR: classifier accepted duplicate cleanup receipts!" >&2
    exit 1
fi
echo "Classifier correctly rejected duplicate cleanup receipts."

echo "=== Running classifier rejection check: unexpected mismatch message ==="
cat << 'EOF' > "$STAGE_DIR/logs/control_wrong_mismatch.log"
CLEANUP_RECEIPT {"store_closed":true,"cb_closed":true,"generic_closed":true,"iter_closed":true,"lib_closed":true}
SEMANTIC_MISMATCH: unexpected error description
EOF
if classify_mutant_failure "$STAGE_DIR/logs/control_wrong_mismatch.log" "store.Add(42) = 999, want 142" 1; then
    echo "ERROR: classifier accepted wrong semantic mismatch message!" >&2
    exit 1
fi
echo "Classifier correctly rejected wrong semantic mismatch message."

echo "=== Running classifier rejection check: planted unhandled crash ==="
set +e
PLANT_CRASH=1 "$STAGE_DIR/downstream_consumer" > "$STAGE_DIR/logs/planted_crash.log" 2>&1
CRASH_EXIT=$?
set -e

if classify_mutant_failure "$STAGE_DIR/logs/planted_crash.log" "store.Add(42) = 999, want 142" "$CRASH_EXIT"; then
    echo "ERROR: classifier accepted an uncontrolled crash as a valid semantic failure!" >&2
    exit 1
fi
echo "Classifier correctly rejected uncontrolled crash."

echo "=== Downstream consumer verification complete: PASS ==="


