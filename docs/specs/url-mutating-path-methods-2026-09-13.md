# URL mutating path methods

The accepted Foundation.URL value-chain method
`deleteLastPathComponent` has a native differential witness in
`TestFoundationURLValueChainSDKRoundTrip`. The mutating
`deletePathExtension` and `resolveSymlinksInPath` routes remain shape-only;
that test exercises their value-returning siblings instead.

The 2026-09-13 run passed the complete generated package gate in 46.27s. The
oracle compared eight URL rows, including filesystem-backed paths and a real
symlink. The mutation schedule recorded:

```
mutating DeleteLastPathComponent: directly exercised by the gate
method sibling DeletingPathExtension: SEMANTIC-FAIL with full value and lifetime work
method sibling ResolvingSymlinksInPath: SEMANTIC-FAIL with full value and lifetime work
method release fixed: PASS
method release omitted destroy: SEMANTIC-FAIL
method release null: PASS
```

The positive row therefore observes `deleteLastPathComponent` receiver
mutation and returned URL/path values against independently compiled Swift
behavior. The `DeletingPathExtension` and `ResolvingSymlinksInPath` rows are
different symbols and plans; their results do not witness the mutating routes.
The lifetime rows exercise the generated receiver's owned resilient storage,
and the release mutation moves the native ownership result. The test also
includes closed-value handling through the generated package's lifecycle
controls.

Only `deleteLastPathComponent` is qualified by this gate, separate from census
admission. The mutating `deletePathExtension` and `resolveSymlinksInPath`
routes retain shape-only status until direct calls and plan/symbol keyed
mutation controls exercise their own effects and ownership.
