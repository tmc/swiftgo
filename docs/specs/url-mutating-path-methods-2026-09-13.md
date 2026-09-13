# URL mutating path methods

The accepted Foundation.URL value-chain method
`deleteLastPathComponent` has a native differential witness in
`TestFoundationURLValueChainSDKRoundTrip`. The mutating
`deletePathExtension` and `resolveSymlinksInPath` routes now have separate
direct gates in `TestFoundationURLDirectMutators`; the older value-chain test
exercises their value-returning siblings instead.

The 2026-09-13 run passed the complete generated package gate in 46.27s. The
oracle compared eight URL rows, including filesystem-backed paths and a real
symlink. The mutation schedule recorded:

```
mutating DeleteLastPathComponent: directly exercised by the gate
direct DeletePathExtension and ResolveSymlinksInPath: PASS with filesystem,
symlink, receiver mutation, lifetime, and release-mutation controls
method sibling DeletingPathExtension: SEMANTIC-FAIL with full value and lifetime work
method sibling ResolvingSymlinksInPath: SEMANTIC-FAIL with full value and lifetime work
method release fixed: PASS
method release omitted destroy: SEMANTIC-FAIL
method release null: PASS
```

The positive rows observe receiver mutation and returned URL/path values
against independently compiled Swift behavior. The `DeletingPathExtension`
and `ResolvingSymlinksInPath` rows are different symbols and plans; the direct
gate now exercises the mutating routes separately.
The lifetime rows exercise the generated receiver's owned resilient storage,
and the release mutation moves the native ownership result. The test also
includes closed-value handling through the generated package's lifecycle
controls.

All three mutating path methods are now qualified by their own gates, separate
from census admission. The direct gate asserts each mutating symbol and plan,
filesystem and symlink semantics, closed receivers, balanced ownership, and a
release-omission mutant.
