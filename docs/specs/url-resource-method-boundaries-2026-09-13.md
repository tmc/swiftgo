# URL resource-cache method boundaries

The URL resource-cache methods have been measured on the installed arm64e
Foundation SDK:

```
URL.removeAllCachedResourceValues()
  (@inout URL) -> ()
URL.removeCachedResourceValue(forKey: URLResourceKey)
  (@guaranteed URLResourceKey, @inout URL) -> ()
URL.setTemporaryResourceValue(_: Any, forKey: URLResourceKey)
  (@in_guaranteed any Sendable, @guaranteed URLResourceKey, @inout URL) -> ()
```

The first method is admitted in the generated package because its no-argument
mutating convention is already covered by the resilient URL receiver path.
The latter two remain refused: `URLResourceKey` is an Objective-C imported
newtype absent from the Swift interface, and the temporary setter additionally
requires an existential `any Sendable` value. The cache methods therefore do
not provide a new scalar or String setter route.

An independent native control demonstrates the semantic distinction that a
runtime gate must observe. A temporary custom key `com.swiftgo.temp` is set to
`"hello"`; `removeCachedResourceValue(forKey:)` changes the lookup from
`hello` to nil. The key is then set to `"world"`; `removeAllCachedResourceValues`
changes the lookup from `world` to nil. The control was run from a compiled
Swift program against the same SDK and filesystem.

`removeAllCachedResourceValues` is not promoted to runtime qualification by
that native-only control. The generated package has a call-and-survive test
plus a closed-receiver check, but cannot currently install and inspect an
arbitrary temporary key:
the key newtype and the `Any`/`Sendable` value route are both outside the
qualified bindings. A qualifying Go witness needs either a measured
Objective-C key adapter plus a supported temporary-value domain, or a native
fixture shim that performs set/read around the exact Go-owned URL storage.
Until that observation path exists, the admission is retained as a direct ABI
shape only and the two argument-bearing methods remain explicit refusals.

The accepted mutating URL methods `deletePathExtension` and
`resolveSymlinksInPath` now have a separate direct gate,
`TestFoundationURLMutatingDirectGate`, rather than relying on their
value-returning twins. It asserts these exact symbols:

```
$s10Foundation3URLV19deletePathExtensionyyF
$s10Foundation3URLV21resolveSymlinksInPathyyF
```

The gate compares filesystem and symlink results, observes receiver mutation,
rejects closed receivers, runs 256 create/mutate/close cycles, and includes a
release-destroy mutation that must fail. Their value-returning twins remain
separate routes and are not evidence for these mutating symbols.

`removeAllCachedResourceValues` has a direct call-and-survive gate with an
idempotent second call, a closed-receiver check, 256 create/call/close cycles,
and a foreign-handle provenance check. Its semantic effect still cannot be
observed through the qualified Go surface because both the key newtype and the
temporary `Any`/`Sendable` value route are refused. It remains a census
admission with direct ABI and lifetime evidence, not a differential semantic
qualification.
