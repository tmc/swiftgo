# URL mutating path methods

The accepted Foundation.URL value-chain methods
`deleteLastPathComponent`, `deletePathExtension`, and
`resolveSymlinksInPath` now have a native differential witness in
`TestFoundationURLValueChainSDKRoundTrip`.

The 2026-09-13 run passed the complete generated package gate in 46.27s. The
oracle compared eight URL rows, including filesystem-backed paths and a real
symlink. The mutation schedule recorded:

```
method sibling DeletingLastPathComponent: SEMANTIC-FAIL with full value and lifetime work
method sibling DeletingPathExtension: SEMANTIC-FAIL with full value and lifetime work
method sibling ResolvingSymlinksInPath: SEMANTIC-FAIL with full value and lifetime work
method release fixed: PASS
method release omitted destroy: SEMANTIC-FAIL
method release null: PASS
```

The positive rows therefore observe the receiver mutation and the returned
URL/path values against independently compiled Swift behavior. The lifetime
rows exercise the generated receiver's owned resilient storage, and the
release mutation moves the native ownership result. The test also includes
closed-value handling through the generated package's lifecycle controls.

These are qualified runtime routes, separate from census admission. The
remaining value-chain methods and optional/throwing variants retain their
existing refusals until they have their own result and ownership witnesses.
