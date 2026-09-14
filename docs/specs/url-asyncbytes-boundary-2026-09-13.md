# URL.AsyncBytes direct-ABI boundary

The installed arm64e Foundation interface exposes `URL.AsyncBytes` as a
resilient `AsyncSequence` with a nested resilient `AsyncIterator`:

```swift
public struct AsyncBytes: AsyncSequence, Sendable {
  public struct AsyncIterator: AsyncIteratorProtocol, Sendable {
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
owned-result shapes. It does not establish nested resilient async-sequence
storage, mutating iterator writeback, cancellation, or an `Optional<UInt8>`
result. The URL's ordinary value lifetime and the iterator's asynchronous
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
