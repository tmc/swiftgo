# URL.AsyncBytes direct-ABI boundary

The installed arm64e Foundation interface exposes `URL.AsyncBytes` as a
resilient `AsyncSequence` with a nested **frozen** `AsyncIterator`. The
iterator's fixed layout does not make its async mutating call safe to bind:

```swift
public struct AsyncBytes: AsyncSequence, Sendable {
  @frozen public struct AsyncIterator: AsyncIteratorProtocol, Sendable {
    public mutating func next() async throws -> UInt8?
  }
  public func makeAsyncIterator() -> AsyncIterator
}

public var URL.resourceBytes: URL.AsyncBytes { get }
public var URL.lines: Foundation.AsyncLineSequence<Foundation.URL.AsyncBytes> { get }
```

`swiftc -emit-silgen` measures the direct entry points as:

```text
URL.resourceBytes.getter:
  (@in_guaranteed URL) -> @out URL.AsyncBytes

URL.lines.getter:
  (@in_guaranteed URL) -> @out AsyncLineSequence<URL.AsyncBytes>

URL.AsyncBytes.makeAsyncIterator():
  (@in_guaranteed URL.AsyncBytes) -> @owned URL.AsyncBytes.AsyncIterator

URL.AsyncBytes.AsyncIterator.next():
  @async (@inout URL.AsyncBytes.AsyncIterator)
    -> (Optional<UInt8>, @error any Error)
```

The symbols measured on the SDK are:

```text
$s10Foundation3URLV13resourceBytesAC05AsyncD0Vvg
$s10Foundation3URLV5linesAA17AsyncLineSequenceVyAC0D5BytesVGvg
$s10Foundation3URLV10AsyncBytesV04makeC8IteratorAE0cF0VyF
$s10Foundation3URLV10AsyncBytesV0C8IteratorV4nexts5UInt8VSgyYaKF
```

The current census records these seven URL identities as refused, with these
exact first reasons:

| Identity | Census reason |
| --- | --- |
| `Foundation.URL.AsyncBytes` | `not a function; only functions are bound` |
| `Foundation.URL.AsyncBytes.AsyncIterator` | `not a function; only functions are bound` |
| `Foundation.URL.AsyncBytes.AsyncIterator.buffer.getter` | `unsupported property type` |
| `Foundation.URL.AsyncBytes.AsyncIterator.next->Swift.UInt8?` | `frozen receiver` |
| `Foundation.URL.AsyncBytes.makeAsyncIterator->Foundation.URL.AsyncBytes.AsyncIterator` | `receiver method is ambiguous or unsupported` |
| `Foundation.ext:URL.resourceBytes.getter` | `unmeasured: property; no accessor symbol is mangled or called` |
| `Foundation.ext:URL.lines.getter` | `generic: generic signature` |

The last two reasons describe the generator's current measured admission
rules, not missing SDK symbols. The direct accessors are
`$s10Foundation3URLV13resourceBytesAC05AsyncD0Vvg` and
`$s10Foundation3URLV5linesAA17AsyncLineSequenceVyAC0D5BytesVGvg`.

For the selected identity
`Foundation.URL.AsyncBytes.AsyncIterator.next->Swift.UInt8?`, a wrapper
compiled with `swiftc -emit-silgen` makes the writeback contract explicit:

```text
sil @$s4main8callNextys5UInt8VSg10Foundation3URLV10AsyncBytesV0G8IteratorVzYaKF
  @convention(thin) @async
  (@inout URL.AsyncBytes.AsyncIterator) -> (Optional<UInt8>, @error any Error)
  begin_access [modify] %iterator
  function_ref URL.AsyncBytes.AsyncIterator.next()
  try_apply ... normal ... error ...
  end_access %iterator
```

The direct method symbol is serialized by the SDK with the same convention.
This is a caller-owned mutable frozen iterator crossing a suspension point: the
binding must keep the iterator storage valid until either the value or error
continuation performs writeback. `swiftcall.AsyncPlan` currently measures
neither an `@inout` async argument nor an `Optional<UInt8>` result, and its
completion path has no cancellation or continuation-lifetime hook. The census
reason `frozen receiver` therefore does not establish a usable direct route;
the frozen layout is only one part of the ABI, and the iterator's
inheritance/conformance reason remains separate.
the receiver's separate inheritance/conformance reason and this ABI boundary
remain unresolved.

This is an adapter boundary rather than a direct receiver binding. Both
getters answer resilient values through indirect results. `lines` is declared
on the generic `AsyncSequence` extension where `Element == UInt8`, and its
result is the generic `AsyncLineSequence<URL.AsyncBytes>` value. The nested
iterator owns an internal `_AsyncBytesBuffer` and has no public constructor;
and `next` mutates that iterator across suspension while carrying Swift task
and error state. A Go wrapper would need managed value-witness storage for
the line sequence and both nested types, a lifetime that keeps the URL and
iterator state alive through every await, and a cancellation bridge that
cancels the Swift task without destroying the iterator while its continuation
is active.

The existing async emitter handles async functions with measured scalar or
owned-result shapes. It does not establish nested async-sequence storage,
mutating iterator writeback, cancellation, or an `Optional<UInt8>` result. In
particular, its admitted async member path is for final-class receivers;
`AsyncIterator.next` is a mutating struct method, and `asyncResultOf` rejects
optional results before an `AsyncPlan` can be built. The URL's ordinary value lifetime and the iterator's asynchronous
lifetime must also be tested independently; closing the URL while a pending
`next` is suspended is a required negative control.

A native control on the installed SDK reads the first eight bytes of
`/etc/hosts` through `URL(fileURLWithPath:).resourceBytes` and returns:

```text
[35, 35, 10, 35, 32, 72, 111, 115]
```

The corresponding native `URL.lines` control constructs an iterator and
reads its first two elements from the same file. On the pinned host it prints:

```text
##
# Host Database
```

The probe was compiled with:

```text
swiftc -target arm64e-apple-macos26.0 -sdk \
  /Applications/Xcode.app/Contents/Developer/Platforms/MacOSX.platform/Developer/SDKs/MacOSX.sdk \
  -parse-as-library url_lines_control.swift -o url_lines_control
```

The direct SILGen probe uses the same target and SDK. It records both getters
as `(@in_guaranteed URL) -> @out ...`; `URL.lines` has the symbol above even
though the census currently reports its generic signature. That generic
result, plus the async iterator and cancellation requirements below, is not a
qualified Go lowering.

That proves the sequence executes and `next` produces bytes. It does not
qualify a Go adapter. A future adapter must add native differential rows,
EOF and thrown-error rows, cancellation-before/while-awaiting rows, iterator
copy and destruction controls, and retained URL/iterator allocation recovery
before claiming this capability.
